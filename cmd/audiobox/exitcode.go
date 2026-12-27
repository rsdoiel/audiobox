package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"syscall"

	"modernc.org/sqlite"

	"github.com/rsdoiel/audiobox"
)

// toolName prefixes every error and warning line (workspace DR-0011).
const toolName = "audiobox"

/** exitClass is one row of the workspace exit-code table (workspace DR-0003):
 * a class name a machine-readable caller can match on, and the number the
 * process exits with.
 *
 * Fields:
 *   Name (string) — the class name in -fmt json error output, for example
 *                   "no_input".
 *   Code (int)    — the process exit status.
 *
 * Example:
 *   os.Exit(classNoInput.Code) // 66
 */
type exitClass struct {
	Name string
	Code int
}

// The classes of the workspace table. 64 is deliberately absent: usage is 2.
var (
	classOK           = exitClass{"ok", 0}
	classNegative     = exitClass{"negative", 1}
	classUsage        = exitClass{"usage", 2}
	classData         = exitClass{"data", 65}
	classNoInput      = exitClass{"no_input", 66}
	classUnavailable  = exitClass{"unavailable", 69}
	classInternal     = exitClass{"internal", 70}
	classCantCreate   = exitClass{"cant_create", 73}
	classIO           = exitClass{"io", 74}
	classTempFail     = exitClass{"temp_fail", 75}
	classNoPermission = exitClass{"no_permission", 77}
	classConfig       = exitClass{"config", 78}
)

// allExitClasses lists every class, so a test can check the table as a whole.
var allExitClasses = []exitClass{
	classOK, classNegative, classUsage, classData, classNoInput, classUnavailable,
	classInternal, classCantCreate, classIO, classTempFail, classNoPermission, classConfig,
}

/** classedError carries an exit class with an error. Error and Unwrap forward
 * to the wrapped error, so a message reads as it would unclassified, and
 * errors.Is and errors.As reach the cause.
 *
 * Fields:
 *   class (exitClass) — the class the error exits with.
 *   err   (error)     — the underlying error.
 *
 * Example:
 *   return usagef("search requires a QUERY argument")
 */
type classedError struct {
	class exitClass
	err   error
}

func (c *classedError) Error() string { return c.err.Error() }
func (c *classedError) Unwrap() error { return c.err }

/** classErrorf is fmt.Errorf that marks its result with a class. %w works as
 * it does in fmt.Errorf.
 *
 * Parameters:
 *   class  (exitClass) — the class to give the error.
 *   format (string)    — a fmt.Errorf format.
 *   a      (...any)    — the format's arguments.
 *
 * Returns:
 *   error — a *classedError.
 *
 * Example:
 *   return classErrorf(classConfig, "parsing %s: %w", path, err)
 */
func classErrorf(class exitClass, format string, a ...any) error {
	return &classedError{class: class, err: fmt.Errorf(format, a...)}
}

/** usagef marks an error as a wrong command line (exit 2): nothing was
 * attempted.
 *
 * Parameters:
 *   format (string) — a fmt.Errorf format.
 *   a      (...any) — the format's arguments.
 *
 * Returns:
 *   error — a *classedError of classUsage.
 *
 * Example:
 *   return usagef("unknown action %q", action)
 */
func usagef(format string, a ...any) error { return classErrorf(classUsage, format, a...) }

/** negativef marks an error as a normal negative answer (exit 1): the command
 * ran correctly and the answer is no, such as no matches or no such record.
 *
 * Parameters:
 *   format (string) — a fmt.Errorf format.
 *   a      (...any) — the format's arguments.
 *
 * Returns:
 *   error — a *classedError of classNegative.
 *
 * Example:
 *   return negativef("no results found for %q", query)
 */
func negativef(format string, a ...any) error { return classErrorf(classNegative, format, a...) }

/** classify returns the exit class of err, and whether anything classified it.
 * An explicit class (the outermost *classedError) wins. Otherwise the standard
 * library and the drivers classify themselves: a missing file is no_input, a
 * refused one no_permission, an existing target cant_create, any other file
 * error io, a network error unavailable (an address already in use is
 * temp_fail), a bad configuration config, a missing row negative, and a SQLite
 * error by its result code. An error nothing classified is classInternal with
 * classified false. nil is classOK.
 *
 * Parameters:
 *   err (error) — the error to classify; may be nil.
 *
 * Returns:
 *   exitClass — the class.
 *   bool      — false only when nothing classified err.
 *
 * Example:
 *   class, ok := classify(fmt.Errorf("read: %w", fs.ErrNotExist)) // classNoInput, true
 */
