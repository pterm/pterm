package putils

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pterm/pterm"
)

func discardProgressbar() *pterm.ProgressbarPrinter {
	return pterm.DefaultProgressbar.WithWriter(io.Discard)
}

func TestDownloadFileWithProgressbar(t *testing.T) {
	payload := bytes.Repeat([]byte("pterm test payload "), 1000)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)

	outputPath := filepath.Join(t.TempDir(), "download.bin")

	const mode = 0o640
	err := DownloadFileWithProgressbar(discardProgressbar(), outputPath, server.URL, mode)
	require.NoError(t, err)

	originalInfo, err := os.Stat(outputPath)
	require.NoError(t, err)

	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(mode), originalInfo.Mode().Perm())
	}

	require.NoError(t, os.WriteFile(outputPath, []byte("old contents"), 0o600))
	require.NoError(t, DownloadFileWithProgressbar(discardProgressbar(), outputPath, server.URL, mode))

	written, err := os.ReadFile(outputPath) //nolint:gosec // Path is test-controlled.
	require.NoError(t, err)
	assert.Equal(t, payload, written)

	info, err := os.Stat(outputPath)
	require.NoError(t, err)

	if runtime.GOOS != "windows" {
		assert.Equal(t, originalInfo.Mode().Perm(), info.Mode().Perm())
	}
}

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

func TestDownloadFileWithProgressbarInvalidOutputPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("data"))
	}))
	t.Cleanup(server.Close)

	outputPath := filepath.Join(t.TempDir(), "missing-dir", "download.bin")

	err := DownloadFileWithProgressbar(discardProgressbar(), outputPath, server.URL, 0o600)
	assert.ErrorContains(t, err, "could not create download path")
	assert.NoDirExists(t, filepath.Dir(outputPath))

	blocked := filepath.Join(t.TempDir(), "download.bin")
	require.NoError(t, os.Mkdir(blocked, 0o700))
	err = DownloadFileWithProgressbar(discardProgressbar(), blocked, server.URL, 0o600)
	assert.ErrorContains(t, err, "could not replace file")
	assert.DirExists(t, blocked)

	entries, err := os.ReadDir(filepath.Dir(blocked))
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestDownloadFileWithProgressbarConnectionError(t *testing.T) {
	// A server that is closed immediately guarantees a connection error.
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {}))
	server.Close()

	outputPath := filepath.Join(t.TempDir(), "download.bin")

	err := DownloadFileWithProgressbar(discardProgressbar(), outputPath, server.URL, 0o600)
	assert.ErrorContains(t, err, "error while downloading file")
}

func TestDownloadFileWithProgressbarMissingContentLength(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Flushing before writing forces chunked transfer encoding, so the
		// response carries no Content-Length header.
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("data"))
	}))
	t.Cleanup(server.Close)

	outputPath := filepath.Join(t.TempDir(), "download.bin")

	err := DownloadFileWithProgressbar(discardProgressbar(), outputPath, server.URL, 0o600)
	assert.ErrorContains(t, err, "could not determine file size")
}

func TestDownloadFileWithProgressbarKeepsOriginalOnFailure(t *testing.T) {
	tests := []struct {
		name          string
		status        int
		contentLength string
	}{
		{name: "HTTP error", status: http.StatusNotFound, contentLength: "4"},
		{name: "partial response", status: http.StatusOK, contentLength: "16"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", tt.contentLength)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte("data"))
			}))
			t.Cleanup(server.Close)

			dir := t.TempDir()
			output := filepath.Join(dir, "download.bin")
			original := []byte("original contents")
			require.NoError(t, os.WriteFile(output, original, 0o600))

			err := DownloadFileWithProgressbar(discardProgressbar(), output, server.URL, 0o600)
			require.Error(t, err)

			written, err := os.ReadFile(output) //nolint:gosec // Path is test-controlled.
			require.NoError(t, err)
			assert.Equal(t, original, written)

			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Len(t, entries, 1)
		})
	}
}
