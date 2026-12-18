package term

import "strings"

// isPtyName reports whether name is the pipe name of a Cygwin or MSYS2 pty,
// such as `\msys-1888ae32e00d56aa-pty0-to-master`. Programs in mintty, which
// hosts Git Bash, see their terminal as such a named pipe instead of a
// console, yet the terminal interprets escape sequences like any other.
func isPtyName(name string) bool {
	name = strings.TrimPrefix(name, `\Device\NamedPipe`)

	name, ok := strings.CutPrefix(name, `\`)
	if !ok {
		return false
	}

	// Newer Cygwin releases append more fields, so only the first five count.
	fields := strings.Split(name, "-")
	if len(fields) < 5 {
		return false
	}

	if fields[0] != "msys" && fields[0] != "cygwin" {
		return false
	}

	if !isHex(fields[1]) {
		return false
	}

	number, ok := strings.CutPrefix(fields[2], "pty")
	if !ok || !isDigits(number) {
		return false
	}

	return (fields[3] == "from" || fields[3] == "to") && fields[4] == "master"
}

func isHex(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}

	return true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}
