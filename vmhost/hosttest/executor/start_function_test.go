package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// startFunctionWatTemplate is a minimal contract; the declarations take the start function
// (and whatever it needs), and the start directive selects it.
const startFunctionWatTemplate = `(module
  (type $void (func))
  (import "env" "checkNoPayment" (func $checkNoPayment))
  (global $marker (mut i64) (i64.const 0))
  (memory $mem 2)
  %s
  (func $init (type $void))
  (export "memory" (memory $mem))
  (export "init" (func $init))
)`

// Every contract that has a start function is refused, with or without VMHardeningV1Flag, whatever
// the start function does, including one that traps or that is an imported function. The engine
// would run it during instantiation, where it is not metered, and a reused (warm) instance would not
// run it again. No contract with a start function was ever deployed on chain.
var startFunctionCases = []struct {
	name         string
	declarations string
	// deploys is true if the contract has no start function
	deploys bool
}{
	{name: "no start function", declarations: ``, deploys: true},
	{name: "empty start function", declarations: `(func $start (type $void)) (start $start)`},
	{name: "start function sets a global", declarations: `(func $start (type $void) (global.set $marker (i64.const 42))) (start $start)`},
	{name: "start function is an imported function", declarations: `(start $checkNoPayment)`},
	{name: "start function traps", declarations: `(func $start (type $void) unreachable) (start $start)`},
}

func TestDisallowStartFunction(t *testing.T) {
	for _, tc := range startFunctionCases {
		code := testcommon.WatToWasm(fmt.Sprintf(startFunctionWatTemplate, tc.declarations))
		for _, flag := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, flag %v", tc.name, flag), func(t *testing.T) {
				deployWithFlag(t, code, vmhost.VMHardeningV1Flag, flag, func(verify *testcommon.VMOutputVerifier) {
					if tc.deploys {
						verify.Ok()
					} else {
						verify.ContractInvalid()
					}
				})
			})
		}
	}
}
