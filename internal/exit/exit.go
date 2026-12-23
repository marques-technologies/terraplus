// Package exit defines the CLI exit codes and the errors that carry them.
package exit

import (
	"errors"
	"fmt"
)

const (
	OK       = 0
	Failure  = 1 // execution failure or a module outside the supported scope
	Usage    = 2 // invalid or missing arguments
	Conflict = 3 // conflict with what the module already has
)

// Error is an error with a defined exit code.
type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func Failuref(format string, a ...any) error  { return &Error{Failure, fmt.Sprintf(format, a...)} }
func Usagef(format string, a ...any) error    { return &Error{Usage, fmt.Sprintf(format, a...)} }
func Conflictf(format string, a ...any) error { return &Error{Conflict, fmt.Sprintf(format, a...)} }

// Code returns the exit code of err. Errors without a code are execution failures.
func Code(err error) int {
	if err == nil {
		return OK
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return Failure
}
