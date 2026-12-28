package network

import (
	"net"
	"net/netip"
	"slices"
	"strings"
)

// Endings no website can have: nobody can register a name under them, or, under ts.net, choose where it leads.
var privateEndings = []string{".local", ".localhost", ".internal", ".lan", ".home.arpa", ".ts.net"}

// IsWebsiteName reports whether a request's Host is a name that somebody on the internet can own. The programs of the
// field are opened by an address or by a name of its own network. A website can let its own name lead to such an address
// after its page has loaded, and the browser then takes the program for a part of that website.
func IsWebsiteName(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil || !strings.Contains(host, ".") {
		// An address, or a computer's name alone.
		return false
	}
	return !slices.ContainsFunc(privateEndings, func(ending string) bool { return strings.HasSuffix(host, ending) })
}
