package pterm

import (
	"errors"
	"slices"
)

// Errors returned by prompts. A prompt may wrap them with detail, so check
// with [errors.Is]. A timeout has no error here: ShowContext returns
// [context.DeadlineExceeded] when the deadline of its context passed.
//
//	name, err := pterm.NewInput("Project name").Show()
//	switch {
//	case errors.Is(err, pterm.ErrCanceled), errors.Is(err, pterm.ErrInterrupted):
//		return nil // the person left; the prompt printed its line
//	case err != nil:
//		return err
//	}
var (
	// ErrCanceled reports that the user dismissed a prompt, by default
	// with Esc. The prompt leaves the line "▲ question  canceled".
	//
	// The function of [Flow.Run] and [Flow.RunContext] may return it to
	// end the flow as canceled, not as failed.
	ErrCanceled = errors.New("pterm: canceled")

	// ErrInterrupted reports that Ctrl+C ended a prompt, or that a signal
	// ended a spinner while the function of [Spinner.Run] ran. Handle it
	// like [ErrCanceled]: the person wants out.
	//
	// By default the program rarely sees it. PTerm restores the terminal
	// and sends the interrupt signal to the process, which ends a program
	// without a signal handler right there. A program that handles the
	// signal, or sets [Output.WithSignalReraise] to false, gets this error
	// from Show.
	ErrInterrupted = errors.New("pterm: interrupted")

	// ErrInputClosed reports that the input of a prompt ended before the
	// user answered: the terminal went away, or a script that feeds the
	// prompt ran out of keys. It is not a cancel: nobody decided anything.
	// It does not match [io.EOF].
	ErrInputClosed = errors.New("pterm: input closed")

	// ErrNotInteractive reports that a prompt could not ask because its
	// output is static (no terminal, CI, or an AI agent) and the prompt has
	// no default answer. The error names the question and the option that
	// sets a default:
	//
	//	pterm: not interactive: "Project name" has no default answer, set one with WithDefault
	//
	// The error a prompt returns is a value of its own that carries the
	// question, so it does not equal ErrNotInteractive: test it with
	// errors.Is(err, ErrNotInteractive), which matches, and not with ==.
	//
	// A program meant to run unattended gives every prompt a default, or
	// asks only when [Output.Interactive] reports true.
	ErrNotInteractive = errors.New("pterm: not interactive")
)

// ErrorWithHint returns an error that wraps err and carries hint, one line
// that tells the reader what to do about it. The error block of [Error],
// [Fatal] and [NewCalloutFromError] shows the hint under the message. The
// text of the returned error is that of err; [errors.Is] and [errors.As]
// see through it. A nil err gives nil.
//
// Attach the hint where the cause is known and print the error where the
// program ends:
//
//	return pterm.ErrorWithHint(err, "Run acme doctor to see where acme looks for it")
//
// Any error in the chain with a method Hint() string supplies a hint the
// same way, so a package can give hints without importing PTerm. The
// outermost hint wins.
func ErrorWithHint(err error, hint string) error {
	if err == nil {
		return nil
	}

	return &hinted{err: err, hint: hint}
}

// hinted is an error with a hint for the reader.
type hinted struct {
	err  error
	hint string
}

func (h *hinted) Error() string { return h.err.Error() }

func (h *hinted) Unwrap() error { return h.err }

// Hint returns the hint, which is how the error block finds it.
func (h *hinted) Hint() string { return h.hint }

// hintOf returns the outermost hint in the chain of err, or "". It looks
// at the errors of the chain in the order of [errors.As], at most
// [maxCauses] of them, so that a chain that wraps itself ends.
func hintOf(err error) string {
	hint, visits := "", 0

	var walk func(err error) bool

	walk = func(err error) bool {
		if err == nil || visits >= maxCauses {
			return false
		}

		visits++

		if carrier, ok := err.(interface{ Hint() string }); ok {
			hint = carrier.Hint()

			return true
		}

		var carrier interface{ Hint() string }
		if as, ok := err.(interface{ As(target any) bool }); ok && as.As(&carrier) && carrier != nil {
			hint = carrier.Hint()

			return true
		}

		return slices.ContainsFunc(unwrap(err), walk)
	}

	walk(err)

	return hint
}
