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

	var (
		exit  ExitError
		usage usageError
	)

	switch {
	case errors.As(err, &exit):
		recorded.Store(int32(exit.Code))
		return nil
	case errors.As(err, &usage):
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
	var (
		exit   ExitError
		failed failure
	)

	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.Code
	case errors.As(err, &failed):
		return codeFailure
	}

	return codeUsage
}
