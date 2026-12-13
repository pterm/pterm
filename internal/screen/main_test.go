package screen

import (
	"os"
	"testing"

	"github.com/pterm/pterm/internal/vttest"
)

func TestMain(m *testing.M) {
	os.Exit(vttest.VerifyNoLeaks(m))
}
