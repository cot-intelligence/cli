// Package opencode reads OpenCode sessions from its SQLite database.
//
// OpenCode 2 keeps them in other tables than version 1, and moves old ones over
// when it is updated. Both kinds are read, and nothing is ever written.
package opencode

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // the driver, without the need for a C compiler

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/session"
)

// Source reads the sessions in one database.
type Source struct {
	path, configDir string

	once   sync.Once
	global []custom
}

// New returns a Source for a database, usually ~/.local/share/opencode/opencode.db,
// and a config directory, usually ~/.config/opencode.
func New(database, configDir string) *Source { return &Source{path: database, configDir: configDir} }

// Name implements agent.Source.
func (*Source) Name() string { return session.OpenCode }

// Root implements agent.Source.
func (s *Source) Root() string { return s.path }

// Outdated reports whether the sessions are those of OpenCode 1, which does
// not understand the settings of version 2.
func (s *Source) Outdated(ctx context.Context) (bool, error) {
	db, err := s.open()
	if db == nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	current, err := isCurrent(ctx, db)
	return !current, err
}

// Models returns the models that the person used last, written as
// provider/model, the latest first. OpenCode 1 has none that cot can use.
func (s *Source) Models(ctx context.Context) ([]string, error) {
	const enough = 5
	db, err := s.open()
	if db == nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	if current, err := isCurrent(ctx, db); err != nil || !current {
		return nil, err
	}
	var models []string
	err = each(ctx, db, `SELECT json_extract(model, '$.providerID') || '/' || json_extract(model, '$.id') AS name FROM session_v2
WHERE json_valid(model) AND coalesce(agent, '') != ? GROUP BY name HAVING name IS NOT NULL ORDER BY max(time_updated) DESC LIMIT ?`,
		[]any{session.Investigator, enough}, func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			models = append(models, name)
			return nil
		})
	return models, err
}

// Discover implements agent.Source.
func (s *Source) Discover(ctx context.Context) ([]agent.Ref, error) {
	db, err := s.open()
	if db == nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	current, err := isCurrent(ctx, db)
	if err != nil {
		return nil, err
	}
	query := "SELECT id, time_updated FROM session"
	if current {
		query = "SELECT id, time_updated FROM session_v2 WHERE coalesce(agent, '') != '" + session.Investigator + "'"
	}
	var refs []agent.Ref
	err = each(ctx, db, query, nil, func(rows *sql.Rows) error {
		var id string
		var updated int64
		if err := rows.Scan(&id, &updated); err != nil {
			return err
		}
		refs = append(refs, agent.Ref{Path: s.path + "#" + id, ModTime: time.UnixMilli(updated)})
		return nil
	})
	if noTable(err) {
		return nil, nil // it was only just installed
	}
	return refs, err
}

// Read implements agent.Source.
func (s *Source) Read(ctx context.Context, ref agent.Ref, _ time.Time) (*session.Session, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	if db == nil {
		return nil, fs.ErrNotExist
	}
	defer func() { _ = db.Close() }()
	current, err := isCurrent(ctx, db)
	if err != nil {
		return nil, err
	}
	id := strings.TrimPrefix(ref.Path, s.path+"#")
	p := &parser{session: &session.Session{ID: id, Agent: session.OpenCode, Path: ref.Path}, commands: s.commands()}
	if current {
		err = readCurrent(ctx, db, id, p)
	} else {
		err = readOld(ctx, db, id, p)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // deleted while we were looking
	}
	if err != nil {
		return nil, err
	}
	return p.session, nil
}

// commands reads the global commands once.
func (s *Source) commands() []custom {
	s.once.Do(func() { s.global = commandsIn(s.configDir) })
	return s.global
}

// open returns nil if there is no database.
func (s *Source) open() (*sql.DB, error) {
	if _, err := os.Stat(s.path); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	path := filepath.ToSlash(s.path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // a drive letter
	}
	// OpenCode may be writing at this moment, so wait rather than fail.
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(3000)"}
	return sql.Open("sqlite", dsn.String())
}

