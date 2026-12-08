package executortest

import (
	"fmt"
	"testing"

	mock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// nestedStackWatTemplate is a contract whose `nest` function recurses a number of frames that grows
// with the nesting level, and calls itself (a synchronous call, so the nested instance runs on the
// same native thread stack) from the bottom of the recursion, with the level decremented.
//
//	level d runs base + (top-d+1)*step frames, then calls level d-1 and finishes d when it returns.
//
// The argument of `nest` is the level, one byte; level 0 only returns.
const nestedStackWatTemplate = `(module
  (type $void (func))
  (import "env" "executeOnDestContext" (func $exec (param i64 i32 i32 i32 i32 i32 i32 i32) (result i32)))
  (import "env" "getSCAddress" (func $address (param i32)))
  (import "env" "getGasLeft" (func $gas (result i64)))
  (import "env" "int64getArgument" (func $argument (param i32) (result i64)))
  (import "env" "int64finish" (func $finish (param i64)))
  (memory $mem 2)
  (data (i32.const 64) "nest")
  (func $init (type $void))
  (func $callNext (param $level i64)
    (if (i64.eqz (local.get $level)) (then (return)))
    (call $address (i32.const 0))
    (i32.store (i32.const 100) (i32.const 1))
    (i32.store8 (i32.const 128) (i32.wrap_i64 (i64.sub (local.get $level) (i64.const 1))))
    (drop (call $exec
      (i64.div_u (call $gas) (i64.const 2))
      (i32.const 0) (i32.const 32) (i32.const 64) (i32.const 4)
      (i32.const 1) (i32.const 100) (i32.const 128)))
    (call $finish (local.get $level)))
  (func $recurse (param $frames i32) (param $level i64)
    (if (i32.eqz (local.get $frames))
      (then (call $callNext (local.get $level)))
      (else (call $recurse (i32.sub (local.get $frames) (i32.const 1)) (local.get $level)))))
  (func $nest
    (local $level i64)
    (local.set $level (call $argument (i32.const 0)))
    (call $recurse
      (i32.add (i32.const %d)
        (i32.mul (i32.const %d) (i32.wrap_i64 (i64.sub (i64.const %d) (local.get $level)))))
      (local.get $level)))
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "nest" (func $nest))
)`

func callNested(
	t *testing.T,
	baseFrames int,
	framesPerStep int,
	topLevel byte,
	hardening bool,
	assert func(verify *testcommon.VMOutputVerifier),
) {
	code := testcommon.WatToWasm(fmt.Sprintf(nestedStackWatTemplate, baseFrames, framesPerStep, int(topLevel)+1))
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(code).
				WithBalance(1000)).
		WithEnableEpochsHandler(enableEpochsHandlerWithFlag(vmhost.VMHardeningV1Flag, &hardening)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("nest").
			WithGasProvided(1000000000).
			WithArguments([]byte{topLevel}).
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *mock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			assert(verify)
		})
}

// Nested synchronous calls run on top of each other on the one native thread stack, and each
// instance has its own frame weight budget, with or without VMHardeningV1Flag. Nesting that stays
// inside every budget runs to the end, and a nested instance that goes over its budget stops with
// the stack limit before anything overflows: the call fails as a whole, like any other failed
// execution.
func TestStackModelV1_NestedCalls(t *testing.T) {
	// A frame of `recurse` weighs 80 + 2 params * 16 + 16 per operand value = 144: the budget of
	// 262144 allows about 1800 of them per instance. Level d runs (top+1-d)*step frames.

	t.Run("every level inside its budget", func(t *testing.T) {
		// top level 2: 400, 800, 1200 frames
		callNested(t, 0, 400, 2, true, func(verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{1}, []byte{2})
		})
	})

	t.Run("a nested level goes over its budget", func(t *testing.T) {
		// top level 1: 1000 frames, then level 0 would run 2000. (Deeper down, the failure goes
		// through the generic failure of the middle levels, which is not the stack model's doing.)
		callNested(t, 0, 1000, 1, true, func(verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnMessage(vmhost.ErrStackLimit.Error())
		})
	})

	t.Run("flag off: the same limit", func(t *testing.T) {
		callNested(t, 0, 1000, 1, false, func(verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnMessage(vmhost.ErrStackLimit.Error())
		})
	})

	t.Run("many levels, each at its budget", func(t *testing.T) {
		// Every level of 8 nested ones runs 1700 frames of about 144, close to the budget: the
		// native stack in use at the deepest call is the sum of them all (about 2 MB), which has
		// to fit the thread stack of the platform. It does on the threads of Linux and macOS (8 MB;
		// measured by recursing in the VM until the thread's stack ran out: about 100000 frames).
		callNested(t, 1700, 0, 7, true, func(verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{1}, []byte{2}, []byte{3}, []byte{4}, []byte{5}, []byte{6}, []byte{7})
		})
	})
}
