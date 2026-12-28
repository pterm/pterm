// Command download shows a byte bar that follows a download through a
// reader. Pick it for anything that streams: a download, an upload, a copy.
package main

import (
	"crypto/rand"
	"io"
	"os"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	const size = 29_500_000

	// WithBytes counts in decimal units, kB and MB. With an HTTP download
	// the total is resp.ContentLength, which is -1 when the server does not
	// send it: the bar then runs as a spinner that counts the bytes.
	download := pterm.NewProgress("Downloading acme-1.4.2.tar.gz", size).
		WithBytes(true).
		Start()

	// Reader moves the bar by every byte that passes through it. Random
	// bytes stand in for resp.Body here, and the pause for the network.
	body := download.Reader(rand.Reader)

	for copied := int64(0); copied < size; copied += 600_000 {
		if _, err := io.CopyN(io.Discard, body, min(600_000, size-copied)); err != nil {
			download.Fail("Download failed")
			pterm.Error.Println(err)
			os.Exit(1)
		}

		time.Sleep(50 * time.Millisecond)
	}

	download.Success("Downloaded acme-1.4.2.tar.gz")
}
