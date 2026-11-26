package wasmer2

// #cgo LDFLAGS: -Wl,-rpath,${SRCDIR} -L${SRCDIR}
// #cgo linux,amd64 LDFLAGS:-lvmexeccapi
// #cgo linux,arm64 LDFLAGS:-lvmexeccapi_arm
// #cgo darwin,amd64 LDFLAGS:-lvmexeccapi
// #cgo darwin,arm64 LDFLAGS:-lvmexeccapi_arm
// #include "./libvmexeccapi.h"
//
import "C"
import (
	"unsafe"

	"github.com/multiversx/mx-chain-vm-go/executor"
)

type cBool C.bool
type cChar C.char
type cInt C.int
type cUchar C.uchar
type cUint C.uint
type cUint32T C.uint32_t
type cUint8T C.uint8_t

type cWasmerExecutorT C.vm_exec_executor_t
type cWasmerInstanceT C.vm_exec_instance_t
type cWasmerOpcodeCostT C.vm_exec_opcode_cost_t
type cWasmerResultT C.vm_exec_result_t
type cWasmerCompilationOptions C.vm_exec_compilation_options_t
type cWasmerInstanceConfigT C.vm_exec_instance_config_t
type cWasmerVmHookPointers = C.vm_exec_vm_hook_c_func_pointers

const cWasmerOk = C.VM_EXEC_OK

// toCWasmerCompilationOptions converts field-by-field instead of reinterpreting
// executor.CompilationOptions as cWasmerCompilationOptions via unsafe.Pointer, so a field
// renamed, retyped, or removed on either side is caught by the compiler.
func toCWasmerCompilationOptions(options executor.CompilationOptions) cWasmerCompilationOptions {
	return cWasmerCompilationOptions{
		gas_limit:    C.uint64_t(options.GasLimit),
		opcode_trace: C.bool(options.OpcodeTrace),
	}
}

// toCWasmerInstanceConfig converts the scalar fields one by one, like toCWasmerCompilationOptions.
// The opcode costs are copied as a whole: executor.OpcodeCost is generated with the
// exact layout of vm_exec_opcode_cost_t, which TestOpcodeCost_LayoutMatchesC verifies.
// It is passed separately, since the executor keeps its own copy of it.
func toCWasmerInstanceConfig(
	instanceConfig executor.InstanceConfig,
	opcodeCost *executor.OpcodeCost,
) cWasmerInstanceConfigT {
	return cWasmerInstanceConfigT{
		opcode_version:                C.uint32_t(instanceConfig.OpcodeVersion),
		opcode_cost:                   *(*C.vm_exec_opcode_cost_t)(unsafe.Pointer(opcodeCost)),
		meter_locals_per_function:     C.bool(instanceConfig.MeterLocalsPerFunction),
		unmetered_locals:              C.uint32_t(instanceConfig.UnmeteredLocals),
		local_allocate_cost:           C.uint32_t(instanceConfig.LocalAllocateCost),
		max_memory_grow:               C.uint32_t(instanceConfig.MaxMemoryGrow),
		max_memory_grow_delta:         C.uint32_t(instanceConfig.MaxMemoryGrowDelta),
		disallow_start_function:       C.bool(instanceConfig.DisallowStartFunction),
		disallow_ref_params:           C.bool(instanceConfig.DisallowRefParams),
		disallow_v128_declarations:    C.bool(instanceConfig.DisallowV128Declarations),
		disallow_float_declarations:   C.bool(instanceConfig.DisallowFloatDeclarations),
		disallow_text_format:          C.bool(instanceConfig.DisallowTextFormat),
		stack_model_version:           C.uint32_t(instanceConfig.StackModelVersion),
		centralized_errors:            C.bool(instanceConfig.CentralizedErrors),
		disallow_non_function_imports: C.bool(instanceConfig.DisallowNonFunctionImports),
	}
}

func cWasmerHeaderHash() uint64 {
	return uint64(C.vm_exec_header_hash())
}

