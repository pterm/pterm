package putils

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pterm/pterm"
)

// progressbarWriter counts the number of bytes written to it and adds those to a progressbar.
type progressbarWriter struct {
	pb *pterm.ProgressbarPrinter
}

func (w *progressbarWriter) Write(p []byte) (int, error) {
	w.pb.Add(len(p))
	return len(p), nil
}

// DownloadFileWithProgressbar downloads a file, by url, and writes it to outputPath.
// The download progress, will be reported via a progressbar.
func DownloadFileWithProgressbar(progressbar *pterm.ProgressbarPrinter, outputPath, url string, mode os.FileMode) error {
	path, err := downloadDestination(outputPath)
	if err != nil {
		return fmt.Errorf("could not resolve download path: %w", err)
	}

	out, err := os.CreateTemp(filepath.Dir(path), ".pterm-download-*")
	if err != nil {
		return fmt.Errorf("could not create download path: %w", err)
	}

	tempPath := out.Name()
	defer func() {
		if tempPath != "" {
			_ = out.Close()
			_ = os.Remove(tempPath)
		}
	}()

	resp, err := http.Get(url) //nolint:gosec // the URL is intentionally caller-provided
	if err != nil {
		return fmt.Errorf("error while downloading file: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("error while downloading file: unexpected status %q", resp.Status)
	}

	fileSize, err := strconv.Atoi(resp.Header.Get("Content-Length"))
	if err != nil {
		return fmt.Errorf("could not determine file size: %w", err)
	}

	pb, err := progressbar.WithTotal(fileSize).Start()
	if err != nil {
		return fmt.Errorf("could not start progressbar: %w", err)
	}

	counter := &progressbarWriter{pb: pb}
	if _, err = io.Copy(out, io.TeeReader(resp.Body, counter)); err != nil {
		return err
	}

	if err := out.Chmod(mode); err != nil {
		return fmt.Errorf("could not chmod file: %w", err)
	}

	if err := out.Close(); err != nil {
		return fmt.Errorf("could not close download: %w", err)
	}

	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("could not replace file: %w", err)
	}

	tempPath = ""

	return nil
}

func downloadDestination(outputPath string) (string, error) {
	path := filepath.Clean(outputPath)
	for range 255 {
		info, err := os.Lstat(path)
		switch {
		case os.IsNotExist(err):
			return path, nil
		case err != nil:
			return "", err
		case info.Mode()&os.ModeSymlink == 0:
			return path, nil
		}

		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}

		if !filepath.IsAbs(target) {
			dir, parentErr := filepath.EvalSymlinks(filepath.Dir(path))
			if parentErr != nil {
				return "", parentErr
			}

			target = dir + string(os.PathSeparator) + target
		}

		targetDir, targetName := filepath.Split(target)

		resolvedDir, err := filepath.EvalSymlinks(targetDir)
		if err != nil {
			return "", err
		}

		path = filepath.Join(resolvedDir, targetName)
	}

	return "", fmt.Errorf("too many symbolic links resolving %q", outputPath)
}

// DownloadFileWithDefaultProgressbar downloads a file, by url, and writes it to outputPath.
// The download progress, will be reported via the default progressbar.
func DownloadFileWithDefaultProgressbar(title, outputPath, url string, mode os.FileMode) error {
	return DownloadFileWithProgressbar(pterm.DefaultProgressbar.WithTitle(title), outputPath, url, mode)
}
