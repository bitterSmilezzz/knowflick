package fragments_test

import (
	"testing"

	"knowflick.local/workbench-go/internal/fragments"
)

func TestNormalizeSourceURL(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"lower host strip fragment", "https://Example.COM/path?a=1#frag", "https://example.com/path?a=1"},
		{"http default port", "HTTP://Example.com:80", "http://example.com/"},
		{"https default port", "https://example.com:443/x", "https://example.com/x"},
		{"non-default port kept", "https://example.com:8443/x", "https://example.com:8443/x"},
		{"trim whitespace", "  https://example.com  ", "https://example.com/"},
		{"query kept", "https://example.com/search?q=%E4%B8%AD%E6%96%87", "https://example.com/search?q=%E4%B8%AD%E6%96%87"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fragments.NormalizeSourceURL(tc.raw)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeSourceURLRejectsUnsafe(t *testing.T) {
	for _, raw := range []string{
		"",
		"ftp://example.com/x",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"https://user:pass@example.com/x",
		"https://user@example.com/x",
		"not a url",
	} {
		if got, err := fragments.NormalizeSourceURL(raw); err == nil {
			t.Fatalf("expected error for %q, got %q", raw, got)
		}
	}
}
