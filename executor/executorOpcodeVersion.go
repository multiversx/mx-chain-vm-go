package executor

// OpcodeVersion specifies which set of opcodes is allowed by the VM.
//
// Opcodes outside the selected set are rejected when a contract is compiled.
// The numeric values are part of the C API, see vm_exec_instance_config_t.
type OpcodeVersion uint32

const (
	// OpcodeVersionV1_0 is the original opcode set, without the opcodes that it once allowed but
	// that never occurred on chain: legacy exception handling (Catch, CatchAll, Delegate, Rethrow,
	// Throw, Try, Unwind), reference types other than RefFunc (RefIsNull, RefNull, TypedSelect)
	// and tail calls (ReturnCall, ReturnCallIndirect).
	OpcodeVersionV1_0 OpcodeVersion = iota

	// OpcodeVersionV1_1 is OpcodeVersionV1_0 without RefFunc, which no contract built with the
	// current SDK toolchain can emit.
	//
	// It adds no new opcodes.
	OpcodeVersionV1_1
)
