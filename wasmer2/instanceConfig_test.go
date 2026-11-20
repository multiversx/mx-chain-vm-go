package wasmer2

import (
	"testing"

	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/stretchr/testify/require"
)

var allOpcodeVersions = []executor.OpcodeVersion{executor.OpcodeVersionV1_0, executor.OpcodeVersionV1_1}

func testGasSchedule(t *testing.T) *executor.ExecutorGasSchedule {
	gasCostConfig, err := config.CreateGasConfig(config.MakeGasMapForTests())
	require.Nil(t, err)
	return executor.NewExecutorGasSchedule(gasCostConfig.WASMOpcodeCost)
}

func testInstanceConfig(t *testing.T, opcodeVersion executor.OpcodeVersion, disallowStartFunction bool) executor.InstanceConfig {
	return executor.InstanceConfig{
		OpcodeVersion:         opcodeVersion,
		GasSchedule:           testGasSchedule(t),
		DisallowStartFunction: disallowStartFunction,
	}
}

func testInstanceConfigRefParams(t *testing.T, disallowRefParams bool) executor.InstanceConfig {
	config := testInstanceConfig(t, executor.OpcodeVersionV1_0, false)
	config.DisallowRefParams = disallowRefParams
	return config
}

func TestWasmer2Executor_SetInstanceConfig(t *testing.T) {
	wasmerExecutor, err := CreateExecutor()
	require.Nil(t, err)
	defer wasmerExecutor.destroy()

	for _, version := range allOpcodeVersions {
		for _, disallowStartFunction := range []bool{false, true} {
			require.Nil(t, wasmerExecutor.SetInstanceConfig(testInstanceConfig(t, version, disallowStartFunction)))
			require.NotNil(t, wasmerExecutor.gasSchedule)
		}
	}
}

// The opcode version crosses the C API as a number; one the executor does not know must be
// refused there rather than silently mapped to some version.
func TestWasmer2Executor_SetInstanceConfig_UnknownOpcodeVersion(t *testing.T) {
	wasmerExecutor, err := CreateExecutor()
	require.Nil(t, err)
	defer wasmerExecutor.destroy()

	err = wasmerExecutor.SetInstanceConfig(testInstanceConfig(t, executor.OpcodeVersionV1_1+1, false))
	require.NotNil(t, err)
}

func TestWasmer2ExecutorFactory_CreateExecutor_WithInstanceConfig(t *testing.T) {
	factory := ExecutorFactory()

	for _, version := range allOpcodeVersions {
		exec, err := factory.CreateExecutor(executor.ExecutorFactoryArgs{
			InstanceConfig: testInstanceConfig(t, version, true),
		})
		require.Nil(t, err)
		require.NotNil(t, exec)
	}
}

// An executor with no cost table does not fail loudly - it meters every opcode at zero and
// runs contracts for free. Both ways of configuring one must refuse it.
func TestWasmer2Executor_NilGasScheduleRejected(t *testing.T) {
	t.Run("SetInstanceConfig", func(t *testing.T) {
		wasmerExecutor, err := CreateExecutor()
		require.Nil(t, err)
		defer wasmerExecutor.destroy()

		err = wasmerExecutor.SetInstanceConfig(executor.InstanceConfig{OpcodeVersion: executor.OpcodeVersionV1_1})
		require.ErrorIs(t, err, executor.ErrNilGasSchedule)
	})

	t.Run("CreateExecutor", func(t *testing.T) {
		exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{})
		require.ErrorIs(t, err, executor.ErrNilGasSchedule)
		require.Nil(t, exec)
	})
}

// startFunctionWritesMemory declares a start function that writes the marker 42 at address 0.
// If the start function runs, the marker is in memory before the instance is returned.
var startFunctionWritesMemory = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00, // magic and version
	0x01, 0x04, 0x01, 0x60, 0x00, 0x00, // type 0: () -> ()
	0x03, 0x02, 0x01, 0x00, // function 0 has type 0
	0x05, 0x03, 0x01, 0x00, 0x01, // one memory with a one-page minimum
	0x07, 0x0a, 0x01, 0x06, 'm', 'e', 'm', 'o', 'r', 'y', 0x02, 0x00, // export memory 0
	0x08, 0x01, 0x00, // start function index 0
	0x0a, 0x0b, 0x01, 0x09, 0x00, // code section and zero local declarations
	0x41, 0x00, // i32.const 0 (destination)
	0x41, 0x2a, // i32.const 42 (marker)
	0x3a, 0x00, 0x00, // i32.store8 align=0 offset=0
	0x0b, // end
}

var startFunctionCompilationOptions = executor.CompilationOptions{
	GasLimit:           1_000_000,
	Metering:           true,
	RuntimeBreakpoints: true,
}

