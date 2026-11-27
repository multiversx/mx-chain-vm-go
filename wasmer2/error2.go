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

// GetLastError returns the last error message if any, otherwise returns an error: the legacy
// message of the last error of the executor on this thread.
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
//
// The message is the short one with executor.InstanceConfig.CentralizedErrors, when the error has
// one, and the legacy one (that of the released VM) otherwise.
type ExecutorError struct {
	Code    uint32
	Message string
}

// Error returns the message of the executor.
func (executorError *ExecutorError) Error() string {
	return executorError.Message
}

// newExecutorError is the error of a failed call of the executor. The executor writes it in two
// places: with centralizedErrors, its short message is read from the error struct of the call;
// otherwise, its legacy message is the last error of the thread (the caller locks the thread
// around the call). The last error is meant to go away with the flag.
func newExecutorError(result cWasmerResultT, cError *cWasmerErrorT, centralizedErrors bool) *ExecutorError {
	if centralizedErrors {
		shortMessage := cWasmerShortMessage(cError)
		if shortMessage != "" {
			return &ExecutorError{
				Code:    uint32(result),
				Message: shortMessage,
			}
		}
	}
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
// (`target: message`), wrapping both. With centralizedErrors, the short message of the executor
// already names the operation, and is returned alone.
func newWrappedError(target error, result cWasmerResultT, cError *cWasmerErrorT, centralizedErrors bool) error {
	executorError := newExecutorError(result, cError, centralizedErrors)
	if centralizedErrors && executorError.Code > CodePanic {
		return executorError
	}
	return fmt.Errorf("%w: %w", target, executorError)
}

// newInstantiationError is the error of a failed creation of an instance, or of a failed
// configuration of the executor. It is the one place that decides, from the code of the error,
// whether the message gets the ErrFailedInstantiation prefix: the messages are visible to
// contracts.
//
// With centralizedErrors, the short message of the executor has its own prefix, and gets none.
//
// Without it, the messages must stay those of the released VM: every error gets the prefix,
// except CodeInvalidExportName, since the released VM checked the export names itself, after the
// instance was created, and its error had no prefix ("invalid function (invalid name): <name>").
func newInstantiationError(result cWasmerResultT, cError *cWasmerErrorT, centralizedErrors bool) error {
	if centralizedErrors {
		return newWrappedError(ErrFailedInstantiation, result, cError, true)
	}
	executorError := newExecutorError(result, cError, false)
	if executorError.Code == CodeInvalidExportName {
		return executorError
	}
	return fmt.Errorf("%w: %w", ErrFailedInstantiation, executorError)
}
