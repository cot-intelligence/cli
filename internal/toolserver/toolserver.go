// Package toolserver offers a library to a coding agent as read-only tools,
// over the Model Context Protocol. These are the only tools it gets.
package toolserver

import (
	"context"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cot-intelligence/cli/internal/buildinfo"
	"github.com/cot-intelligence/cli/internal/library"
)

// Name is what the server is called in the agent's configuration.
const Name = "cot"

// The names of the tools.
const (
	overviewTool = "overview"
	messagesTool = "messages"
	readTool     = "read"
	entryTool    = "read_entry"
	searchTool   = "search"
)

// Tools lists every tool the server offers.
func Tools() []string {
	return []string{overviewTool, messagesTool, readTool, entryTool, searchTool}
}

type listInput struct {
	Project string `json:"project,omitempty" jsonschema:"limit to one project; leave out for all"`
	Page    int    `json:"page,omitempty" jsonschema:"page to return, from 1"`
}

type readInput struct {
	Source string `json:"source" jsonschema:"a source name from the overview"`
	From   int    `json:"from,omitempty" jsonschema:"entry to start at, from 1"`
}

type entryInput struct {
	Source string `json:"source" jsonschema:"a source name from the overview"`
	Entry  int    `json:"entry" jsonschema:"the entry number, from 1"`
}

type searchInput struct {
	Pattern string `json:"pattern" jsonschema:"a regular expression (RE2); case is ignored"`
	In      string `json:"in,omitempty" jsonschema:"messages (the person's), replies (the agent's), tools (calls and results) or setup; leave out for all"`
	Project string `json:"project,omitempty" jsonschema:"limit to one project; leave out for all"`
	Page    int    `json:"page,omitempty" jsonschema:"page to return, from 1"`
}

// Serve answers one agent over standard input and output until it is done. It
// loads the library behind its first answers: OpenCode starts an agent without
// tools if a server takes longer than two seconds.
func Serve(ctx context.Context, load func() (*library.Library, error)) error {
	load = sync.OnceValues(load)
	go func() { _, _ = load() }()
	return newServer(load).Run(ctx, &mcp.StdioTransport{})
}

func newServer(load func() (*library.Library, error)) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: Name, Version: buildinfo.String()}, nil)
	add(server, load, overviewTool, "List every session and setup file, with dates, sizes, failures and models.",
		func(l *library.Library, in listInput) (string, error) { return l.Overview(in.Project, in.Page), nil })
	add(server, load, messagesTool, "Read everything the person wrote, across all sessions, oldest first.",
		func(l *library.Library, in listInput) (string, error) { return l.Messages(in.Project, in.Page), nil })
	add(server, load, readTool, "Read a session or setup file in order. Long entries are shortened.",
		func(l *library.Library, in readInput) (string, error) { return l.Read(in.Source, in.From), nil })
	add(server, load, entryTool, "Read one entry in full, including what a tool returned.",
		func(l *library.Library, in entryInput) (string, error) { return l.ReadEntry(in.Source, in.Entry), nil })
	add(server, load, searchTool, "Search all sessions and setup files. Also says how many places and sessions match.",
		func(l *library.Library, in searchInput) (string, error) {
			return l.Search(library.Query{Pattern: in.Pattern, In: library.Where(in.In), Project: in.Project}, in.Page)
		})
	return server
}

func add[In any](server *mcp.Server, load func() (*library.Library, error), name, description string, answer func(*library.Library, In) (string, error)) {
	mcp.AddTool(server, &mcp.Tool{
		Name: name, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		l, err := load()
		if err != nil {
			return nil, nil, err
		}
		s, err := answer(l, in)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}, nil, nil
	})
}
