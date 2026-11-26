package wasmer2

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"
)

var ErrFailedInstantiation = errors.New("could not create wasmer instance")

var ErrFailedCacheImports = errors.New("could not cache imports")

var ErrInvalidBytecode = errors.New("invalid bytecode")

var ErrCachingFailed = errors.New("instance caching failed")

// ErrHeaderMismatch signals that the executor library was not built with the C header that this
// package was compiled with.
var ErrHeaderMismatch = errors.New("the executor library does not match its C header (libvmexeccapi.h): rebuild the library or update the header")

// GetLastError returns the last error message if any, otherwise returns an error.
func GetLastError() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var errorLength = cWasmerLastErrorLength()

	if errorLength == 0 {
		return "", nil
	}

	var errorMessage = make([]cChar, errorLength)
	var errorMessagePointer = (*cChar)(unsafe.Pointer(&errorMessage[0]))

	var errorResult = cWasmerLastErrorMessage(errorMessagePointer, errorLength)

	if errorResult == -1 {
		return "", errors.New("cannot read last error")
	}

	return cGoString(errorMessagePointer), nil
}

// ExecutorError is an error reported by the executor: its code (see errorCodes.go) and its
// message. Errors returned by this package wrap it, so that the host can read the code with
// errors.As.
type ExecutorError struct {
	Code    uint32
	Message string
}

// Error returns the message of the executor.
func (executorError *ExecutorError) Error() string {
	return executorError.Message
}

// newExecutorError reads the message of the last error of the executor, for the given result.
func newExecutorError(result cWasmerResultT) *ExecutorError {
	lastError, err := GetLastError()
	if err != nil {
		lastError = "unknown details"
	}
	return &ExecutorError{
		Code:    uint32(result),
		Message: lastError,
	}
}

// newWrappedError returns target, followed by the error of the executor for the given result
// (`target: message`), wrapping both.
func newWrappedError(target error, result cWasmerResultT) error {
	return fmt.Errorf("%w: %w", target, newExecutorError(result))
}

// newInstantiationError is the error of a failed creation of an instance, or of a failed
// configuration of the executor. It is the one place that decides, from the code of the error,
// whether the message gets the ErrFailedInstantiation prefix: the messages are visible to
// contracts, and must stay those of the released VM.
//
// Every error gets the prefix, except CodeInvalidExportName: the released VM checked the export
// names itself, after the instance was created, and its error had no prefix
// ("invalid function (invalid name): <name>"). The executor checks them now, with the same message.
func newInstantiationError(result cWasmerResultT) error {
	executorError := newExecutorError(result)
	if executorError.Code == CodeInvalidExportName {
		return executorError
	}
	return fmt.Errorf("%w: %w", ErrFailedInstantiation, executorError)
}
