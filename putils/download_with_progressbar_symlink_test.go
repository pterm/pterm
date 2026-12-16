package putils

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadFileWithProgressbarFollowsOutputSymlink(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	t.Cleanup(server.Close)

	dir := t.TempDir()
	output := filepath.Join(dir, "download.bin")
	targetPath := filepath.Join(dir, "target.bin")

	if err := os.Symlink("target.bin", output); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("cannot create a symlink: %v", err)
		}

		t.Fatal(err)
	}

	require.NoError(t, DownloadFileWithProgressbar(discardProgressbar(), output, server.URL, 0o640))
	require.NoError(t, os.WriteFile(targetPath, []byte("old contents"), 0o600))
	require.NoError(t, DownloadFileWithProgressbar(discardProgressbar(), output, server.URL, 0o600))

	target, err := os.Readlink(output)
	require.NoError(t, err)
	assert.Equal(t, "target.bin", target)

	got, err := os.ReadFile(targetPath) //nolint:gosec // Path is test-controlled.
	require.NoError(t, err)
	assert.Equal(t, "payload", string(got))

	info, err := os.Stat(targetPath)
	require.NoError(t, err)

	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestDownloadFileWithProgressbarFollowsNestedSymlinkTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix symlink resolution")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	t.Cleanup(server.Close)

	dir := t.TempDir()
	storage := filepath.Join(dir, "storage")
	nested := filepath.Join(storage, "nested")
	require.NoError(t, os.MkdirAll(nested, 0o700))
	require.NoError(t, os.Symlink(nested, filepath.Join(dir, "current")))
	output := filepath.Join(dir, "download.bin")
	require.NoError(t, os.Symlink("current/../target.bin", output))

	require.NoError(t, DownloadFileWithProgressbar(discardProgressbar(), output, server.URL, 0o600))

	target, err := os.ReadFile(filepath.Join(storage, "target.bin")) //nolint:gosec // Path is test-controlled.
	require.NoError(t, err)
	assert.Equal(t, "payload", string(target))
	assert.NoFileExists(t, filepath.Join(dir, "target.bin"))
}
