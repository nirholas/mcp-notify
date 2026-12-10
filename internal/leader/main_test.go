package leader

import (
	"os"
	"testing"

	"github.com/nirholas/mcp-notify/test/helpers"
)

func TestMain(m *testing.M) {
	code := m.Run()
	helpers.StopShared()
	os.Exit(code)
}
