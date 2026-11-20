package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// startFunctionWat declares a WebAssembly start function, which the engine runs as part of instantiation,
// before any exported function can be called. The start function sets a global that the
// "get" endpoint returns: a cold instance runs the start function, a reused (warm) one does
// not, so with the start function allowed the same call can return different results.
// Used to check that DisallowStartFunctionFlag rejects such contracts, also from caches.
const startFunctionWat = `(module
  (type $void (func))
  (import "env" "bigIntNew" (func $bigIntNew (param i64) (result i32)))
  (import "env" "bigIntFinishUnsigned" (func $bigIntFinishUnsigned (param i32)))
  (global $marker (mut i64) (i64.const 0))
  (memory $mem 2)
  (func $start (type $void)
    (global.set $marker (i64.const 42))
  )
  (start $start)
  (func $init (type $void))
  (func $get (type $void)
    (call $bigIntFinishUnsigned (call $bigIntNew (global.get $marker)))
  )
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "get" (func $get))
)
`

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

// With DisallowStartFunctionFlag on, every contract that has a start function must be refused,
// whatever the start function does, including one that traps or that is an imported function.
// With the flag off nothing changes: the start function runs during instantiation.
var startFunctionCases = []struct {
	name         string
	declarations string
	// deploysWithoutFlag is false when instantiation itself fails
	deploysWithoutFlag bool
	// refusedWithFlag is true if the contract has a start function
	refusedWithFlag bool
}{
	{
		name:               "no start function",
		declarations:       ``,
		deploysWithoutFlag: true,
	},
	{
		name:               "empty start function",
		declarations:       `(func $start (type $void)) (start $start)`,
		deploysWithoutFlag: true,
		refusedWithFlag:    true,
	},
	{
		name:               "start function sets a global",
		declarations:       `(func $start (type $void) (global.set $marker (i64.const 42))) (start $start)`,
		deploysWithoutFlag: true,
		refusedWithFlag:    true,
	},
	{
		name:               "start function is an imported function",
		declarations:       `(start $checkNoPayment)`,
		deploysWithoutFlag: true,
		refusedWithFlag:    true,
	},
	{
		name:            "start function traps",
		declarations:    `(func $start (type $void) unreachable) (start $start)`,
		refusedWithFlag: true,
	},
}

func TestDisallowStartFunctionActivation(t *testing.T) {
	for _, tc := range startFunctionCases {
		t.Run(tc.name, func(t *testing.T) {
			code := testcommon.WatToWasm(fmt.Sprintf(startFunctionWatTemplate, tc.declarations))

			t.Run("flag off", func(t *testing.T) {
				deployWithFlag(t, code, vmhost.DisallowStartFunctionFlag, false, func(verify *testcommon.VMOutputVerifier) {
					if tc.deploysWithoutFlag {
						verify.Ok()
					} else {
						verify.ContractInvalid()
					}
				})
			})

			t.Run("flag on", func(t *testing.T) {
				deployWithFlag(t, code, vmhost.DisallowStartFunctionFlag, true, func(verify *testcommon.VMOutputVerifier) {
					if tc.refusedWithFlag {
						verify.ContractInvalid()
					} else {
						verify.Ok()
					}
				})
			})
		})
	}
}