func cWasmerSetLogLevel(
	value uint64,
) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_set_log_level(
		(C.uint64_t)(value),
	))
}

func cWasmerForceInstallSighandlers() {
	C.vm_force_sighandler_reinstall()
}

func cWasmerExecutorSetInstanceConfig(
	executor *cWasmerExecutorT,
	instanceConfig *cWasmerInstanceConfigT,
) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_set_instance_config(
		(*C.vm_exec_executor_t)(executor),
		(*C.vm_exec_instance_config_t)(instanceConfig),
	))
}

func cWasmerInstanceSetGasLimit(instance *cWasmerInstanceT, gasLimit uint64) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_set_points_limit(
		(*C.vm_exec_instance_t)(instance),
		(C.uint64_t)(gasLimit),
	))
}

func cWasmerInstanceSetPointsUsed(instance *cWasmerInstanceT, points uint64) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_set_points_used(
		(*C.vm_exec_instance_t)(instance),
		(C.uint64_t)(points),
	))
}

func cWasmerInstanceGetPointsUsed(instance *cWasmerInstanceT) uint64 {
	return uint64(C.vm_exec_instance_get_points_used(
		(*C.vm_exec_instance_t)(instance),
	))
}

func cWasmerInstanceSetBreakpointValue(instance *cWasmerInstanceT, value uint64) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_set_breakpoint_value(
		(*C.vm_exec_instance_t)(instance),
		(C.uint64_t)(value),
	))
}

func cWasmerInstanceGetBreakpointValue(instance *cWasmerInstanceT) uint64 {
	return uint64(C.vm_exec_instance_get_breakpoint_value(
		(*C.vm_exec_instance_t)(instance),
	))
}

func cWasmerInstanceCache(
	instance *cWasmerInstanceT,
	cacheBytes **cUchar,
	cacheLen *cUint32T,
) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_cache(
		(*C.vm_exec_instance_t)(instance),
		(**C.uchar)(unsafe.Pointer(cacheBytes)),
		(*C.uint32_t)(cacheLen),
	))
}

func cWasmerInstanceFromCache(
	executor *cWasmerExecutorT,
	instance **cWasmerInstanceT,
	cacheBytes *cUchar,
	cacheLen cUint32T,
	options *cWasmerCompilationOptions,
) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_from_cache(
		(*C.vm_exec_executor_t)(executor),
		(**C.vm_exec_instance_t)(unsafe.Pointer(instance)),
		(*C.uchar)(cacheBytes),
		(C.uint32_t)(cacheLen),
		(*C.vm_exec_compilation_options_t)(options),
	))
}

func cWasmerNewExecutor(
	executor **cWasmerExecutorT,
	vmHookPointersPtrPtr unsafe.Pointer,
) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_new_executor(
		(**C.vm_exec_executor_t)(unsafe.Pointer(executor)),
		(**C.vm_exec_vm_hook_c_func_pointers)(vmHookPointersPtrPtr),
	))
}

func cWasmerInstantiateWithOptions(
	executor *cWasmerExecutorT,
	instance **cWasmerInstanceT,
	wasmBytes *cUchar,
	wasmBytesLength cUint,
	options *cWasmerCompilationOptions,
) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_new_instance(
		(*C.vm_exec_executor_t)(executor),
		(**C.vm_exec_instance_t)(unsafe.Pointer(instance)),
		(*C.uchar)(wasmBytes),
		(C.uint)(wasmBytesLength),
		(*C.vm_exec_compilation_options_t)(options),
	))
}

func cWasmerInstanceCall(
	instance *cWasmerInstanceT,
	name *cChar,
) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_call(
		(*C.vm_exec_instance_t)(instance),
		(*C.char)(name),
	))
}

func cWasmerInstanceHasFunction(
	instance *cWasmerInstanceT,
	name *cChar,
) cInt {
	return (cInt)(C.vm_exec_instance_has_function(
		(*C.vm_exec_instance_t)(instance),
		(*C.char)(name),
	))
}

