package kits

import (
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraw(t *testing.T) {
	for _, kit := range All() {
		for _, board := range kit.Boards {
			parts := kit.PartsOn(board, true)
			svg := Wiring(&kit, board, parts)
			assert.True(t, strings.HasSuffix(svg, "</svg>\n"))
			os.MkdirAll("/tmp/w/svg", 0o755)
			os.WriteFile(filepath.Join("/tmp/w/svg", kit.ID+"-"+board+".svg"), []byte(svg), 0o644)
		}
	}
}
