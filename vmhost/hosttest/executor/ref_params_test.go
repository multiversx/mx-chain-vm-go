package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// refSignatureWatTemplate is a minimal contract with one extra declaration,
// which has a reference type (funcref or externref) in its signature.
const refSignatureWatTemplate = `(module
  %s
  (type $void (func))
  (memory $mem 2)
  (func $init (type $void))
  (export "memory" (memory $mem))
  (export "init" (func $init))
)`

// Reference types in signatures, as parameter or result, in an import or in a function of the contract,
// and as locals of a function (declared in its body, not in its signature).
// All of them are refused, with or without VMHardeningV1Flag.
var refSignatureCases = []struct {
	name        string
	declaration string
}{
	{name: "import, externref param", declaration: `(import "env" "bigIntNew" (func (param externref)))`},
	{name: "import, funcref param", declaration: `(import "env" "bigIntNew" (func (param funcref)))`},
	{name: "import, externref result", declaration: `(import "env" "bigIntNew" (func (result externref)))`},
	{name: "import, funcref result", declaration: `(import "env" "bigIntNew" (func (result funcref)))`},
	{name: "function, externref param", declaration: `(func (param externref) unreachable)`},
	{name: "function, funcref param", declaration: `(func (param funcref) unreachable)`},
	{name: "function, externref result", declaration: `(func (result externref) unreachable)`},
	{name: "function, funcref result", declaration: `(func (result funcref) unreachable)`},
	{name: "local, externref", declaration: `(func (local externref))`},
	{name: "local, funcref", declaration: `(func (local funcref))`},
	{name: "local, externref among plain locals", declaration: `(func (local i32 i64) (local externref) (local f32))`},
}

func TestDisallowRefParams(t *testing.T) {
	for _, tc := range refSignatureCases {
		code := testcommon.WatToWasm(fmt.Sprintf(refSignatureWatTemplate, tc.declaration))
		deployRefusedWithAndWithoutFlag(t, tc.name, code)
	}
}

// deployRefusedWithAndWithoutFlag checks that the code is refused, with VMHardeningV1Flag off and on.
func deployRefusedWithAndWithoutFlag(t *testing.T, name string, code []byte) {
	for _, flag := range []bool{false, true} {
		t.Run(fmt.Sprintf("%s, flag %v", name, flag), func(t *testing.T) {
			deployWithFlag(t, code, vmhost.VMHardeningV1Flag, flag, func(verify *testcommon.VMOutputVerifier) {
				verify.ContractInvalid()
			})
		})
	}
}
