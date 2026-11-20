package executortest

import (
	"fmt"
	"testing"

	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// importSignatureWatTemplate is a minimal contract that imports one VM hook with the given
// signature.
const importSignatureWatTemplate = `(module
  (import "env" "%s" (func %s))
  (memory $mem 2)
  (func $init)
  (export "memory" (memory $mem))
  (export "init" (func $init))
)`

// A contract that imports a VM hook with a signature that is not the hook's, or one that does not
// exist, cannot be instantiated: the deploy is refused with the return code of an invalid contract
// (not an execution failure), and nothing is created. (The engine does the check: see wasmer2/importSignature_test.go.)
func TestDeploy_ImportSignature(t *testing.T) {
	// env.bigIntNew is (i64) -> i32 in the VM
	tests := []struct {
		name      string
		hook      string
		signature string
		valid     bool
	}{
		{"correct signature", "bigIntNew", "(param i64) (result i32)", true},
		{"wrong parameter type", "bigIntNew", "(param i32) (result i32)", false},
		{"missing parameter", "bigIntNew", "(result i32)", false},
		{"extra parameter", "bigIntNew", "(param i64 i64) (result i32)", false},
		{"wrong result type", "bigIntNew", "(param i64) (result i64)", false},
		{"missing result", "bigIntNew", "(param i64)", false},
		{"unknown hook", "bigIntNoSuchHook", "(param i64) (result i32)", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			code := testcommon.WatToWasm(fmt.Sprintf(importSignatureWatTemplate, test.hook, test.signature))
			// every flag is on (the flag given is only the one the helper toggles)
			deployWithFlag(t, code, vmhost.DisallowRefParamsFlag, true, func(verify *testcommon.VMOutputVerifier) {
				if test.valid {
					verify.Ok()
					return
				}
				verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
			})
		})
	}
}

// The same contract, already stored (as a contract deployed before a check existed could be), when
// it is called.
func TestCall_ImportSignature(t *testing.T) {
	code := testcommon.WatToWasm(fmt.Sprintf(importSignatureWatTemplate, "bigIntNew", "(param i32) (result i32)"))
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(code).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("init").
			WithGasProvided(1000000).
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
		})
}
