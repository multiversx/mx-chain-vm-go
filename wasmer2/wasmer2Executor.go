package wasmer2

import (
	"runtime"
	"unsafe"

	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/executor"
)

var _ executor.Executor = (*Wasmer2Executor)(nil)

// Wasmer2Executor oversees the creation of Wasmer instances and execution.
type Wasmer2Executor struct {
	cgoExecutor *cWasmerExecutorT

	vmHookPointers *cWasmerVmHookPointers
	vmHooks        executor.VMHooks
	vmHooksPtr     uintptr
	vmHooksPtrPtr  unsafe.Pointer

	gasSchedule *executor.ExecutorGasSchedule
}

// CreateExecutor creates a new wasmer executor.
func CreateExecutor() (*Wasmer2Executor, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	vmHookPointers := populateCgoFunctionPointers()
	localPtr := uintptr(unsafe.Pointer(vmHookPointers))
	localPtrPtr := unsafe.Pointer(&localPtr)

	var cExecutor *cWasmerExecutorT

	var result = cWasmerNewExecutor(
		&cExecutor,
		localPtrPtr,
	)

	if result != cWasmerOk {
		return nil, newWrappedError(ErrFailedInstantiation)
	}

	cWasmerForceInstallSighandlers()

	wasmerExecutor := &Wasmer2Executor{
		cgoExecutor:    cExecutor,
		vmHookPointers: vmHookPointers,
	}

	return wasmerExecutor, nil
}

// destroy releases the native executor. It must not be used afterwards.
func (wasmerExecutor *Wasmer2Executor) destroy() {
	if wasmerExecutor.cgoExecutor == nil {
		return
	}
	cWasmerExecutorDestroy(wasmerExecutor.cgoExecutor)
	wasmerExecutor.cgoExecutor = nil
}

// SetInstanceConfig sets the opcode version, the gas schedule, the start function policy and
// the stack model,
// for all instances created from now on.
func (wasmerExecutor *Wasmer2Executor) SetInstanceConfig(instanceConfig executor.InstanceConfig) error {
	if instanceConfig.GasSchedule == nil {
		// Checked here rather than left to the copy below, which would panic inside
		// cgo-locked code.
		return executor.ErrNilGasSchedule
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// keep a copy, so that later changes by the caller do not reach the executor
	gasSchedule := *instanceConfig.GasSchedule
	wasmerExecutor.gasSchedule = &gasSchedule
	cInstanceConfig := toCWasmerInstanceConfig(
		instanceConfig.OpcodeVersion,
		wasmerExecutor.gasSchedule,
		instanceConfig.DisallowStartFunction,
		instanceConfig.DisallowRefParams,
		instanceConfig.StackModelVersion,
	)
	result := cWasmerExecutorSetInstanceConfig(wasmerExecutor.cgoExecutor, &cInstanceConfig)
	if result != cWasmerOk {
		return newWrappedError(ErrFailedInstantiation)
	}

	return nil
}

// SetRkyvSerializationEnabled controls a Wasmer flag.
func (wasmerExecutor *Wasmer2Executor) SetRkyvSerializationEnabled(_ bool) {
}

// SetSIGSEGVPassthrough controls a Wasmer flag.
func (wasmerExecutor *Wasmer2Executor) SetSIGSEGVPassthrough() {
}

func (wasmerExecutor *Wasmer2Executor) FunctionNames() vmcommon.FunctionNames {
	return functionNames
}

// NewInstanceWithOptions creates a new Wasmer instance from WASM bytecode,
// respecting the provided options
func (wasmerExecutor *Wasmer2Executor) NewInstanceWithOptions(
	contractCode []byte,
	options executor.CompilationOptions,
) (executor.Instance, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var cInstance *cWasmerInstanceT

	if len(contractCode) == 0 {
		return nil, newWrappedError(ErrInvalidBytecode)
	}

	cOptions := toCWasmerCompilationOptions(options)
	var compileResult = cWasmerInstantiateWithOptions(
		wasmerExecutor.cgoExecutor,
		&cInstance,
		(*cUchar)(unsafe.Pointer(&contractCode[0])),
		cUint(len(contractCode)),
		&cOptions,
	)

	if compileResult != cWasmerOk {
		return nil, newWrappedError(ErrFailedInstantiation)
	}

	return newInstance(cInstance)
}

// NewInstanceFromCompiledCodeWithOptions creates a new Wasmer instance from
// precompiled machine code, respecting the provided options
func (wasmerExecutor *Wasmer2Executor) NewInstanceFromCompiledCodeWithOptions(
	compiledCode []byte,
	options executor.CompilationOptions,
) (executor.Instance, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var cInstance *cWasmerInstanceT

	if len(compiledCode) == 0 {
		return nil, newWrappedError(ErrInvalidBytecode)
	}

	cOptions := toCWasmerCompilationOptions(options)
	var compileResult = cWasmerInstanceFromCache(
		wasmerExecutor.cgoExecutor,
		&cInstance,
		(*cUchar)(unsafe.Pointer(&compiledCode[0])),
		cUint32T(len(compiledCode)),
		&cOptions,
	)

	if compileResult != cWasmerOk {
		return nil, newWrappedError(ErrFailedInstantiation)
	}

	return newInstance(cInstance)
}

// IsInterfaceNil returns true if underlying object is nil
func (wasmerExecutor *Wasmer2Executor) IsInterfaceNil() bool {
	return wasmerExecutor == nil
}

// InitVMHooks inits the VM hooks
func (wasmerExecutor *Wasmer2Executor) initVMHooks(vmHooks executor.VMHooks) {
	wasmerExecutor.vmHooks = vmHooks
	localPtr := uintptr(unsafe.Pointer(&wasmerExecutor.vmHooks))
	wasmerExecutor.vmHooksPtr = localPtr
	wasmerExecutor.vmHooksPtrPtr = unsafe.Pointer(&localPtr)
	cWasmerExecutorContextDataSet(wasmerExecutor.cgoExecutor, wasmerExecutor.vmHooksPtrPtr)
}
