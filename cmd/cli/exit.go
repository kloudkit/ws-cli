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

func Exit(code int) error {
	if code == 0 {
		return nil
	}

	return ExitError{code}
}

type usageError struct{ error }

func Usagef(format string, args ...any) error { return usageError{fmt.Errorf(format, args...)} }

func Usage(err error) error {
	if err == nil {
		return nil
	}

	return usageError{err}
}

type failure struct{ error }

func (f failure) Unwrap() error { return f.error }

func Failure(err error) error { return failure{err} }

var recorded atomic.Int32

func aborted(err error) error {
	if errors.Is(err, prompt.ErrAborted) {
		recorded.Store(codeAborted)
		return nil
	}

	return err
}

func settle(err error) error {
	if err = aborted(err); err == nil {
		return nil
	}

	if exit, ok := errors.AsType[ExitError](err); ok {
		recorded.Store(int32(exit.Code))
		return nil
	}

	if _, ok := errors.AsType[usageError](err); ok {
		return err
	}

	return Failure(err)
}

func Execute(run func() error) error {
	recorded.Store(0)

	if err := run(); err != nil {
		return err
	}

	return Exit(int(recorded.Load()))
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}

	if exit, ok := errors.AsType[ExitError](err); ok {
		return exit.Code
	}

	if _, ok := errors.AsType[failure](err); ok {
		return codeFailure
	}

	return codeUsage
}
