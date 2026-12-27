package investigate

import "github.com/cot-intelligence/cli/internal/redact"

// Activity says in a few words what an agent uses one of cot's tools for. It
// is empty for a tool that it does not know.
func Activity(tool, pattern string) string {
	switch tool {
	case "overview":
		return "getting an overview"
	case "messages":
		return "reading your messages"
	case "read", "read_entry":
		return "reading a session"
	case "search":
		const shown = 40
		return "searching for " + redact.Line(pattern, shown)
	}
	return ""
}
