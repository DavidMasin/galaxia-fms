package camera

import (
	"github.com/stretchr/testify/assert"
	"net/http"
	"testing"
)

func TestFilmsInPieces(t *testing.T) {
	for _, test := range []struct{ asked, dest, wanted string }{
		{"bytes=0-", "video", "bytes=0-1048575"},
		{"bytes=100-", "video", "bytes=100-1048675"},
		{"bytes=100-200", "video", "bytes=100-200"},
		{"bytes=-500", "video", "bytes=-500"},
		{"bytes=0-", "document", "bytes=0-"},
		{"bytes=x-", "video", "bytes=x-"},
		{"", "video", ""},
	} {
		request := &http.Request{Header: http.Header{}}
		request.Header.Set("Range", test.asked)
		request.Header.Set("Sec-Fetch-Dest", test.dest)
		inPieces(request)
		assert.Equal(t, test.wanted, request.Header.Get("Range"), test)
	}
}
