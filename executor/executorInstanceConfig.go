package executor

// InstanceConfig is the executor-wide configuration, applied to every instance the executor
// creates, whether compiled from bytecode or loaded from a compiled-code cache.
//
// It is set on the executor rather than passed per instance, because it is part of what makes
// an instance valid: an instance produced under one config must not be reused under another.
type InstanceConfig struct {
	// OpcodeVersion is the set of opcodes allowed in contracts.
	OpcodeVersion OpcodeVersion

	// OpcodeCosts is the gas cost of each opcode. Required: an absent table would meter
	// every opcode at zero.
	OpcodeCosts *WASMOpcodeCost

	// DisallowStartFunction makes the executor reject contracts that declare a WebAssembly
	// start function, which would otherwise run as part of instantiation.
	DisallowStartFunction bool

	// DisallowRefParams makes the executor reject contracts where a function or import
	// signature has a reference-typed (funcref, externref) parameter or result. The compiler
	// cannot handle those and panics, so the check runs before compilation.
	DisallowRefParams bool

	// StackModelVersion selects the stack model. When it is not StackModelDisabled, every
	// wasm call is counted, and the instance traps when the estimated stack frames exceed the
	// budget of the model, so that the reachable call depth no longer depends on the platform.
	StackModelVersion StackModelVersion

	// MaxStackDepth is the maximum number of nested wasm calls of an instance. Zero means no
	// depth limit (the budget of the stack model still applies). Used only when
	// StackModelVersion is not StackModelDisabled.
	MaxStackDepth uint32
}
