package wasmer2

// The codes that the executor's C API returns, instead of a plain failure: one per error, so that
// the host can tell the errors apart without reading their text.
//
// They mirror the error module of the executor (mx-vm-executor-rs, vm-executor/src/error, see
// error_code.rs and README.md there), which pins every one of them: a code is never reused for
// another error. One range of 100 per operation.
const (
	// codeOk is the result of a call that succeeded.
	codeOk uint32 = 1
	// CodeCAPIError is an error of the C API itself: a null pointer, an argument that cannot be
	// converted.
	CodeCAPIError uint32 = 2
	// CodePanic is a panic, contained at the C API boundary.
	CodePanic uint32 = 3

	// ExecutorInitError (1xx)
	CodeVMHooksAlreadySet       uint32 = 101
	CodeInstanceConfigWriteLock uint32 = 102

	// InstanceCreationError (2xx): the checks before compilation, and compilation
	CodeNotBinaryWasm               uint32 = 201
	CodeEmptyCode                   uint32 = 219
	CodeWatConversion               uint32 = 202
	CodeMalformed                   uint32 = 203
	CodeUnknownSection              uint32 = 204
	CodeModuleLinkingSection        uint32 = 205
	CodeStartFunctionNotAllowed     uint32 = 206
	CodeRefTypesNotAllowed          uint32 = 207
	CodeV128NotAllowed              uint32 = 208
	CodeFloatNotAllowed             uint32 = 209
	CodeNonFunctionImportNotAllowed uint32 = 210
	CodeTableElementTypeNotFuncref  uint32 = 211
	CodeTableMaximumMissing         uint32 = 212
	CodeTableMinimumOverMaximum     uint32 = 213
	CodeTableMaximumOverLimit       uint32 = 214
	CodeOperatorNotAllowed          uint32 = 215
	CodeMemoryGrowLimitExceeded     uint32 = 216
	CodeFunctionOverLimit           uint32 = 217
	CodeNoFrameWeights              uint32 = 218
	CodeCompilationFailed           uint32 = 230
	CodeCompilation                 uint32 = 231

	// InstanceSetupError (3xx): instantiation and the checks on the instance, shared by the
	// creation from wasm and from the cache
	CodeSetupInstanceConfigReadLock uint32 = 301
	CodeInstantiation               uint32 = 302
	CodeNoMemory                    uint32 = 303
	CodeMultipleMemories            uint32 = 304
	CodeMemoryTooLarge              uint32 = 305
	CodeInvalidExportName           uint32 = 306
	CodeUnknownImport               uint32 = 307
	CodeIncompatibleImport          uint32 = 308
	CodeSetupGlobalBase             uint32 = 310 // + the GlobalAccessError offset

	// InstanceFromCacheError (4xx)
	CodeCacheHeaderMissing   uint32 = 401
	CodeCacheHeaderTruncated uint32 = 402
	CodeCacheHeaderCorrupted uint32 = 403
	CodeCacheConfigMismatch  uint32 = 404
	CodeCacheDeserialize     uint32 = 405

	// InstanceRuntimeError (5xx)
	CodeFunctionNotFound       uint32 = 501
	CodeCallFailed             uint32 = 502
	CodeUnknownBreakpointValue uint32 = 503
	CodeMemoryGrow             uint32 = 504
	CodeRuntimeGlobalBase      uint32 = 510 // + the GlobalAccessError offset
	CodeStackCounterResetBase  uint32 = 520 // + the GlobalAccessError offset

	// InstanceResetError (6xx)
	CodeResetInstanceConfigReadLock uint32 = 601
	CodeInstanceConfigChanged       uint32 = 602
	CodeResetFailed                 uint32 = 603

	// InstanceCacheError (7xx)
	CodeCacheSerialize uint32 = 701
)

// The offsets of a GlobalAccessError, in the range of 10 of the error that contains it.
const (
	GlobalAccessMissing          uint32 = 1
	GlobalAccessIncompatibleType uint32 = 2
	GlobalAccessNotI64           uint32 = 3
	GlobalAccessSet              uint32 = 4
)

// IsInstanceCreationCode says whether the code is that of an error of the creation of an
// instance, from wasm (2xx), from the cache (4xx), or in the steps they share (3xx).
func IsInstanceCreationCode(code uint32) bool {
	return code >= 200 && code < 500
}
