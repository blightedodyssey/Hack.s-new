package provider

import (
	"net/url"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Elsewhere returns the host of an address that an official tool sends its
// requests to, or "" when it belongs to one of the domains of the company that
// makes the tool. Only the host, because the rest of an address can hold a key.
func Elsewhere(address string, domains ...string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return ""
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return "another address"
	}
	for _, d := range domains {
		if name := strings.ToLower(u.Hostname()); name == d || strings.HasSuffix(name, "."+d) {
			return ""
		}
	}
	return textsafe.Line(u.Host)
}
