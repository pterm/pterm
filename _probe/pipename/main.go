//go:build windows

// Diagnostic for the CI probe branch only.
package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

func describe(w io.Writer, label string, h windows.Handle) {
	kind, err := windows.GetFileType(h)
	var mode uint32
	cerr := windows.GetConsoleMode(h, &mode)
	var info [4 + 2*1024]byte
	ierr := windows.GetFileInformationByHandleEx(h, windows.FileNameInfo, &info[0], uint32(len(info)))
	n := binary.LittleEndian.Uint32(info[:4]) / 2
	name := ""
	if ierr == nil && n < 1024 {
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(info[4+2*i:])
		}
		name = windows.UTF16ToString(u)
	}
	fmt.Fprintf(w, "%s: handle=%#x type=%d (%v) console=%v mode=%#x fileNameInfo err=%v len=%d name=%q\n",
		label, h, kind, err, cerr, mode, ierr, n, name)
}

func main() {
	var w io.Writer = os.Stdout
	if len(os.Args) > 1 {
		f, err := os.Create(os.Args[1])
		if err != nil {
			panic(err)
		}
		defer f.Close()
		w = f
	}
	v := windows.RtlGetVersion()
	fmt.Fprintf(w, "windows %d.%d.%d product\n", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	describe(w, "stdin", windows.Handle(os.Stdin.Fd()))
	describe(w, "stdout", windows.Handle(os.Stdout.Fd()))
	describe(w, "stderr", windows.Handle(os.Stderr.Fd()))

	path := `\\.\pipe\msys-0123456789abcdef-pty0-to-master`
	p16 := windows.StringToUTF16Ptr(path)
	srv, err := windows.CreateNamedPipe(p16, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE, windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, nil)
	fmt.Fprintf(w, "CreateNamedPipe err=%v\n", err)
	if err == nil {
		describe(w, "server", srv)
		cli, err := windows.CreateFile(p16, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
		fmt.Fprintf(w, "CreateFile err=%v\n", err)
		if err == nil {
			describe(w, "client", cli)
		}
		srv2, err := windows.CreateNamedPipe(p16, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE, windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, nil)
		if err == nil {
			describe(w, "server2 (unconnected)", srv2)
		}
	}
	srv3, err := windows.CreateNamedPipe(p16, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED, windows.PIPE_TYPE_BYTE, windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, nil)
	if err == nil {
		describe(w, "server3 overlapped", srv3)
	}
}
