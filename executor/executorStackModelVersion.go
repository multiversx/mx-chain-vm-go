package executor

// StackModelVersion selects the stack model: the rule that estimates how much native stack each
// wasm function uses, and the budget that a contract may spend.
//
// The model itself is generated code in the executor, one set per version, so that every node
// uses the same one: only the version is configured. The numeric values are part of the C API,
// see vm_exec_instance_config_t.
type StackModelVersion uint32

const (
	// StackModelUnconstrained turns stack tracking off: wasm calls are limited only by the native
	// thread stack, which differs between platforms.
	StackModelUnconstrained StackModelVersion = iota

	// StackModelV1_0 is the first model, measured on Singlepass (arm64 and x86_64).
	StackModelV1_0
)