func classify(err error) (exitClass, bool) {
	if err == nil {
		return classOK, true
	}
	var ce *classedError
	if errors.As(err, &ce) {
		return ce.class, true
	}
	if errors.Is(err, audiobox.ErrNoAudioFolder) && !errors.As(err, new(*audiobox.ArgError)) {
		return classNoInput, true
	}
	var cfg *audiobox.ConfigError
	if errors.As(err, &cfg) {
		return classConfig, true
	}
	var opmlErr *audiobox.OPMLError
	if errors.As(err, &opmlErr) {
		return classData, true
	}
	var fetchErr *audiobox.FetchError
	var stateErr *audiobox.StateError
	var argErr *audiobox.ArgError
	switch {
	case errors.As(err, &argErr):
		return classUsage, true
	case errors.As(err, &stateErr):
		return classNegative, true
	case errors.As(err, &fetchErr):
		return classUnavailable, true
	}
	if errors.Is(err, sql.ErrNoRows) {
		return classNegative, true
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		if errors.Is(err, fs.ErrPermission) {
			return classNoPermission, true
		}
		return sqliteClass(se.Code()), true
	}
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	if errors.As(err, &syn) || errors.As(err, &typ) || errors.Is(err, io.ErrUnexpectedEOF) {
		return classData, true
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return classNoInput, true
	case errors.Is(err, fs.ErrPermission):
		return classNoPermission, true
	case errors.Is(err, fs.ErrExist):
		return classCantCreate, true
	case errors.Is(err, syscall.EADDRINUSE):
		return classTempFail, true
	}
	// Network errors by concrete type first: a refused connection wraps an
	// *os.SyscallError, which the file errors below would call a failed write.
	var oe *net.OpError
	var ue *url.Error
	var de *net.DNSError
	if errors.As(err, &oe) || errors.As(err, &ue) || errors.As(err, &de) {
		return classUnavailable, true
	}
	var pe *fs.PathError
	var le *os.LinkError
	var sce *os.SyscallError
	if errors.As(err, &pe) || errors.As(err, &le) || errors.As(err, &sce) {
		return classIO, true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return classUnavailable, true
	}
	return classInternal, false
}

/** exitCodeFor is the class main exits with for err: what classify says, and
 * internal (70) for an error nothing classified, so an unclassified site shows
 * up as a bug instead of hiding as a negative answer.
 *
 * Parameters:
 *   err (error) — the error a command returned; may be nil.
 *
 * Returns:
 *   exitClass — the class to exit with and to report in the JSON object.
 *
 * Example:
 *   os.Exit(exitCodeFor(err).Code)
 */
func exitCodeFor(err error) exitClass {
	class, _ := classify(err)
	return class
}

/** sqliteClass maps a SQLite result code to an exit class: busy or locked
 * (SQLITE_BUSY 5, SQLITE_LOCKED 6) is temp_fail, since a retry may succeed; a
 * corrupt file or one that is not a database (SQLITE_CORRUPT 11, SQLITE_NOTADB
 * 26) and a constraint violation (SQLITE_CONSTRAINT 19) are data; any other
 * code is io. Extended result codes carry the primary code in their low byte.
 *
 * Parameters:
 *   code (int) — the driver's result code, possibly an extended one.
 *
 * Returns:
 *   exitClass — temp_fail, data or io.
 *
 * Example:
 *   sqliteClass(5) // classTempFail
 */
func sqliteClass(code int) exitClass {
	switch code & 0xff {
	case 5, 6:
		return classTempFail
	case 11, 19, 26:
		return classData
	}
	return classIO
}

/** reportError writes err the way every audiobox failure is reported and
 * returns the exit status. The error goes to standard error as one plain line
 * prefixed with the tool name, in every mode. When jsonMode is set it is also
 * written to standard output as {"error", "class", "code"}, so standard output
 * stays valid JSON (workspace DR-0011).
 *
 * Parameters:
 *   stdout   (io.Writer) — where the JSON error object goes.
 *   stderr   (io.Writer) — where the plain line goes.
 *   jsonMode (bool)      — true when -fmt json is in effect.
 *   err      (error)     — the failure; nil returns 0 and writes nothing.
 *
 * Returns:
 *   int — the exit status for err's class.
 *
 * Example:
 *   os.Exit(reportError(os.Stdout, os.Stderr, false, usagef("bad")))
 */
func reportError(stdout, stderr io.Writer, jsonMode bool, err error) int {
	if err == nil {
		return 0
	}
	class := exitCodeFor(err)
	fmt.Fprintf(stderr, "%s: %s\n", toolName, err)
	if jsonMode {
		data, _ := json.Marshal(struct {
			Error string `json:"error"`
			Class string `json:"class"`
			Code  int    `json:"code"`
		}{err.Error(), class.Name, class.Code})
		fmt.Fprintln(stdout, string(data))
	}
	return class.Code
}
