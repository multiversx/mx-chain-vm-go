package vmhost

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
)

const skipStackLevels = 2

// WrappableError - an interface that extends error and represents a multi-layer error
type WrappableError interface {
	error

	WrapWithMessage(errMessage string) WrappableError
	WrapWithStackTrace() WrappableError
	WrapWithError(err error, otherInfo ...string) WrappableError
	GetBaseError() error
	GetLastError() error
	GetAllErrors() []error
	GetAllErrorsAndOtherInfo() ([]error, []string)

	Unwrap() error
	Is(target error) bool
}

type errorWithLocation struct {
	err       error
	location  string
	otherInfo []string
}

type wrappableError struct {
	errsWithLocation []errorWithLocation
}

// WrapError constructs a WrappableError from an error
func WrapError(err error, otherInfo ...string) WrappableError {
	if isTypedNilWrappableError(err) {
		return nil
	}
	errAsWrappable, ok := err.(WrappableError)
	if ok {
		return errAsWrappable
	}
	return &wrappableError{
		errsWithLocation: []errorWithLocation{createErrorWithLocation(err, skipStackLevels, otherInfo...)},
	}
}

func isTypedNilWrappableError(err error) bool {
	typed, ok := err.(*wrappableError)
	return ok && typed == nil
}

// WrapWithMessage wraps the target error with a new one, created using the input message
func (werr *wrappableError) WrapWithMessage(errMessage string) WrappableError {
	return werr.wrapWithErrorWithSkipLevels(errors.New(errMessage), skipStackLevels+1)
}

// WrapWithStackTrace wraps the target error with a new one, without any message only a stack frame trace
func (werr *wrappableError) WrapWithStackTrace() WrappableError {
	return werr.wrapWithErrorWithSkipLevels(errors.New(""), skipStackLevels+1)
}

// WrapWithError wraps the target error with the provided one
func (werr *wrappableError) WrapWithError(err error, otherInfo ...string) WrappableError {
	return werr.wrapWithErrorWithSkipLevels(err, skipStackLevels+1, otherInfo...)
}

// GetBaseError gets the core error
func (werr *wrappableError) GetBaseError() error {
	if werr == nil || len(werr.errsWithLocation) == 0 {
		return nil
	}
	errs := werr.errsWithLocation
	return errs[0].err
}

// GetLastError gets the last wrapped error
func (werr *wrappableError) GetLastError() error {
	if werr == nil || len(werr.errsWithLocation) == 0 {
		return nil
	}
	errs := werr.errsWithLocation
	return errs[len(errs)-1].err
}

// GetAllErrors gets all the wrapped errors
func (werr *wrappableError) GetAllErrors() []error {
	if werr == nil {
		return nil
	}
	errs := werr.errsWithLocation
	allErrors := make([]error, 0)
	for _, err := range errs {
		allErrors = append(allErrors, err.err)
	}
	return allErrors
}

// GetAllErrorsAndOtherInfo gets all the wrapped errors + otherInfos
func (werr *wrappableError) GetAllErrorsAndOtherInfo() ([]error, []string) {
	if werr == nil {
		return nil, nil
	}
	errs := werr.errsWithLocation
	allErrors := make([]error, 0)
	allOtherInfo := make([]string, 0)
	for _, err := range errs {
		allErrors = append(allErrors, err.err)
		allOtherInfo = append(allOtherInfo, err.otherInfo...)
	}
	return allErrors, allOtherInfo
}

const maxWrappedErrors = 256

func (werr *wrappableError) wrapWithErrorWithSkipLevels(err error, skipStackLevels int, otherInfo ...string) *wrappableError {
	if werr == nil {
		if err == nil || isTypedNilWrappableError(err) {
			return nil
		}
		return &wrappableError{
			errsWithLocation: []errorWithLocation{createErrorWithLocation(err, skipStackLevels+1, otherInfo...)},
		}
	}
	if err == nil || isTypedNilWrappableError(err) {
		newErrs := make([]errorWithLocation, len(werr.errsWithLocation))
		copy(newErrs, werr.errsWithLocation)
		return &wrappableError{
			errsWithLocation: newErrs,
		}
	}

	if len(werr.errsWithLocation) >= maxWrappedErrors {
		return werr
	}

	inputWrappableError, ok := err.(*wrappableError)
	if !ok {
		werr.errsWithLocation = append(werr.errsWithLocation, createErrorWithLocation(err, skipStackLevels, otherInfo...))
		return werr
	}

	remaining := maxWrappedErrors - len(werr.errsWithLocation)
	toAppend := inputWrappableError.errsWithLocation
	if len(toAppend) > remaining {
		toAppend = toAppend[:remaining]
	}
	werr.errsWithLocation = append(werr.errsWithLocation, toAppend...)
	return werr
}

func createErrorWithLocation(err error, skipStackLevels int, otherInfo ...string) errorWithLocation {
	_, file, line, _ := runtime.Caller(skipStackLevels)

	splitString := strings.Split(file, "/")
	fileName := splitString[len(splitString)-1]
	locationLine := fmt.Sprintf("%s:%d", fileName, line)

	errWithLocation := errorWithLocation{err: err, location: locationLine, otherInfo: otherInfo}
	return errWithLocation
}

// Error - standard error function implementation for wrappable errors
func (werr *wrappableError) Error() string {
	if werr == nil {
		return ""
	}
	var builder strings.Builder
	errs := werr.errsWithLocation
	for idxErr := range errs {
		errWithLocation := errs[len(errs)-1-idxErr]
		var errMsg string
		if errWithLocation.err != nil {
			errMsg = errWithLocation.err.Error()
		}
		builder.WriteString("\n\t")
		builder.WriteString(errWithLocation.location)
		if errMsg != "" {
			builder.WriteString(" [")
			builder.WriteString(errMsg)
			builder.WriteByte(']')
		}
		if errWithLocation.otherInfo != nil {
			builder.WriteString(" [")
			builder.WriteString(strings.Join(errWithLocation.otherInfo, ","))
			builder.WriteByte(']')
		}
	}
	return builder.String()
}

// Unwrap - standard error function implementation for wrappable errors
func (werr *wrappableError) Unwrap() error {
	if werr == nil || len(werr.errsWithLocation) == 0 {
		return nil
	}
	if len(werr.errsWithLocation) == 1 {
		return werr.errsWithLocation[0].err
	}

	wrappingErr := werr.unwrapWrapping()
	if wrappingErr == nil {
		return nil
	}
	if len(wrappingErr.errsWithLocation) == 1 {
		return wrappingErr.errsWithLocation[0].err
	}
	return wrappingErr
}

func (werr *wrappableError) unwrapWrapping() *wrappableError {
	if werr == nil {
		return nil
	}
	n := len(werr.errsWithLocation)
	if n == 0 {
		return nil
	}
	return &wrappableError{
		errsWithLocation: werr.errsWithLocation[: n-1 : n-1],
	}
}

// Is - standard error function implementation for wrappable errors
func (werr *wrappableError) Is(target error) bool {
	if werr == nil {
		return false
	}
	for _, err := range werr.errsWithLocation {
		if errors.Is(err.err, target) {
			return true
		}
	}
	return false
}
