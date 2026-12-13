// Package input reads key presses for prompts and edits the text of a
// prompt field.
//
// A [Source] reads one input, a terminal or any other reader, through
// atomicgo.dev/keyboard and hands each key press to a callback as a [Key].
// A key carries the name a key map binds, such as "enter" or "ctrl+a", and
// the text it types. A paste is one key with all of its text.
//
// An [Editor] is the text of a field and its cursor: it inserts text of
// any length, moves and deletes by character, word and line, and lays the
// text out for a width in terminal cells. Its cursor stands between two
// grapheme clusters, so a wide character, an emoji or a letter with a
// combining mark is passed over in one step. Control characters stay in
// the text as they were entered and are drawn in caret notation, such as
// ^[ for ESC, so they never reach the terminal.
package input
