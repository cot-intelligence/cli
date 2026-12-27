package text

import "testing"

func TestCount(t *testing.T) {
	for n, want := range map[int]string{0: "0 tokens", 1: "1 token", 999: "999 tokens", 1000: "1,000 tokens", 1234567: "1,234,567 tokens"} {
		if got := Count(n, "token"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
