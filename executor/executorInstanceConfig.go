package executor

// InstanceConfig is the executor-wide configuration, applied to every instance the executor
// creates, whether compiled from bytecode or loaded from a compiled-code cache.
//
// It is set on the executor rather than passed per instance, because it is part of what makes
// an instance valid: an instance produced under one config must not be reused under another.
type InstanceConfig struct {
	// OpcodeVersion is the set of opcodes allowed in contracts.
	OpcodeVersion OpcodeVersion

	// OperatorCostTable is the gas cost of each allowed opcode. Required: an absent table would
	// meter every opcode at zero.
	OperatorCostTable *OperatorCostTable

	// MeterLocalsPerFunction makes the executor meter the declared locals of a function as one
	// count: the function is charged (LocalAllocate each) for its locals beyond UnmeteredLocals,
	// however they are grouped. When it is not set, every local declaration group (one per run
	// of the same type) is metered on its own and gets the full UnmeteredLocals allowance.
	MeterLocalsPerFunction bool

	// UnmeteredLocals is the number of local variables per function that are not charged for
	// (gas schedule: WASMOpcodeCost.LocalsUnmetered).
	UnmeteredLocals uint32

	// LocalAllocateCost is the gas cost of each declared local beyond UnmeteredLocals
	// (gas schedule: WASMOpcodeCost.LocalAllocate).
	LocalAllocateCost uint32

	// MaxMemoryGrow is the maximum number of memory.grow instructions an instance may execute
	// (gas schedule: WASMOpcodeCost.MaxMemoryGrow).
	MaxMemoryGrow uint32

	// MaxMemoryGrowDelta is the maximum number of pages a single memory.grow may request
	// (gas schedule: WASMOpcodeCost.MaxMemoryGrowDelta).
	MaxMemoryGrowDelta uint32

	// DisallowStartFunction makes the executor reject contracts that declare a WebAssembly
	// start function, which would otherwise run as part of instantiation.
	DisallowStartFunction bool

	// ValueTypeWhitelist makes the executor accept the value types i32 and i64 only, wherever a value
	// type can be declared (signatures, globals, locals, block results, typed select), and refuse
	// everything else, including types a later parser adds; a block may not have a function type
	// (multi-value). It also turns SIMD off in the engine. The other types have no use in a
	// contract, and the compiler panics on some of them (reference-typed signatures, some v128
	// declarations). Without it (legacy), any type the validator accepts is accepted.
	ValueTypeWhitelist bool

	// DisallowTextFormat makes the executor accept contract code in the binary format only: code
	// that does not start with the wasm magic and version 1 is rejected. Without it (legacy), code
	// that does not start with the wasm magic is assembled as WebAssembly text, then checked and
	// compiled, so text contracts can be deployed.
	DisallowTextFormat bool

	// StackModelVersion selects the stack model. When it is not StackModelUnconstrained, every
	// wasm call is counted, and the instance traps when the estimated stack frames exceed the
	// budget of the model, so that the reachable call depth no longer depends on the platform.
	// The budget also bounds the depth, since every frame weighs at least the base weight.
	StackModelVersion StackModelVersion

	// CentralizedErrors makes the errors of the creation of an instance the executor's own, and
	// deterministic: its own checks on the raw bytes (the prepass) run before anything else reads
	// them, and a module that fails to compile is refused with one fixed error ("contract
	// compilation failed"), whatever the compiler's reason, a compiler panic included (the
	// compiler works on the functions in parallel, and when several fail, which error it reports
	// depends on the threads). Without it (legacy), the errors are those of the released VM: the
	// validator of the compiler runs first ("Validation error: ..."), and the compiler's own error
	// is returned.
	CentralizedErrors bool

	// DisallowNonFunctionImports makes the prepass refuse a module that imports a table, a memory
	// or a global. Without it (legacy), instantiation refuses it, with Wasmer's error ("Error while
	// importing ...: unknown import ..."), as in the released VM.
	DisallowNonFunctionImports bool
}
