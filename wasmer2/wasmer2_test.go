package wasmer2

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
)

// TestCompilationOptions_FFILayout pins the layout of vm_exec_compilation_options_t as cgo sees
// it, from the header. The Rust side checks the same numbers on its #[repr(C)] struct
// (capi_compilation_options.rs, test `layout`), so a library built from another layout fails one
// of the two. executor.CompilationOptions itself is converted field by field
// (toCWasmerCompilationOptions), so its own layout does not matter.
func TestCompilationOptions_FFILayout(t *testing.T) {
	t.Parallel()

	var opts cWasmerCompilationOptions
	assert.Equal(t, uintptr(0), unsafe.Offsetof(opts.gas_limit))
	assert.Equal(t, uintptr(8), unsafe.Offsetof(opts.opcode_trace))
	assert.Equal(t, uintptr(9), unsafe.Offsetof(opts.metering))
	assert.Equal(t, uintptr(10), unsafe.Offsetof(opts.runtime_breakpoints))
	assert.Equal(t, uintptr(16), unsafe.Sizeof(opts))
}
