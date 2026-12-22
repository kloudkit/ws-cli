package cli

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/kloudkit/ws-cli/internals/prompt"
)

const (
	codeFailure = 1
	codeUsage   = 2
	codeAborted = 130
)

type ExitError struct{ Code int }

func (e ExitError) Error() string { return fmt.Sprintf("exit code %d", e.Code) }

func Exit(code int) error { return ExitError{code} }

type coded struct {
	error
	code int
}

func (c coded) Unwrap() error { return c.error }

func Failure(err error) error { return coded{err, codeFailure} }
func Usage(err error) error   { return coded{err, codeUsage} }

func Usagef(format string, args ...any) error { return Usage(fmt.Errorf(format, args...)) }

var recorded atomic.Int32

func settle(err error) error {
	var exit ExitError

	switch {
	case err == nil:
		return nil
	case errors.Is(err, prompt.ErrAborted):
		exit.Code = codeAborted
	case errors.As(err, &exit):
	case errors.As(err, new(coded)):
		return err
	default:
		return Failure(err)
	}

	recorded.Store(int32(exit.Code))

	return nil
}

func Execute(run func() error) error {
	recorded.Store(0)

	err := run()
	if code := int(recorded.Load()); err == nil && code != 0 {
		return Exit(code)
	}

	return err
}

func ExitCode(err error) int {
	var (
		exit   ExitError
		marked coded
	)

	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.Code
	case errors.As(err, &marked):
		return marked.code
	}

	return codeUsage
}
