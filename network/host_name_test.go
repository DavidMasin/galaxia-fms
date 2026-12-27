package network

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestIsWebsiteName(t *testing.T) {
	for _, host := range []string{
		"", "10.0.100.5", "10.0.100.5:8080", "127.0.0.1:8080", "[::1]:8080", "[fe80::1%25eth0]:8080", "::1",
		"localhost:8080", "LOCALHOST", "FIELD-PC:8080", "galaxiafms.local", "GalaxiaFMS.local.:8443",
		"galaxiafms.internal:8080", "robot.galaxiafms.internal", "field-pc.lan:8080", "field-pc.tail1234.ts.net:8080",
	} {
		assert.False(t, IsWebsiteName(host), host)
	}
	for _, host := range []string{
		"evil.example", "evil.example:8080", "evil.example.:8080", "10.0.100.5.nip.io:8080", "local.evil.example",
		"galaxiafms.local.evil.example:8080", "notlocal.com", "evil.ts.net.example",
	} {
		assert.True(t, IsWebsiteName(host), host)
	}
}
