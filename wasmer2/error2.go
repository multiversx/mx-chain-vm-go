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

// GetLastShortError returns the short message of the last error: `<prefix>: <reason>`, at most
// 127 bytes (see the error module of the executor). Empty when the last error has none: an error
// of the C API itself, or a panic.
func GetLastShortError() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var buffer = make([]cChar, cShortMessageBufferLen)
	var bufferPointer = (*cChar)(unsafe.Pointer(&buffer[0]))
	if cWasmerLastErrorShortMessage(bufferPointer, cInt(len(buffer))) <= 0 {
		return ""
	}
	return cGoString(bufferPointer)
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

// newExecutorError reads the message of the last error of the executor, for the given result:
// the short one with centralizedErrors, when there is one.
func newExecutorError(result cWasmerResultT, centralizedErrors bool) *ExecutorError {
	if centralizedErrors {
		shortMessage := GetLastShortError()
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
func newWrappedError(target error, result cWasmerResultT, centralizedErrors bool) error {
	executorError := newExecutorError(result, centralizedErrors)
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
func newInstantiationError(result cWasmerResultT, centralizedErrors bool) error {
	if centralizedErrors {
		return newWrappedError(ErrFailedInstantiation, result, true)
	}
	executorError := newExecutorError(result, false)
	if executorError.Code == CodeInvalidExportName {
		return executorError
	}
	return fmt.Errorf("%w: %w", ErrFailedInstantiation, executorError)
}
