package toolserver

import (
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/setup"
)

func TestServer(t *testing.T) {
	l := library.New(nil, []setup.Doc{{Name: "global/CLAUDE.md", Text: "Be brief."}})
	here, there := mcp.NewInMemoryTransports()
	loaded := make(chan struct{})
	server, err := newServer(func() (*library.Library, error) {
		<-loaded
		return l, nil
	}).Connect(t.Context(), there, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Close() }()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	list, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	want := Tools()
	slices.Sort(want)
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Errorf("tools = %v, want %v", names, want)
	}

	// It said what it offers before the library was there.
	close(loaded)

	call := func(name string, args map[string]any) (string, bool) {
		t.Helper()
		result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return result.Content[0].(*mcp.TextContent).Text, result.IsError
	}
	for name, args := range map[string]map[string]any{
		overviewTool: {}, readTool: {"source": "global/CLAUDE.md"}, entryTool: {"source": "global/CLAUDE.md", "entry": 1},
		searchTool: {"pattern": "brief", "in": "setup"},
	} {
		if got, failed := call(name, args); failed || !strings.Contains(got, "global/CLAUDE.md") && !strings.Contains(got, "Be brief.") {
			t.Errorf("%s: %s", name, got)
		}
	}
	if _, failed := call(searchTool, map[string]any{"pattern": "("}); !failed {
		t.Error("a broken pattern should be reported, so the agent can fix it")
	}
}
