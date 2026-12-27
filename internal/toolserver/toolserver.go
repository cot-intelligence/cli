// Package toolserver offers a library to a coding agent as read-only tools,
// over the Model Context Protocol. These are the only tools it gets.
package toolserver

import (
	"context"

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

// Serve answers one agent over standard input and output until it is done.
func Serve(ctx context.Context, l *library.Library) error {
	return newServer(l).Run(ctx, &mcp.StdioTransport{})
}

func newServer(l *library.Library) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: Name, Version: buildinfo.String()}, nil)
	add(server, overviewTool, "List every session and setup file, with dates, sizes, failures and models.",
		func(in listInput) (string, error) { return l.Overview(in.Project, in.Page), nil })
	add(server, messagesTool, "Read everything the person wrote, across all sessions, oldest first.",
		func(in listInput) (string, error) { return l.Messages(in.Project, in.Page), nil })
	add(server, readTool, "Read a session or setup file in order. Long entries are shortened.",
		func(in readInput) (string, error) { return l.Read(in.Source, in.From), nil })
	add(server, entryTool, "Read one entry in full, including what a tool returned.",
		func(in entryInput) (string, error) { return l.ReadEntry(in.Source, in.Entry), nil })
	add(server, searchTool, "Search all sessions and setup files. Also says how many places and sessions match.",
		func(in searchInput) (string, error) {
			return l.Search(library.Query{Pattern: in.Pattern, In: library.Where(in.In), Project: in.Project}, in.Page)
		})
	return server
}

func add[In any](server *mcp.Server, name, description string, answer func(In) (string, error)) {
	mcp.AddTool(server, &mcp.Tool{
		Name: name, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		s, err := answer(in)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}, nil, nil
	})
}
