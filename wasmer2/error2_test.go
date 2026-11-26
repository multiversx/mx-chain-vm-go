package wasmer2

import (
	"errors"
	"fmt"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetLastError_ThreadPinning(t *testing.T) {
	// Calling GetLastError returns nil Go error
	_, err := GetLastError()
	assert.NoError(t, err)

	// Ensure concurrent calls from multiple goroutines don't panic or corrupt thread affinity
	done := make(chan struct{})
	for i := 0; i < 10; i++ {
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			for j := 0; j < 50; j++ {
				_, _ = GetLastError()
			}
			done <- struct{}{}
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}
}

func TestExecutorError_WrappedShape(t *testing.T) {
	executorError := &ExecutorError{Code: CodeNoMemory, Message: "no memory declared in smart contract"}
	err := fmt.Errorf("%w: %w", ErrFailedInstantiation, executorError)

	assert.Equal(t, "could not create wasmer instance: no memory declared in smart contract", err.Error())
	assert.True(t, errors.Is(err, ErrFailedInstantiation))

	var found *ExecutorError
	assert.True(t, errors.As(err, &found))
	assert.Equal(t, CodeNoMemory, found.Code)
}

func TestIsInstanceCreationCode(t *testing.T) {
	for _, code := range []uint32{CodeNotBinaryWasm, CodeCompilation, CodeNoMemory, CodeSetupGlobalBase + GlobalAccessMissing, CodeCacheDeserialize} {
		assert.True(t, IsInstanceCreationCode(code), code)
	}
	for _, code := range []uint32{codeOk, CodeCAPIError, CodePanic, CodeVMHooksAlreadySet, CodeFunctionNotFound, CodeResetFailed, CodeCacheSerialize} {
		assert.False(t, IsInstanceCreationCode(code), code)
	}
}
