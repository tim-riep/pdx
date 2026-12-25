// Package msg provides the errors of pdx: an English text with a stable
// code such as PDX-FO-101. docs/messages.md lists all codes. Programs react
// to the code, the text may change between versions.
package msg

import (
	"errors"
	"fmt"
	"strings"
)

// Coded is an error with a message code.
type Coded interface {
	error
	// MessageCode returns the code, such as PDX-FO-101.
	MessageCode() string
	// MessageText returns the text without the code.
	MessageText() string
}

// Error is a message with code. Err is the wrapped error, if any.
type Error struct {
	Code string
	Text string
	Err  error
}

// Error returns code and text, "PDX-IMG-101: ...".
func (e *Error) Error() string { return Join(e.Code, e.Text) }

// Unwrap returns the wrapped error.
func (e *Error) Unwrap() error { return e.Err }

// MessageCode implements Coded.
func (e *Error) MessageCode() string { return e.Code }

// MessageText implements Coded.
func (e *Error) MessageText() string { return e.Text }

// New creates an error with code and text.
func New(code, text string) error { return &Error{Code: code, Text: text} }

// Errorf creates an error with code and formatted text. If the arguments
// contain an error that already has a code, its code applies: it names the
// cause, the text around it only the place.
func Errorf(code, format string, args ...any) error {
	c, text := Format(code, format, args...)
	e := &Error{Code: c, Text: text}
	for _, a := range args {
		if err, ok := a.(error); ok {
			e.Err = err
			break
		}
	}
	return e
}

// Format formats like Errorf, but returns code and text separately, for error
// types with their own fields.
func Format(code, format string, args ...any) (string, string) {
	plain := make([]any, len(args))
	for i, a := range args {
		plain[i] = a
		err, ok := a.(error)
		if !ok {
			continue
		}
		if c := Code(err); c != "" {
			code = c
		}
		plain[i] = Text(err)
	}
	return code, fmt.Sprintf(strings.ReplaceAll(format, "%w", "%v"), plain...)
}

// Code returns the message code of an error, empty if it has none.
func Code(err error) string {
	var c Coded
	if errors.As(err, &c) {
		return c.MessageCode()
	}
	return ""
}

// Text returns the text of an error without its code.
func Text(err error) string {
	if c, ok := err.(Coded); ok {
		return c.MessageText()
	}
	return err.Error()
}

// Join puts code and text together. Without a code only the text remains.
func Join(code, text string) string {
	if code == "" {
		return text
	}
	return code + ": " + text
}
