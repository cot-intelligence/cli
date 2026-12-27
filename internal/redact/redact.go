// Package redact makes text from sessions safe to print: it hides values that
// look like secrets and removes characters that could control the terminal.
package redact

import (
	"regexp"
	"strings"
	"unicode"
)

const mask = "[hidden]"

var secrets = []struct {
	pattern *regexp.Regexp
	replace string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`), mask},
	// Tokens with a recognizable prefix.
	{regexp.MustCompile(`\b(?:sk|pk|rk)[-_][A-Za-z0-9_-]{16,}`), mask},
	{regexp.MustCompile(`\b(?:gh[pousr]_|github_pat_|glpat-|xox[a-z]-|npm_|hf_|AIza)[A-Za-z0-9_-]{16,}`), mask},
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`), mask},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`), mask},
	// Credentials identified by what surrounds them.
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`), "$1 " + mask},
	{regexp.MustCompile(`(://[^/\s:@]*:)[^/\s@]+@`), "${1}" + mask + "@"},
	{regexp.MustCompile(`(?i)([A-Z0-9_-]*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)["']?\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s"',;&|)]+)`), "${1}" + mask},
	{regexp.MustCompile(`(?i)(--?(?:password|passwd|secret|token|api-?key)\s+)("[^"]*"|'[^']*'|[^\s-]\S*)`), "${1}" + mask},
}

// Text hides secrets and control characters, keeping newlines.
func Text(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	for _, secret := range secrets {
		s = secret.pattern.ReplaceAllString(s, secret.replace)
	}
	return s
}

// Line is Text on a single line, cut to at most limit characters. Secrets are
// hidden before cutting, so a shortened secret cannot slip through.
func Line(s string, limit int) string {
	runes := []rune(strings.Join(strings.Fields(Text(s)), " "))
	if len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return string(runes)
}
