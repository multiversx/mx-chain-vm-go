package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// forbiddenOpcodeWatTemplate is a minimal contract with a "main" endpoint that finishes with 0.
// The first placeholder takes extra module-level declarations, the second the forbidden instruction,
// as a self-contained statement that leaves the stack unchanged.
const forbiddenOpcodeWatTemplate = `(module
  (type $void (func))
  (type $finish (func (param i64)))
  (import "env" "int64finish" (func $int64finish (type $finish)))
  %s
  (func $main (type $void)
    %s
    (i64.const 0)
    (call $int64finish)
  )
  (memory $mem 1)
  (export "memory" (memory $mem))
  (export "main" (func $main))
)`

// Every table declares a maximum: a table without one is rejected on its own (see
// TestTableWithoutMaximum), before the instruction is looked at, and the case would no longer
// test the instruction.
var forbiddenOpcodeCases = []struct {
	name        string
	declaration string
	instruction string
}{
	{
		name:        "data.drop",
		declaration: `(data "ok")`,
		instruction: `(data.drop 0)`,
	},
	{
		name:        "memory.init",
		declaration: `(data "ok")`,
		instruction: `(memory.init 0 (i32.const 42) (i32.const 0) (i32.const 2))`,
	},
	{
		name:        "memory.fill",
		instruction: `(memory.fill (i32.const 42) (i32.const 5) (i32.const 7))`,
	},
	{
		name:        "memory.copy",
		declaration: `(data (i32.const 1024) "ok")`,
		instruction: `(memory.copy (i32.const 42) (i32.const 1024) (i32.const 2))`,
	},
	{
		// SIMD is not supported; any SIMD instructions make the contract invalid
		name:        "simd",
		instruction: `(drop (i64x2.extract_lane 1 (i8x16.splat (i32.const 42))))`,
	},
	{
		name:        "table.get",
		declaration: `(table $tab 1 1 funcref) (elem (i32.const 0) $main)`,
		instruction: `(drop (table.get $tab (i32.const 0)))`,
	},
	{
		name:        "table.grow",
		declaration: `(table $tab 1 10 funcref) (elem (i32.const 0) $main)`,
		instruction: `(drop (table.grow $tab (ref.null func) (i32.const 1)))`,
	},
	{
		name:        "table.init",
		declaration: `(table $tab 2 2 funcref) (elem $elems func $main)`,
		instruction: `(table.init $tab $elems (i32.const 0) (i32.const 0) (i32.const 1))`,
	},
	{
		name:        "table.set",
		declaration: `(table $tab 1 1 funcref) (elem (i32.const 0) $main)`,
		instruction: `(table.set $tab (i32.const 0) (ref.func $main))`,
	},
	{
		// the tail call proposal is not enabled in the validator, and not in the opcode whitelists
		name:        "return_call",
		instruction: `(return_call $main)`,
	},
	{
		name:        "return_call_indirect",
		declaration: `(table $tab 1 1 funcref) (elem (i32.const 0) $main)`,
		instruction: `(return_call_indirect $tab (type $void) (i32.const 0))`,
	},
	{
		name:        "table.size",
		declaration: `(table $tab 1 1 funcref) (elem (i32.const 0) $main)`,
		instruction: `(drop (table.size $tab))`,
	},
}

func TestForbiddenOps_BulkSIMDAndTailCalls(t *testing.T) {
	for _, tc := range forbiddenOpcodeCases {
		wat := fmt.Sprintf(forbiddenOpcodeWatTemplate, tc.declaration, tc.instruction)
		testCase := testcommon.BuildInstanceCallTest(t).
			WithContracts(
				testcommon.CreateInstanceContract(testcommon.ParentAddress).
					WithCode(testcommon.WatToWasm(wat))).
			WithInput(testcommon.CreateTestContractCallInputBuilder().
				WithGasProvided(100000).
				WithFunction("main").
				Build())

		assertResults := func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		}

		testCase.AndAssertResults(assertResults)
	}
}

// TestTableWithoutMaximum checks the table rule of the executor (a table must declare a maximum),
// with no forbidden instruction in the module.
func TestTableWithoutMaximum(t *testing.T) {
	for _, table := range []string{`(table $tab 1 funcref)`, `(table $tab 1 1 funcref)`} {
		wat := fmt.Sprintf(forbiddenOpcodeWatTemplate, table+` (elem (i32.const 0) $main)`, ``)
		testcommon.BuildInstanceCallTest(t).
			WithContracts(
				testcommon.CreateInstanceContract(testcommon.ParentAddress).
					WithCode(testcommon.WatToWasm(wat))).
			WithInput(testcommon.CreateTestContractCallInputBuilder().
				WithGasProvided(100000).
				WithFunction("main").
				Build()).
			AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
				if table == `(table $tab 1 funcref)` {
					verify.ContractInvalid()
				} else {
					verify.Ok()
				}
			})
	}
}

func TestForbiddenOps_FloatingPoints(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments([]byte{2}).
			WithContractCode(testcommon.GetTestSCCode("num-with-fp", "../../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(_ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestBarnardOpcodesActivation(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(100000000).
			WithContractCode(testcommon.GetTestSCCode("new-blockchain-hooks", "../../../")).
			Build()).
		WithEnableEpochsHandler(&worldmock.EnableEpochsHandlerStub{
			IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
				return flag != vmhost.BarnardOpcodesFlag
			},
		}).
		AndAssertResults(func(stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.
				ContractInvalid()
		})
}
