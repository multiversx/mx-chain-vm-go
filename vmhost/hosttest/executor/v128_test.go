package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// v128 (SIMD) declared without any SIMD opcode: in a type, an import, a function, a global, a
// local, or a block result. With WasmerHardeningFlag on, all of them must be refused. With it off, the
// outcome depends on the compiler and the architecture (some panic on every architecture, an unused
// type compiles on x86_64 only), so it is not asserted.
var v128Cases = []struct {
	name        string
	declaration string
}{
	{name: "type", declaration: `(type (func (param v128)))`},
	{name: "import", declaration: `(import "env" "bigIntNew" (func (param v128)))`},
	{name: "function param", declaration: `(func (param v128) unreachable)`},
	{name: "function result", declaration: `(func (result v128) unreachable)`},
	{name: "global", declaration: `(global v128 (v128.const i32x4 0 0 0 0))`},
	{name: "local", declaration: `(func (local v128))`},
	{name: "import result", declaration: `(import "env" "bigIntNew" (func (result v128)))`},
	{name: "mutable global", declaration: `(global (mut v128) (v128.const i32x4 0 0 0 0))`},
	{name: "local among plain locals", declaration: `(func (local i32 i64) (local v128) (local f32))`},
	{name: "loop result", declaration: `(func (loop (result v128) unreachable) unreachable)`},
	{name: "if result", declaration: `(func (i32.const 0) (if (result v128) (then unreachable) (else unreachable)) unreachable)`},
	{name: "typed select", declaration: `(func (select (result v128) (unreachable) (unreachable) (unreachable)) unreachable)`},
	{name: "block result", declaration: `(func (block (result v128) unreachable) unreachable)`},
}

func TestDisallowV128Activation(t *testing.T) {
	for _, tc := range v128Cases {
		t.Run(tc.name, func(t *testing.T) {
			code := testcommon.WatToWasm(fmt.Sprintf(refSignatureWatTemplate, tc.declaration))

			deployWithFlag(t, code, vmhost.WasmerHardeningFlag, true, func(verify *testcommon.VMOutputVerifier) {
				verify.ContractInvalid()
			})
		})
	}
}
