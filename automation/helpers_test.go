package automation

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	model.BaseDir = ".."
	os.Exit(m.Run())
}
