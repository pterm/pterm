package term

import "testing"

func TestIsPtyName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{`\msys-1888ae32e00d56aa-pty0-to-master`, true},
		{`\msys-1888ae32e00d56aa-pty0-from-master`, true},
		{`\cygwin-e022582115c10879-pty4-from-master`, true},
		{`\cygwin-E022582115C10879-pty12-to-master`, true},
		{`\Device\NamedPipe\msys-1888ae32e00d56aa-pty0-to-master`, true},
		{`\msys-1888ae32e00d56aa-pty0-to-master-nat`, true},
		{``, false},
		{`\`, false},
		{`msys-1888ae32e00d56aa-pty0-to-master`, false},
		{`\msys--pty0-to-master`, false},
		{`\msys-xyz-pty0-to-master`, false},
		{`\msys-1888ae32e00d56aa-pty-to-master`, false},
		{`\msys-1888ae32e00d56aa-ptyA-to-master`, false},
		{`\msys-1888ae32e00d56aa-tty0-to-master`, false},
		{`\msys-1888ae32e00d56aa-pty0-in-master`, false},
		{`\msys-1888ae32e00d56aa-pty0-to-slave`, false},
		{`\msys-1888ae32e00d56aa-pty0-to`, false},
		{`\mintty-1888ae32e00d56aa-pty0-to-master`, false},
		{`\Win32Pipes.00001d4c.00000002`, false},
		{`\mojo.1234.5678.91011`, false},
	}

	for _, tt := range tests {
		if got := isPtyName(tt.name); got != tt.want {
			t.Errorf("isPtyName(%q) = %v; want %v", tt.name, got, tt.want)
		}
	}
}
