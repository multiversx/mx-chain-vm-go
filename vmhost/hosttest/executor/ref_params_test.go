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
// With DisallowRefParamsFlag on, all of them must be refused. With it off, the outcome is
// whatever the executor did before the flag existed: imports fail, own functions deploy.
var refSignatureCases = []struct {
	name               string
	declaration        string
	deploysWithoutFlag bool
}{
	{name: "import, externref param", declaration: `(import "env" "bigIntNew" (func (param externref)))`},
	{name: "import, funcref param", declaration: `(import "env" "bigIntNew" (func (param funcref)))`},
	{name: "import, externref result", declaration: `(import "env" "bigIntNew" (func (result externref)))`},
	{name: "import, funcref result", declaration: `(import "env" "bigIntNew" (func (result funcref)))`},
	{name: "function, externref param", declaration: `(func (param externref) unreachable)`, deploysWithoutFlag: true},
	{name: "function, funcref param", declaration: `(func (param funcref) unreachable)`, deploysWithoutFlag: true},
	{name: "function, externref result", declaration: `(func (result externref) unreachable)`, deploysWithoutFlag: true},
	{name: "function, funcref result", declaration: `(func (result funcref) unreachable)`, deploysWithoutFlag: true},
	{name: "local, externref", declaration: `(func (local externref))`, deploysWithoutFlag: true},
	{name: "local, funcref", declaration: `(func (local funcref))`, deploysWithoutFlag: true},
	{name: "local, externref among plain locals", declaration: `(func (local i32 i64) (local externref) (local f32))`, deploysWithoutFlag: true},
}

func TestDisallowRefParamsActivation(t *testing.T) {
	for _, tc := range refSignatureCases {
		t.Run(tc.name, func(t *testing.T) {
			code := testcommon.WatToWasm(fmt.Sprintf(refSignatureWatTemplate, tc.declaration))

			t.Run("flag off", func(t *testing.T) {
				deployWithFlag(t, code, vmhost.DisallowRefParamsFlag, false, func(verify *testcommon.VMOutputVerifier) {
					if tc.deploysWithoutFlag {
						verify.Ok()
					} else {
						verify.ContractInvalid()
					}
				})
			})

			t.Run("flag on", func(t *testing.T) {
				deployWithFlag(t, code, vmhost.DisallowRefParamsFlag, true, func(verify *testcommon.VMOutputVerifier) {
					verify.ContractInvalid()
				})
			})
		})
	}
}