func cWasmerInstanceHasImportedFunction(
	instance *cWasmerInstanceT,
	name *cChar,
) cInt {
	return (cInt)(C.vm_exec_instance_has_imported_function(
		(*C.vm_exec_instance_t)(instance),
		(*C.char)(name),
	))
}

func cWasmerInstanceExportedFunctionNamesLength(instance *cWasmerInstanceT) cInt {
	return (cInt)(C.vm_exported_function_names_length(
		(*C.vm_exec_instance_t)(instance),
	))
}

func cWasmerInstanceExportedFunctionNames(instance *cWasmerInstanceT, buffer *cChar, length cInt) cInt {
	return (cInt)(C.vm_exported_function_names(
		(*C.vm_exec_instance_t)(instance),
		(*C.char)(buffer),
		(C.int)(length),
	))
}

func cWasmerCheckSignatures(instance *cWasmerInstanceT) cInt {
	return (cInt)(C.vm_check_signatures(
		(*C.vm_exec_instance_t)(instance),
	))
}

func cWasmerExecutorContextDataSet(executor *cWasmerExecutorT, vmHooksPtr unsafe.Pointer) {
	C.vm_exec_executor_set_vm_hooks_ptr(
		(*C.vm_exec_executor_t)(executor),
		vmHooksPtr,
	)
}

func cWasmerExecutorDestroy(executor *cWasmerExecutorT) {
	C.vm_exec_executor_destroy(
		(*C.vm_exec_executor_t)(executor),
	)
}

func cWasmerInstanceDestroy(instance *cWasmerInstanceT) {
	C.vm_exec_instance_destroy(
		(*C.vm_exec_instance_t)(instance),
	)
}

func cWasmerInstanceReset(instance *cWasmerInstanceT) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_reset(
		(*C.vm_exec_instance_t)(instance),
	))
}

func cWasmerLastErrorLength() cInt {
	return (cInt)(C.vm_exec_last_error_length())
}

// cShortMessageBufferLen is the size of a buffer that holds any short message.
const cShortMessageBufferLen = C.VM_EXEC_SHORT_MESSAGE_BUFFER_LEN

func cWasmerLastErrorShortMessage(buffer *cChar, length cInt) cInt {
	return (cInt)(C.vm_exec_last_error_short_message(
		(*C.char)(buffer),
		(C.int)(length),
	))
}

func cWasmerLastErrorMessage(buffer *cChar, length cInt) cInt {
	return (cInt)(C.vm_exec_last_error_message(
		(*C.char)(buffer),
		(C.int)(length),
	))
}

func cWasmerMemoryDataLength(instance *cWasmerInstanceT) cUint32T {
	return (cUint32T)(C.vm_exec_instance_memory_data_length(
		(*C.vm_exec_instance_t)(instance),
	))
}

func cWasmerMemoryData(instance *cWasmerInstanceT) *cUint8T {
	return (*cUint8T)(C.vm_exec_instance_memory_data(
		(*C.vm_exec_instance_t)(instance),
	))
}

func cWasmerMemoryGrow(instance *cWasmerInstanceT, numberOfPages cUint32T) cWasmerResultT {
	return (cWasmerResultT)(C.vm_exec_instance_memory_grow(
		(*C.vm_exec_instance_t)(instance),
		(C.uint32_t)(numberOfPages),
	))
}

func cCString(string string) *cChar {
	return (*cChar)(C.CString(string))
}

func cFree(pointer unsafe.Pointer) {
	C.free(pointer)
}

func cGoString(string *cChar) string {
	return C.GoString((*C.char)(string))
}

func cGoStringN(string *cChar, length cInt) string {
	return C.GoStringN((*C.char)(string), (C.int)(length))
}

func cWasmerWatToWasm(wat *uint8, watLen cInt, dest *uint8, destLen cInt) cInt {
	return (cInt)(C.vm_wat_to_wasm(
		(*C.uint8_t)(wat),
		(C.int)(watLen),
		(*C.uint8_t)(dest),
		(C.int)(destLen),
	))
}
