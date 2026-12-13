// Package term reports what an output destination can do: whether it is a
// terminal, how large it is, whether output on it may animate and ask
// questions, and which glyphs it can show. The rest of PTerm asks this
// package instead of reading the environment or the operating system itself.
//
// Every decision takes the environment as an [Env], so tests can describe any
// setup without touching the process environment. The package never keeps a
// writer beyond the call it was passed to, except for a running
// [SizeWatcher].
package term
