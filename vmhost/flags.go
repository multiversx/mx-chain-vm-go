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

	// VMHardeningV1Flag defines the flag that hardens the VM and the executor, all at once.
	//
	// In the VM hooks:
	//  - the raw hooks meter per-byte copy gas and enforce their copy limits, and fixed-size
	//    reads (e.g. addresses) from linear memory are rejected when truncated;
	//  - all container built-in functions are reserved, also those not yet active.
	//
	// In the executor:
	//  - opcode version V1_1, which drops the legacy exception handling, reference type and tail
	//    call opcodes from the whitelist;
	//  - contracts with a WebAssembly start function are rejected, since it would run during
	//    instantiation;
	//  - contracts with reference-typed (funcref, externref) parameters, results, globals or
	//    locals are rejected, which the compiler cannot handle;
	//  - contracts that declare the v128 (SIMD) type anywhere are rejected, and SIMD is turned off
	//    in the engine, since the compiler panics on some such declarations and compiles others
	//    on x86_64 only;
	//  - contracts that declare the f32 or f64 type anywhere are rejected: the float opcodes are
	//    not allowed, so a declared float is never computed with;
	//  - contract code must be a binary wasm module: WebAssembly text, which the executor used to
	//    assemble and compile (skipping the checks of the Go validator, which only looked at code
	//    starting with the wasm magic), is rejected;
	//  - the declared locals of a function are metered as one count. Before, every local
	//    declaration group (one per run of the same type) got the full LocalsUnmetered allowance,
	//    so splitting the locals into groups lowered the gas charged;
	//  - stack tracking with the first stack model: every wasm call is counted, and the instance
	//    traps when the nested calls or the estimated stack frames exceed their limits, so that
	//    the reachable call depth no longer depends on the platform.
	VMHardeningV1Flag core.EnableEpochFlag = "VMHardeningV1Flag"

	// all new flags must be added to allFlags slice from hostCore/host
)
