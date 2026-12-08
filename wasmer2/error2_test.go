package wasmer2

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	for _, code := range []uint32{CodeNotBinaryWasm, CodeCompilation, CodeNoMemory, CodeSetupGlobalMissing, CodeCacheDeserialize} {
		assert.True(t, IsInstanceCreationCode(code), code)
	}
	for _, code := range []uint32{codeOk, CodeCAPIError, CodePanic, CodeVMHooksAlreadySet, CodeFunctionNotFound, CodeResetFailed, CodeCacheSerialize} {
		assert.False(t, IsInstanceCreationCode(code), code)
	}
}

// newInstanceError creates an instance of the module, which must fail, and returns the error.
func newInstanceError(t *testing.T, wat string) error {
	code, err := WatToWasm([]byte(wat))
	require.Nil(t, err)

	gasCostConfig, err := config.CreateGasConfig(config.MakeGasMapForTests())
	require.Nil(t, err)

	exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
		InstanceConfig: executor.InstanceConfig{
			OpcodeVersion:     executor.OpcodeVersionV1_1,
			OperatorCostTable: executor.NewOperatorCostTable(gasCostConfig.WASMOpcodeCost),
		},
	})
	require.Nil(t, err)

	instance, err := exec.NewInstanceWithOptions(code, executor.CompilationOptions{GasLimit: 1_000_000})
	require.Nil(t, instance)
	require.NotNil(t, err)
	return err
}

// The code of the error crosses the C API, and decides the prefix of the message.
func TestNewInstance_ErrorCodeAndPrefix(t *testing.T) {
	t.Run("no memory: prefixed", func(t *testing.T) {
		err := newInstanceError(t, `(module (func $f) (export "init" (func $f)))`)
		assert.Equal(t, "could not create wasmer instance: no memory declared in smart contract", err.Error())
		assert.True(t, errors.Is(err, ErrFailedInstantiation))

		var executorError *ExecutorError
		require.True(t, errors.As(err, &executorError))
		assert.Equal(t, CodeNoMemory, executorError.Code)
	})

	t.Run("invalid export name: not prefixed, as in the released VM", func(t *testing.T) {
		err := newInstanceError(t, `(module (memory $m 1) (func $f) (export "memory" (memory $m)) (export "bad-name" (func $f)))`)
		assert.Equal(t, "invalid function (invalid name): bad-name", err.Error())
		assert.False(t, errors.Is(err, ErrFailedInstantiation))

		var executorError *ExecutorError
		require.True(t, errors.As(err, &executorError))
		assert.Equal(t, CodeInvalidExportName, executorError.Code)
	})
}

// Empty code is refused before the executor is called: the error does not depend on what an
// earlier call left as the last error of the executor.
func TestNewInstance_EmptyBytecode(t *testing.T) {
	gasCostConfig, err := config.CreateGasConfig(config.MakeGasMapForTests())
	require.Nil(t, err)
	exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
		InstanceConfig: executor.InstanceConfig{
			OpcodeVersion:     executor.OpcodeVersionV1_1,
			OperatorCostTable: executor.NewOperatorCostTable(gasCostConfig.WASMOpcodeCost),
		},
	})
	require.Nil(t, err)

	// leaves a last error
	_ = newInstanceError(t, `(module (func $f) (export "init" (func $f)))`)

	options := executor.CompilationOptions{GasLimit: 1_000_000}
	_, err = exec.NewInstanceWithOptions(nil, options)
	assert.Equal(t, ErrInvalidBytecode, err)
	_, err = exec.NewInstanceFromCompiledCodeWithOptions(nil, options)
	assert.Equal(t, ErrInvalidBytecode, err)
}

// With CentralizedErrors, empty code goes to the executor, which refuses it with its own error.
func TestNewInstance_EmptyBytecode_CentralizedErrors(t *testing.T) {
	gasCostConfig, err := config.CreateGasConfig(config.MakeGasMapForTests())
	require.Nil(t, err)
	exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
		InstanceConfig: executor.InstanceConfig{
			OpcodeVersion:     executor.OpcodeVersionV1_1,
			OperatorCostTable: executor.NewOperatorCostTable(gasCostConfig.WASMOpcodeCost),
			CentralizedErrors: true,
		},
	})
	require.Nil(t, err)

	for _, code := range [][]byte{nil, {}} {
		instance, err := exec.NewInstanceWithOptions(code, executor.CompilationOptions{GasLimit: 1_000_000})
		require.Nil(t, instance)
		assert.Equal(t, "could not create wasmer instance: empty code", err.Error())

		var executorError *ExecutorError
		require.True(t, errors.As(err, &executorError))
		assert.Equal(t, CodeEmptyCode, executorError.Code)
	}
}

// With CentralizedErrors, the message is the short one of the executor, with its own prefix.
func TestNewInstance_ShortMessages_CentralizedErrors(t *testing.T) {
	gasCostConfig, err := config.CreateGasConfig(config.MakeGasMapForTests())
	require.Nil(t, err)
	exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
		InstanceConfig: executor.InstanceConfig{
			OpcodeVersion:     executor.OpcodeVersionV1_1,
			OperatorCostTable: executor.NewOperatorCostTable(gasCostConfig.WASMOpcodeCost),
			CentralizedErrors: true,
		},
	})
	require.Nil(t, err)

	for _, test := range []struct {
		wat     string
		code    uint32
		message string
	}{
		{`(module (func $f) (export "init" (func $f)))`, CodeNoMemory, "could not create wasmer instance: no memory"},
		{`(module (memory $m 1) (func $f) (export "memory" (memory $m)) (export "bad-name" (func $f)))`, CodeInvalidExportName, "could not create wasmer instance: invalid export name"},
		{`(module (import "env" "noSuchHook" (func)) (memory $m 1) (export "memory" (memory $m)))`, CodeUnknownImport, "could not create wasmer instance: unknown import"},
	} {
		code, err := WatToWasm([]byte(test.wat))
		require.Nil(t, err)
		instance, err := exec.NewInstanceWithOptions(code, executor.CompilationOptions{GasLimit: 1_000_000})
		require.Nil(t, instance)
		assert.Equal(t, test.message, err.Error())

		var executorError *ExecutorError
		require.True(t, errors.As(err, &executorError))
		assert.Equal(t, test.code, executorError.Code)
	}
}

// A legacy message longer than the short message buffer comes whole, from the last error.
func TestNewInstance_LongLegacyMessage(t *testing.T) {
	name := strings.Repeat("x", 300)
	err := newInstanceError(t, `(module (import "env" "`+name+`" (func)) (memory $m 1) (export "memory" (memory $m)))`)
	expected := `could not create wasmer instance: Error while importing "env"."` + name + `": unknown import. Expected Function(FunctionType { params: [], results: [] })`
	assert.Equal(t, expected, err.Error())

	var executorError *ExecutorError
	require.True(t, errors.As(err, &executorError))
	assert.Equal(t, CodeUnknownImport, executorError.Code)
}
