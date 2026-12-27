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
	{regexp.MustCompile(`[A-Za-z0-9_~.-]{3}\dQ~[A-Za-z0-9_~.-]{31,34}`), mask}, // Azure client secret
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`), mask},
	// Credentials identified by what surrounds them.
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`), "$1 " + mask},
	{regexp.MustCompile(`(://[^/\s:@]*:)[^/\s@]+@`), "${1}" + mask + "@"},
	{regexp.MustCompile(`(?i)([A-Z0-9_-]*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)["']?\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s"',;&|)]+)`), "${1}" + mask},
	{regexp.MustCompile(`(?i)(--?(?:password|passwd|secret|token|api-?key)\s+)("[^"]*"|'[^']*'|[^\s-]\S*)`), "${1}" + mask},
}

var (
	// Each token is its prefix and a value, or only a value.
	token = regexp.MustCompile(`\b(?:(?:sk|pk|rk)[-_]|gh[pousr]_|github_pat_|glpat-|xox[a-z]-|npm_|hf_|AIza)([A-Za-z0-9_-]{16,})|([A-Za-z0-9_~.-]{3}\dQ~[A-Za-z0-9_~.-]{31,34})`)
	keyID = regexp.MustCompile(`\b(?:AKIA|ASIA)([A-Z0-9]{16})\b`)
	upper = regexp.MustCompile(`[A-Z]`)
	lower = regexp.MustCompile(`[a-z]`)
)

// HasToken reports whether a text holds a real key or token. Unlike Text, which
// rather hides too much, it leaves out what may be a name or made up for a test.
func HasToken(s string) bool {
	for _, m := range token.FindAllStringSubmatch(s, -1) {
		if value := m[1] + m[2]; upper.MatchString(value) && lower.MatchString(value) && !isMadeUp(value) {
			return true
		}
	}
	for _, m := range keyID.FindAllStringSubmatch(s, -1) {
		if !isMadeUp(m[1]) {
			return true
		}
	}
	return false
}

// isMadeUp recognizes values that a person thought up, such as "abcdef123456".
// Random ones hardly ever have few characters or six in a row.
func isMadeUp(value string) bool {
	const fewest, longest = 8, 6
	value = strings.ToLower(value)
	if strings.Contains(value, "example") || strings.Contains(value, "your") {
		return true
	}
	distinct := map[byte]bool{}
	run := 1
	for i := range len(value) {
		distinct[value[i]] = true
		if i > 0 && value[i] == value[i-1]+1 {
			run++
		} else {
			run = 1
		}
		if run == longest {
			return true
		}
	}
	return len(distinct) < fewest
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
