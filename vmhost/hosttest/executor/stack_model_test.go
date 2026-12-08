package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// recursiveInitWatTemplate is a contract whose init recurses until a counter reaches the given
// number of levels, so the recursion ends by itself.
const recursiveInitWatTemplate = `(module
  (type $void (func))
  (memory $mem 2)
  (global $depth (mut i32) (i32.const 0))
  (func $rec (type $void)
    (global.set $depth (i32.add (global.get $depth) (i32.const 1)))
    (if (i32.lt_u (global.get $depth) (i32.const %d))
      (then (call $rec))))
  (func $init (type $void) (call $rec))
  (export "memory" (memory $mem))
  (export "init" (func $init))
)`

// The estimated stack frames of the nested wasm calls of an instance are limited, with or without
// VMHardeningV1Flag (the executor traps before the native stack is in danger, the same on every
// platform). The lightest frames a function can have allow about 2300 nested calls, so 1000 levels
// fit and 5000 do not.
func TestStackModelV1(t *testing.T) {
	const levelsUnderTheLimit = 1000
	const levelsOverTheLimit = 5000

	for _, flag := range []bool{false, true} {
		t.Run(fmt.Sprintf("flag %v: under the limit", flag), func(t *testing.T) {
			code := testcommon.WatToWasm(fmt.Sprintf(recursiveInitWatTemplate, levelsUnderTheLimit))
			deployWithFlag(t, code, vmhost.VMHardeningV1Flag, flag, func(verify *testcommon.VMOutputVerifier) {
				verify.Ok()
			})
		})

		t.Run(fmt.Sprintf("flag %v: over the limit", flag), func(t *testing.T) {
			code := testcommon.WatToWasm(fmt.Sprintf(recursiveInitWatTemplate, levelsOverTheLimit))
			deployWithFlag(t, code, vmhost.VMHardeningV1Flag, flag, func(verify *testcommon.VMOutputVerifier) {
				verify.ExecutionFailed().ReturnMessage(vmhost.ErrStackLimit.Error())
			})
		})
	}
}