func isCurrent(ctx context.Context, db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'session_v2'").Scan(&n)
	return n > 0, err
}

func noTable(err error) bool { return err != nil && strings.Contains(err.Error(), "no such table") }

func each(ctx context.Context, db *sql.DB, query string, args []any, visit func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := visit(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// maxDepth ends a search for the first session, should they form a circle.
const maxDepth = 50

// first follows a link between sessions, such as from a subagent to the
// session that started it, to where it ends.
func first(ctx context.Context, db *sql.DB, query, id string) (string, error) {
	for range maxDepth {
		var next sql.NullString
		err := db.QueryRowContext(ctx, query, id).Scan(&next)
		if errors.Is(err, sql.ErrNoRows) || err == nil && next.String == "" {
			return id, nil
		}
		if err != nil {
			return "", err
		}
		id = next.String
	}
	return id, nil
}

func readCurrent(ctx context.Context, db *sql.DB, id string, p *parser) error {
	var parent, fork sql.NullString
	var created int64
	err := db.QueryRowContext(ctx, "SELECT parent_id, fork_session_id, directory, time_created FROM session_v2 WHERE id = ?", id).
		Scan(&parent, &fork, &p.session.Dir, &created)
	if err != nil {
		return err
	}
	if parent.String != "" {
		p.session.Subagent = true
		if p.session.ID, err = first(ctx, db, "SELECT parent_id FROM session_v2 WHERE id = ?", parent.String); err != nil {
			return err
		}
	}
	if fork.String != "" {
		if p.session.Origin, err = first(ctx, db, "SELECT fork_session_id FROM session_v2 WHERE id = ?", fork.String); err != nil {
			return err
		}
		// A fork starts with copies, which have new IDs but keep their time.
		p.after = time.UnixMilli(created)
	}

	p.addCommands()

	// Early versions of OpenCode 2 kept the parts of a message inside of it.
	parts := map[string][]string{}
	err = each(ctx, db, "SELECT message_id, data FROM session_part WHERE session_id = ? ORDER BY message_id, ordinal", []any{id}, func(rows *sql.Rows) error {
		var message, data string
		if err := rows.Scan(&message, &data); err != nil {
			return err
		}
		parts[message] = append(parts[message], data)
		return nil
	})
	if err != nil && !noTable(err) {
		return err
	}
	return each(ctx, db, "SELECT id, type, data FROM session_message WHERE session_id = ? ORDER BY seq", []any{id}, func(rows *sql.Rows) error {
		var message, kind, data string
		if err := rows.Scan(&message, &kind, &data); err != nil {
			return err
		}
		p.addCurrent(message, kind, data, parts[message])
		return nil
	})
}

func readOld(ctx context.Context, db *sql.DB, id string, p *parser) error {
	var parent sql.NullString
	err := db.QueryRowContext(ctx, "SELECT parent_id, directory FROM session WHERE id = ?", id).Scan(&parent, &p.session.Dir)
	if err != nil {
		return err
	}
	if parent.String != "" {
		p.session.Subagent = true
		if p.session.ID, err = first(ctx, db, "SELECT parent_id FROM session WHERE id = ?", parent.String); err != nil {
			return err
		}
	}
	p.addCommands()
	parts := map[string][]string{}
	err = each(ctx, db, "SELECT message_id, data FROM part WHERE session_id = ? ORDER BY message_id, id", []any{id}, func(rows *sql.Rows) error {
		var message, data string
		if err := rows.Scan(&message, &data); err != nil {
			return err
		}
		parts[message] = append(parts[message], data)
		return nil
	})
	if err != nil {
		return fmt.Errorf("read messages: %w", err)
	}
	return each(ctx, db, "SELECT id, data FROM message WHERE session_id = ? ORDER BY time_created, id", []any{id}, func(rows *sql.Rows) error {
		var message, data string
		if err := rows.Scan(&message, &data); err != nil {
			return err
		}
		p.addOld(message, data, parts[message])
		return nil
	})
}
