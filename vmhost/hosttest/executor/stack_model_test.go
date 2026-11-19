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

// With StackModelV1Flag on, the estimated stack frames of the nested wasm calls of an instance are
// limited (the executor traps before the native stack is in danger, the same on every platform).
// With the flag off nothing is counted. The lightest frames a function can have allow about 2300
// nested calls, so 1000 levels fit and 5000 do not.
func TestStackModelV1Activation(t *testing.T) {
	const levelsUnderTheLimit = 1000
	const levelsOverTheLimit = 5000

	t.Run("flag off: no limit", func(t *testing.T) {
		code := testcommon.WatToWasm(fmt.Sprintf(recursiveInitWatTemplate, levelsOverTheLimit))
		deployWithFlag(t, code, vmhost.StackModelV1Flag, false, func(verify *testcommon.VMOutputVerifier) {
			verify.Ok()
		})
	})

	t.Run("flag on: under the limit", func(t *testing.T) {
		code := testcommon.WatToWasm(fmt.Sprintf(recursiveInitWatTemplate, levelsUnderTheLimit))
		deployWithFlag(t, code, vmhost.StackModelV1Flag, true, func(verify *testcommon.VMOutputVerifier) {
			verify.Ok()
		})
	})

	t.Run("flag on: over the limit", func(t *testing.T) {
		code := testcommon.WatToWasm(fmt.Sprintf(recursiveInitWatTemplate, levelsOverTheLimit))
		deployWithFlag(t, code, vmhost.StackModelV1Flag, true, func(verify *testcommon.VMOutputVerifier) {
			// like the memory limit, the stack limit keeps the generic return message
			verify.ExecutionFailed().ReturnMessage(vmhost.ErrExecutionFailed.Error())
		})
	})
}
