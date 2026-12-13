//go:build !unix && !windows

package screen

import "os"

// raiseSignal does nothing: the platform cannot signal the own process.
func raiseSignal(os.Signal) {}
