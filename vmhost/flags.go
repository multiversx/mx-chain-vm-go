package vmhost

import "github.com/multiversx/mx-chain-core-go/core"

const (
	// CryptoOpcodesV2Flag defines the flag that activates the new crypto APIs for RC1.7
	CryptoOpcodesV2Flag core.EnableEpochFlag = "CryptoOpcodesV2Flag"

	// MultiESDTNFTTransferAndExecuteByUserFlag defines the flag that activates the enshrined sovereign functions
	MultiESDTNFTTransferAndExecuteByUserFlag core.EnableEpochFlag = "MultiESDTNFTTransferAndExecuteByUserFlag"

	// UseGasBoundedShouldFailExecutionFlag defines the flag that activates failing of execution if gas bounded check fails
	UseGasBoundedShouldFailExecutionFlag core.EnableEpochFlag = "UseGasBoundedShouldFailExecutionFlag"

	// CheckBuiltInCallOnTransferValueAndFailExecutionFlag defines the flag that activates failing of execution if gas bounded check fails
	CheckBuiltInCallOnTransferValueAndFailExecutionFlag core.EnableEpochFlag = "CheckBuiltInCallOnTransferValueAndFailExecutionFlag"

	// MaskInternalDependenciesErrorsFlag defines the flag that activates masking of internal dependencies errors
	MaskInternalDependenciesErrorsFlag core.EnableEpochFlag = "MaskInternalDependenciesErrorsFlag"

	// FixBackTransferOPCODE defines the flag that activates the fix for get back transfer opcode
	FixBackTransferOPCODE core.EnableEpochFlag = "FixBackTransferOPCODEFlag"

	// ValidationOnGobDecodeFlag defines the flag that allows the GobDecode validation added on go1.21
	ValidationOnGobDecodeFlag core.EnableEpochFlag = "ValidationOnGobDecodeFlag"

	// BarnardOpcodesFlag defines the flag that activates the new opcodes from the Barnard release
	BarnardOpcodesFlag core.EnableEpochFlag = "BarnardOpcodesFlag"

	// FixGetBalanceFlag defines the flag that activates the fix for get balance from the Barnard release
	FixGetBalanceFlag core.EnableEpochFlag = "FixGetBalanceFlag"

	// AttributeExtraGasUsageFlag defines the flag that activates the extra gas usage for extra attributes
	AttributeExtraGasUsageFlag core.EnableEpochFlag = "AttributeExtraGasUsageFlag"

	// FixCorrectSmallIntAndGasLimitsFlag defines the flag that activates the fix for signed small int encoding and gas loopholes
	FixCorrectSmallIntAndGasLimitsFlag core.EnableEpochFlag = "FixCorrectSmallIntAndGasLimitsFlag"

	// OutputRollbackOnDestContextFlag defines the flag that activates output state rollback on failed destination context calls
	OutputRollbackOnDestContextFlag core.EnableEpochFlag = "OutputRollbackOnDestContextFlag"

	// OpcodeV1_1Flag defines the flag that switches the executor to opcode version V1_1, which
	// drops the legacy exception handling, reference type and tail call opcodes from the whitelist
	OpcodeV1_1Flag core.EnableEpochFlag = "OpcodeV1_1Flag"

	// DisallowStartFunctionFlag defines the flag that makes the executor reject contracts that
	// declare a WebAssembly start function, which would otherwise run during instantiation
	DisallowStartFunctionFlag core.EnableEpochFlag = "DisallowStartFunctionFlag"

	// DisallowRefParamsFlag defines the flag that makes the executor reject contracts with
	// reference-typed (funcref, externref) parameters or results in function or import
	// signatures, which the compiler cannot handle
	DisallowRefParamsFlag core.EnableEpochFlag = "DisallowRefParamsFlag"

	// DisallowV128Flag defines the flag that makes the executor reject contracts that declare
	// the v128 (SIMD) type anywhere, and turns SIMD off in the engine. The compiler panics on
	// some such declarations, and compiles others on x86_64 only
	DisallowV128Flag core.EnableEpochFlag = "DisallowV128Flag"

	// MeterLocalsPerFunctionFlag defines the flag that makes the executor meter the declared
	// locals of a function as one count. Before it, every local declaration group (one per run
	// of the same type) got the full LocalsUnmetered allowance, so splitting the locals into
	// groups lowered the gas charged
	MeterLocalsPerFunctionFlag core.EnableEpochFlag = "MeterLocalsPerFunctionFlag"

	// StackModelV1Flag defines the flag that turns on stack tracking with the first stack model:
	// every wasm call is counted, and the instance traps when the nested calls or the estimated
	// stack frames exceed their limits, so that the reachable call depth no longer depends on
	// the platform
	StackModelV1Flag core.EnableEpochFlag = "StackModelV1Flag"

	// all new flags must be added to allFlags slice from hostCore/host
)
