package provider

import "testing"

func TestElsewhere(t *testing.T) {
	for address, want := range map[string]string{
		"": "", " ": "", "https://api.example.com": "", "https://EXAMPLE.com:443/v1": "",
		"https://example.com.example.net": "example.com.example.net", "https://notexample.com": "notexample.com",
		"http://localhost:20128/v1": "localhost:20128", " http://[::1]:80 ": "[::1]:80",
		"https://me:made-up@example.net/made-up?key=made-up#made-up": "example.net",
		"made-up": "another address", "http://": "another address", "://": "another address", "http://a\x1b[31mb": "another address",
		"http://a\u202eb": "ab",
	} {
		if got := Elsewhere(address, "example.com"); got != want {
			t.Errorf("%q: %q, want %q", address, got, want)
		}
	}
}
