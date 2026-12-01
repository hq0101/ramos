// Package apperror carries stable codes for user-facing errors. The Wails
// runtime transports only the message string, so the code travels as a
// "code: detail" prefix; the frontend translates known codes and passes
// everything else through unchanged.
package apperror

type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

// New is for self-contained application messages.
func New(code, detail string) *Error { return &Error{Code: code, Detail: detail} }

// Wrap keeps the underlying English detail for diagnosis.
func Wrap(code string, err error) *Error { return &Error{Code: code, Detail: err.Error()} }