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

	operatorCostTable *executor.OperatorCostTable

	// centralizedErrors is executor.InstanceConfig.CentralizedErrors, as last set: the executor
	// then refuses empty code itself.
	centralizedErrors bool
}

// CreateExecutor creates a new wasmer executor.
func CreateExecutor() (*Wasmer2Executor, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	err := checkHeaderHash()
	if err != nil {
		return nil, err
	}

	vmHookPointers := populateCgoFunctionPointers()
	localPtr := uintptr(unsafe.Pointer(vmHookPointers))
	localPtrPtr := unsafe.Pointer(&localPtr)

	var cExecutor *cWasmerExecutorT

	var cError cWasmerErrorT
	var result = cWasmerNewExecutor(
		&cExecutor,
		localPtrPtr,
		&cError,
	)

	if result != cWasmerOk {
		return nil, newInstantiationError(result, &cError, false)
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

// SetInstanceConfig sets the opcode version, the opcode costs, the start function policy and
// the stack model,
// for all instances created from now on.
func (wasmerExecutor *Wasmer2Executor) SetInstanceConfig(instanceConfig executor.InstanceConfig) error {
	if instanceConfig.OperatorCostTable == nil {
		// Checked here rather than left to the copy below, which would panic inside
		// cgo-locked code.
		return executor.ErrNilOperatorCostTable
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// keep a copy, so that later changes by the caller do not reach the executor
	operatorCostTable := *instanceConfig.OperatorCostTable
	wasmerExecutor.operatorCostTable = &operatorCostTable
	cInstanceConfig := toCWasmerInstanceConfig(instanceConfig, wasmerExecutor.operatorCostTable)
	var cError cWasmerErrorT
	result := cWasmerExecutorSetInstanceConfig(wasmerExecutor.cgoExecutor, &cInstanceConfig, &cError)
	if result != cWasmerOk {
		return newInstantiationError(result, &cError, instanceConfig.CentralizedErrors)
	}
	wasmerExecutor.centralizedErrors = instanceConfig.CentralizedErrors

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

	// with CentralizedErrors, the executor refuses empty code itself (passed as a null pointer)
	var codePointer *cUchar
	if len(contractCode) > 0 {
		codePointer = (*cUchar)(unsafe.Pointer(&contractCode[0]))
	} else if !wasmerExecutor.centralizedErrors {
		// found before any call to the executor: there is no error of the executor to add (the
		// released VM added the last one, left by an earlier call, possibly on another contract)
		return nil, ErrInvalidBytecode
	}

	cOptions := toCWasmerCompilationOptions(options)
	var cError cWasmerErrorT
	var compileResult = cWasmerInstantiateWithOptions(
		wasmerExecutor.cgoExecutor,
		&cInstance,
		codePointer,
		cUint(len(contractCode)),
		&cOptions,
		&cError,
	)

	if compileResult != cWasmerOk {
		return nil, newInstantiationError(compileResult, &cError, wasmerExecutor.centralizedErrors)
	}

	return newInstance(cInstance, wasmerExecutor.centralizedErrors)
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
		// found before any call to the executor: there is no error of the executor to add (the
		// released VM added the last one, left by an earlier call, possibly on another contract)
		return nil, ErrInvalidBytecode
	}

	cOptions := toCWasmerCompilationOptions(options)
	var cError cWasmerErrorT
	var compileResult = cWasmerInstanceFromCache(
		wasmerExecutor.cgoExecutor,
		&cInstance,
		(*cUchar)(unsafe.Pointer(&compiledCode[0])),
		cUint32T(len(compiledCode)),
		&cOptions,
		&cError,
	)

	if compileResult != cWasmerOk {
		return nil, newInstantiationError(compileResult, &cError, wasmerExecutor.centralizedErrors)
	}

	return newInstance(cInstance, wasmerExecutor.centralizedErrors)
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
	cWasmerExecutorContextDataSet(wasmerExecutor.cgoExecutor, wasmerExecutor.vmHooksPtrPtr, nil)
}
