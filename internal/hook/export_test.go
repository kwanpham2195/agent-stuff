package hook

import "time"

// StdinReadTimeout returns the production stdin read deadline.
func StdinReadTimeout() time.Duration { return stdinReadTimeout }

// SetStdinReadTimeout shortens the stdin read deadline for tests and returns a restore func.
func SetStdinReadTimeout(d time.Duration) func() {
	old := stdinReadTimeout
	stdinReadTimeout = d
	return func() { stdinReadTimeout = old }
}
