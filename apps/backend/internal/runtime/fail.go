package runtime

import "errors"

type FailError struct {
	Reason string
	Cause  error
}

func NewFail(reason string) FailError {
	return FailError{Reason: reason}
}

func Fail(err error) FailError {
	if err == nil {
		return FailError{Reason: "failed"}
	}
	return FailError{Reason: err.Error(), Cause: err}
}

func (e FailError) Error() string {
	if e.Reason != "" {
		return e.Reason
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "failed"
}

func (e FailError) Unwrap() error {
	return e.Cause
}

func (e FailError) Is(target error) bool {
	_, ok := target.(FailError)
	return ok
}

func failReason(err error) (string, bool) {
	var fail FailError
	if errors.As(err, &fail) {
		return fail.Error(), true
	}
	return "", false
}