func newStartFunctionTestExecutor(t *testing.T, disallowStartFunction bool) executor.Executor {
	exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
		InstanceConfig: testInstanceConfig(t, executor.OpcodeVersionV1_0, disallowStartFunction),
	})
	require.Nil(t, err)
	return exec
}

func TestWasmer2Executor_StartFunction(t *testing.T) {
	t.Run("allowed: runs during instantiation", func(t *testing.T) {
		exec := newStartFunctionTestExecutor(t, false)

		instance, err := exec.NewInstanceWithOptions(startFunctionWritesMemory, startFunctionCompilationOptions)
		require.Nil(t, err)
		defer instance.Clean()

		marker, err := instance.MemLoad(0, 1)
		require.Nil(t, err)
		require.Equal(t, []byte{42}, marker)
	})

	t.Run("disallowed: rejected before instantiation", func(t *testing.T) {
		exec := newStartFunctionTestExecutor(t, true)

		instance, err := exec.NewInstanceWithOptions(startFunctionWritesMemory, startFunctionCompilationOptions)
		require.NotNil(t, err)
		require.Nil(t, instance)
	})

	t.Run("disallowed: compiled code from before the change is refused", func(t *testing.T) {
		// compiled while the start function was still allowed, as before activation
		allowingExec := newStartFunctionTestExecutor(t, false)
		instance, err := allowingExec.NewInstanceWithOptions(startFunctionWritesMemory, startFunctionCompilationOptions)
		require.Nil(t, err)
		compiledCode, err := instance.Cache()
		require.Nil(t, err)
		instance.Clean()

		// the module is not checked again, but the compiled code records the instance config it
		// was compiled under, and the executor refuses it under another one; the host then
		// compiles the contract again
		disallowingExec := newStartFunctionTestExecutor(t, true)
		instance, err = disallowingExec.NewInstanceFromCompiledCodeWithOptions(compiledCode, startFunctionCompilationOptions)
		require.NotNil(t, err)
		require.Nil(t, instance)

		// under the config it was compiled with, it still loads
		instance, err = allowingExec.NewInstanceFromCompiledCodeWithOptions(compiledCode, startFunctionCompilationOptions)
		require.Nil(t, err)
		defer instance.Clean()
	})
}

// importWithExternrefParam imports env.bigIntNew declared with an externref parameter. The
// compiler panics on a reference-typed import signature.
var importWithExternrefParam = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00, // magic and version
	0x01, 0x08, 0x02, 0x60, 0x00, 0x00, 0x60, 0x01, 0x6f, 0x00, // types: () -> (), (externref) -> ()
	0x02, 0x11, 0x01, 0x03, 'e', 'n', 'v', 0x09, 'b', 'i', 'g', 'I', 'n', 't', 'N', 'e', 'w', 0x00, 0x01, // import
	0x03, 0x02, 0x01, 0x00, // function 1 has type 0
	0x05, 0x03, 0x01, 0x00, 0x02, // one memory
	0x07, 0x11, 0x02, 0x06, 'm', 'e', 'm', 'o', 'r', 'y', 0x02, 0x00, 0x04, 'i', 'n', 'i', 't', 0x00, 0x01, // exports
	0x0a, 0x04, 0x01, 0x02, 0x00, 0x0b, // code
}

func TestWasmer2Executor_RefParams(t *testing.T) {
	t.Run("disallowed: rejected before compilation", func(t *testing.T) {
		exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
			InstanceConfig: testInstanceConfigRefParams(t, true),
		})
		require.Nil(t, err)

		instance, err := exec.NewInstanceWithOptions(importWithExternrefParam, startFunctionCompilationOptions)
		require.NotNil(t, err)
		require.Contains(t, err.Error(), "reference types in function signatures are not allowed")
		require.Nil(t, instance)
	})

	t.Run("allowed: the compiler failure is contained and reported as an error", func(t *testing.T) {
		exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
			InstanceConfig: testInstanceConfigRefParams(t, false),
		})
		require.Nil(t, err)

		instance, err := exec.NewInstanceWithOptions(importWithExternrefParam, startFunctionCompilationOptions)
		require.NotNil(t, err)
		require.Nil(t, instance)
		require.NotContains(t, err.Error(), "reference types in function signatures are not allowed")
	})

	t.Run("disallowed: contracts without reference types are unaffected", func(t *testing.T) {
		exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
			InstanceConfig: testInstanceConfigRefParams(t, true),
		})
		require.Nil(t, err)

		instance, err := exec.NewInstanceWithOptions(startFunctionWritesMemory, startFunctionCompilationOptions)
		require.Nil(t, err)
		instance.Clean()
	})
}
