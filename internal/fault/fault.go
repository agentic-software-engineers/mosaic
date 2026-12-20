// Package fault names the kinds of errors Mosaic tells apart. Every error of a building block is of one kind, so
// whoever gets an error can ask for its kind without knowing each single error.
package fault

import "errors"

// The kinds of errors.
var (
	// ErrFailed is the kind of an error about a step that failed at something outside of Mosaic: a program that
	// ended with an error, or an answer that is not what the step needs.
	ErrFailed = errors.New("failed")
	// ErrNotExist is the kind of an error about something Mosaic does not hold.
	ErrNotExist = errors.New("does not exist")
	// ErrInvalid is the kind of an error about a value that breaks a rule.
	ErrInvalid = errors.New("invalid")
	// ErrExists is the kind of an error about something that is there already.
	ErrExists = errors.New("exists already")
	// ErrTooLarge is the kind of an error about something above a size limit.
	ErrTooLarge = errors.New("too large")
	// ErrBusy is the kind of an error about something that is in use right now.
	ErrBusy = errors.New("busy")
	// ErrUnavailable is the kind of an error about something Mosaic needs on the machine that is not ready.
	ErrUnavailable = errors.New("unavailable")
)

// fault is an error with a text of its own that is of one kind.
type fault struct {
	text string
	kind error
}

func (f *fault) Error() string {
	return f.text
}

func (f *fault) Unwrap() error {
	return f.kind
}

// Failed is a new error of the kind ErrFailed.
func Failed(text string) error {
	return &fault{text: text, kind: ErrFailed}
}

// NotExist is a new error of the kind ErrNotExist.
func NotExist(text string) error {
	return &fault{text: text, kind: ErrNotExist}
}

// Invalid is a new error of the kind ErrInvalid.
func Invalid(text string) error {
	return &fault{text: text, kind: ErrInvalid}
}

// Exists is a new error of the kind ErrExists.
func Exists(text string) error {
	return &fault{text: text, kind: ErrExists}
}

// TooLarge is a new error of the kind ErrTooLarge.
func TooLarge(text string) error {
	return &fault{text: text, kind: ErrTooLarge}
}

// Busy is a new error of the kind ErrBusy.
func Busy(text string) error {
	return &fault{text: text, kind: ErrBusy}
}

// Unavailable is a new error of the kind ErrUnavailable.
func Unavailable(text string) error {
	return &fault{text: text, kind: ErrUnavailable}
}
