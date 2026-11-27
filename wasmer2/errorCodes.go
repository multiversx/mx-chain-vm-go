package wasmer2

// #include "./libvmexeccapi.h"
import "C"

// The codes that the executor's C API returns, instead of a plain failure: one per error, so that
// the host can tell the errors apart without reading their text.
//
// They come from the C header, which the executor generates from its ErrorCode enum
// (mx-vm-executor-rs, vm-executor/src/error/error_code.rs): a code that is renamed or removed
// there no longer compiles here, and one that is renumbered changes with it. The header hash
// (headerHash.go) makes sure that the library was built with the same header. A code is never
// reused for another error. One range of 100 per operation.
const (
	// codeOk is the result of a call that succeeded.
	codeOk = uint32(C.VM_EXEC_OK)
	// CodeCAPIError is an error of the C API itself: a null pointer, an argument that cannot be
	// converted.
	CodeCAPIError = uint32(C.VM_EXEC_ERROR)
	// CodePanic is a panic, contained at the C API boundary.
	CodePanic = uint32(C.VM_EXEC_PANIC)

	// ExecutorInitError
	CodeVMHooksAlreadySet       = uint32(C.VM_EXEC_ERROR_CODE_VM_HOOKS_ALREADY_SET)
	CodeInstanceConfigWriteLock = uint32(C.VM_EXEC_ERROR_CODE_INSTANCE_CONFIG_WRITE_LOCK)

	// InstanceCreationError: the checks before compilation, and compilation
	CodeEmptyCode                   = uint32(C.VM_EXEC_ERROR_CODE_EMPTY_CODE)
	CodeNotBinaryWasm               = uint32(C.VM_EXEC_ERROR_CODE_NOT_BINARY_WASM)
	CodeWatConversion               = uint32(C.VM_EXEC_ERROR_CODE_WAT_CONVERSION)
	CodeMalformed                   = uint32(C.VM_EXEC_ERROR_CODE_MALFORMED)
	CodeUnknownSection              = uint32(C.VM_EXEC_ERROR_CODE_UNKNOWN_SECTION)
	CodeModuleLinkingSection        = uint32(C.VM_EXEC_ERROR_CODE_MODULE_LINKING_SECTION)
	CodeStartFunctionNotAllowed     = uint32(C.VM_EXEC_ERROR_CODE_START_FUNCTION_NOT_ALLOWED)
	CodeValueTypeNotAllowed         = uint32(C.VM_EXEC_ERROR_CODE_VALUE_TYPE_NOT_ALLOWED)
	CodeNonFunctionImportNotAllowed = uint32(C.VM_EXEC_ERROR_CODE_NON_FUNCTION_IMPORT_NOT_ALLOWED)
	CodeTableElementTypeNotFuncref  = uint32(C.VM_EXEC_ERROR_CODE_TABLE_ELEMENT_TYPE_NOT_FUNCREF)
	CodeTableMaximumMissing         = uint32(C.VM_EXEC_ERROR_CODE_TABLE_MAXIMUM_MISSING)
	CodeTableMinimumOverMaximum     = uint32(C.VM_EXEC_ERROR_CODE_TABLE_MINIMUM_OVER_MAXIMUM)
	CodeTableMaximumOverLimit       = uint32(C.VM_EXEC_ERROR_CODE_TABLE_MAXIMUM_OVER_LIMIT)
	CodeOperatorNotAllowed          = uint32(C.VM_EXEC_ERROR_CODE_OPERATOR_NOT_ALLOWED)
	CodeMemoryGrowLimitExceeded     = uint32(C.VM_EXEC_ERROR_CODE_MEMORY_GROW_LIMIT_EXCEEDED)
	CodeFunctionOverLimit           = uint32(C.VM_EXEC_ERROR_CODE_FUNCTION_OVER_LIMIT)
	CodeNoFrameWeights              = uint32(C.VM_EXEC_ERROR_CODE_NO_FRAME_WEIGHTS)
	CodeMemoryMinimumOverMaximum    = uint32(C.VM_EXEC_ERROR_CODE_MEMORY_MINIMUM_OVER_MAXIMUM)
	CodeCompilationFailed           = uint32(C.VM_EXEC_ERROR_CODE_COMPILATION_FAILED)
	CodeCompilation                 = uint32(C.VM_EXEC_ERROR_CODE_COMPILATION)

	// InstanceSetupError: shared by the creation from wasm and from the cache
	CodeSetupInstanceConfigReadLock = uint32(C.VM_EXEC_ERROR_CODE_SETUP_INSTANCE_CONFIG_READ_LOCK)
	CodeInstantiation               = uint32(C.VM_EXEC_ERROR_CODE_INSTANTIATION)
	CodeNoMemory                    = uint32(C.VM_EXEC_ERROR_CODE_NO_MEMORY)
	CodeMultipleMemories            = uint32(C.VM_EXEC_ERROR_CODE_MULTIPLE_MEMORIES)
	CodeMemoryTooLarge              = uint32(C.VM_EXEC_ERROR_CODE_MEMORY_TOO_LARGE)
	CodeInvalidExportName           = uint32(C.VM_EXEC_ERROR_CODE_INVALID_EXPORT_NAME)
	CodeUnknownImport               = uint32(C.VM_EXEC_ERROR_CODE_UNKNOWN_IMPORT)
	CodeIncompatibleImport          = uint32(C.VM_EXEC_ERROR_CODE_INCOMPATIBLE_IMPORT)
	CodeSetupGlobalMissing          = uint32(C.VM_EXEC_ERROR_CODE_SETUP_GLOBAL_MISSING)
	CodeSetupGlobalIncompatibleType = uint32(C.VM_EXEC_ERROR_CODE_SETUP_GLOBAL_INCOMPATIBLE_TYPE)
	CodeSetupGlobalNotI64           = uint32(C.VM_EXEC_ERROR_CODE_SETUP_GLOBAL_NOT_I64)
	CodeSetupGlobalSet              = uint32(C.VM_EXEC_ERROR_CODE_SETUP_GLOBAL_SET)

	// InstanceFromCacheError
	CodeCacheHeaderMissing   = uint32(C.VM_EXEC_ERROR_CODE_CACHE_HEADER_MISSING)
	CodeCacheHeaderTruncated = uint32(C.VM_EXEC_ERROR_CODE_CACHE_HEADER_TRUNCATED)
	CodeCacheHeaderCorrupted = uint32(C.VM_EXEC_ERROR_CODE_CACHE_HEADER_CORRUPTED)
	CodeCacheConfigMismatch  = uint32(C.VM_EXEC_ERROR_CODE_CACHE_CONFIG_MISMATCH)
	CodeCacheDeserialize     = uint32(C.VM_EXEC_ERROR_CODE_CACHE_DESERIALIZE)

	// InstanceRuntimeError
	CodeFunctionNotFound              = uint32(C.VM_EXEC_ERROR_CODE_FUNCTION_NOT_FOUND)
	CodeCallFailed                    = uint32(C.VM_EXEC_ERROR_CODE_CALL_FAILED)
	CodeUnknownBreakpointValue        = uint32(C.VM_EXEC_ERROR_CODE_UNKNOWN_BREAKPOINT_VALUE)
	CodeMemoryGrow                    = uint32(C.VM_EXEC_ERROR_CODE_MEMORY_GROW)
	CodeRuntimeGlobalMissing          = uint32(C.VM_EXEC_ERROR_CODE_RUNTIME_GLOBAL_MISSING)
	CodeRuntimeGlobalIncompatibleType = uint32(C.VM_EXEC_ERROR_CODE_RUNTIME_GLOBAL_INCOMPATIBLE_TYPE)
	CodeRuntimeGlobalNotI64           = uint32(C.VM_EXEC_ERROR_CODE_RUNTIME_GLOBAL_NOT_I64)
	CodeRuntimeGlobalSet              = uint32(C.VM_EXEC_ERROR_CODE_RUNTIME_GLOBAL_SET)
	CodeStackCounterMissing           = uint32(C.VM_EXEC_ERROR_CODE_STACK_COUNTER_MISSING)
	CodeStackCounterIncompatibleType  = uint32(C.VM_EXEC_ERROR_CODE_STACK_COUNTER_INCOMPATIBLE_TYPE)
	CodeStackCounterNotI64            = uint32(C.VM_EXEC_ERROR_CODE_STACK_COUNTER_NOT_I64)
	CodeStackCounterSet               = uint32(C.VM_EXEC_ERROR_CODE_STACK_COUNTER_SET)

	// InstanceResetError
	CodeResetInstanceConfigReadLock = uint32(C.VM_EXEC_ERROR_CODE_RESET_INSTANCE_CONFIG_READ_LOCK)
	CodeInstanceConfigChanged       = uint32(C.VM_EXEC_ERROR_CODE_INSTANCE_CONFIG_CHANGED)
	CodeResetFailed                 = uint32(C.VM_EXEC_ERROR_CODE_RESET_FAILED)

	// InstanceCacheError
	CodeCacheSerialize = uint32(C.VM_EXEC_ERROR_CODE_CACHE_SERIALIZE)
)

// IsInstanceCreationCode says whether the code is that of an error of the creation of an
// instance, from wasm (2xx), from the cache (4xx), or in the steps they share (3xx).
func IsInstanceCreationCode(code uint32) bool {
	return code >= 200 && code < 500
}
