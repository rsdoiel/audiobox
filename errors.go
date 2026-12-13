package audiobox

/** FetchError reports a remote fetch that answered but not usefully: a bad
 * HTTP status or a content type that is not audio. Its message is the wrapped
 * error's; Unwrap returns it. A caller finds the kind with errors.As.
 *
 * Fields:
 *   Err (error) — what went wrong, including the URL.
 *
 * Example:
 *   var fe *audiobox.FetchError
 *   if errors.As(err, &fe) { fmt.Println("the service answered badly") }
 */
type FetchError struct {
	Err error
}

// Error returns the wrapped error's message.
func (e *FetchError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error.
func (e *FetchError) Unwrap() error { return e.Err }

/** StateError reports an operation the current state forbids, such as moving a
 * podcast episode that was never downloaded. Its message is the wrapped
 * error's; Unwrap returns it.
 *
 * Fields:
 *   Err (error) — what the state forbids.
 *
 * Example:
 *   var se *audiobox.StateError
 *   if errors.As(err, &se) { fmt.Println("not allowed right now") }
 */
type StateError struct {
	Err error
}

// Error returns the wrapped error's message.
func (e *StateError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error.
func (e *StateError) Unwrap() error { return e.Err }

/** ArgError reports a value the caller supplied that is refused, such as a
 * destination folder that escapes the audio directory. Its message is the
 * wrapped error's; Unwrap returns it.
 *
 * Fields:
 *   Err (error) — why the value was refused.
 *
 * Example:
 *   var ae *audiobox.ArgError
 *   if errors.As(err, &ae) { fmt.Println("bad value") }
 */
type ArgError struct {
	Err error
}

// Error returns the wrapped error's message.
func (e *ArgError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error.
func (e *ArgError) Unwrap() error { return e.Err }
