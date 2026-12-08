package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/testcommon"
)

// f32 and f64 declared without any float opcode, one declaration per case and per type. All of them
// are refused, with or without VMHardeningV1Flag.
var floatDeclarations = []struct {
	name        string
	declaration string
}{
	{name: "type param", declaration: `(type (func (param %[1]s)))`},
	{name: "type result", declaration: `(type (func (result %[1]s)))`},
	{name: "import param", declaration: `(import "env" "bigIntNew" (func (param %[1]s)))`},
	{name: "import result", declaration: `(import "env" "bigIntNew" (func (result %[1]s)))`},
	{name: "function param", declaration: `(func (param %[1]s) unreachable)`},
	{name: "function result", declaration: `(func (result %[1]s) unreachable)`},
	{name: "global", declaration: `(global %[1]s (%[1]s.const 0))`},
	{name: "mutable global", declaration: `(global (mut %[1]s) (%[1]s.const 0))`},
	{name: "local", declaration: `(func (local %[1]s))`},
	{name: "local among plain locals", declaration: `(func (local i32 i64) (local %[1]s) (local i32))`},
	{name: "block result", declaration: `(func (block (result %[1]s) unreachable) unreachable)`},
	{name: "loop result", declaration: `(func (loop (result %[1]s) unreachable) unreachable)`},
	{name: "if result", declaration: `(func (i32.const 0) (if (result %[1]s) (then unreachable) (else unreachable)) unreachable)`},
	{name: "typed select", declaration: `(func (select (result %[1]s) (unreachable) (unreachable) (unreachable)) unreachable)`},
}

func TestDisallowFloatTypes(t *testing.T) {
	for _, floatType := range []string{"f32", "f64"} {
		for _, tc := range floatDeclarations {
			code := testcommon.WatToWasm(fmt.Sprintf(refSignatureWatTemplate, fmt.Sprintf(tc.declaration, floatType)))
			deployRefusedWithAndWithoutFlag(t, floatType+", "+tc.name, code)
		}
	}
}
