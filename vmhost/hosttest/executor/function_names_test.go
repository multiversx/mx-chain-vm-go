package executortest

import (
	"fmt"
	"strings"
	"testing"

	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// The format of the names of the exported functions (letters, digits, underscore, no leading digit,
// under 256 bytes) is checked by the executor, when it creates the instance, and always (not behind
// a flag). The host checks the reserved and protected names, and the arity of the functions (no
// parameters, no results), after that.
//
// Before, the names reached the host as one '|'-separated, NUL-terminated string, so a name with a
// NUL byte or a '|' truncated or split the list, and the exports after it were not checked.

const exportedNamesWatTemplate = `(module
  (memory $mem 2)
  (func $f)
  (export "memory" (memory $mem))
  %s
)`

func exportsOf(names ...string) string {
	var exports strings.Builder
	for _, name := range names {
		exports.WriteString(fmt.Sprintf("(export \"%s\" (func $f))\n  ", name))
	}
	return exports.String()
}

func namesContract(names ...string) []byte {
	return testcommon.WatToWasm(fmt.Sprintf(exportedNamesWatTemplate, exportsOf(names...)))
}

// deployIgnoringFlag deploys with the hardening flag both off and on: the rules do not depend on it.
func deployIgnoringFlag(t *testing.T, code []byte, assert func(verify *testcommon.VMOutputVerifier)) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("hardening %t", enabled), func(t *testing.T) {
			deployWithFlag(t, code, vmhost.VMHardeningV1Flag, enabled, assert)
		})
	}
}

func TestDeploy_ValidFunctionNames(t *testing.T) {
	names := [][]string{
		{"init"},
		{"init", "callBack", "_", "a1_B2"},
		{"init", "upgrade", "getGasLeft2"}, // 'upgrade' is not 'upgradeContract'; a hook name with a suffix
		{"init", strings.Repeat("a", 255)},
	}
	for _, exported := range names {
		t.Run(strings.Join(exported, ","), func(t *testing.T) {
			deployIgnoringFlag(t, namesContract(exported...), func(verify *testcommon.VMOutputVerifier) {
				verify.Ok()
			})
		})
	}
}

func TestDeploy_InvalidFunctionNames(t *testing.T) {
	tests := []struct {
		name     string
		exported []string
	}{
		{"empty", []string{"init", ""}},
		{"256 bytes", []string{"init", strings.Repeat("a", 256)}},
		{"300 bytes", []string{"init", strings.Repeat("a", 300)}},
		{"leading digit", []string{"init", "1abc"}},
		{"only a digit", []string{"init", "3"}},
		{"space", []string{"init", "a b"}},
		{"dash", []string{"init", "a-b"}},
		{"dot", []string{"init", "a.b"}},
		{"dollar", []string{"init", "a$"}},
		{"separator", []string{"init", "a|b"}},
		{"only separator", []string{"init", "|"}},
		{"utf-8", []string{"init", "é"}},
		{"utf-8 only", []string{"init", "π"}},
		{"newline", []string{"init", `a\0ab`}},
		{"NUL inside", []string{"init", `a\00b`}},
		{"trailing NUL", []string{"init", `a\00`}},
		{"only NUL", []string{"init", `\00`}},
		{"first export", []string{"1abc", "init"}},
		{"last export", []string{"init", "ok", "fine", "not fine"}},
		// the shape of the finding: the first name has a NUL after a valid prefix, and the protected
		// or reserved names come after it (they used to be cut off the list)
		{"NUL then protected name", []string{`ok\00x`, "transferValueOnly"}},
		{"NUL then every protected name", []string{`ok\00x`, "internalVMErrors", "transferValueOnly", "writeLog", "signalError", "completedTxEvent"}},
		{"NUL then reserved name", []string{`ok\00x`, "upgradeContract", "deleteContract", "bigIntNew"}},
		{"separator then protected name", []string{"a|transferValueOnly"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			deployIgnoringFlag(t, namesContract(test.exported...), func(verify *testcommon.VMOutputVerifier) {
				verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
			})
		})
	}
}

// A contract that exports no functions has always been invalid, with the flag off or on. (The host
// used to get its names as one empty string, and an empty name failed the format check. The deploy
// must not get as far as looking for "init".)
func TestDeploy_NoExportedFunctions(t *testing.T) {
	contracts := map[string]string{
		"nothing but memory": `(module
  (memory $mem 2)
  (export "memory" (memory $mem))
)`,
		"functions, none exported": `(module
  (memory $mem 2)
  (func $init)
  (func $other)
  (export "memory" (memory $mem))
)`,
		"other exports only": `(module
  (memory $mem 2)
  (table $table 1 1 funcref)
  (global $global (mut i32) (i32.const 66560))
  (export "memory" (memory $mem))
  (export "table" (table $table))
  (export "global" (global $global))
)`,
	}
	for name, wat := range contracts {
		t.Run(name, func(t *testing.T) {
			deployIgnoringFlag(t, testcommon.WatToWasm(wat), func(verify *testcommon.VMOutputVerifier) {
				verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
			})
		})
	}
}

// The names that stay the host's to refuse.
func TestDeploy_ReservedAndProtectedNames(t *testing.T) {
	for _, name := range []string{
		"upgradeContract", "deleteContract", // the VM's own
		"bigIntNew", "getGasLeft", "signalError", // VM hooks
		"transferValueOnly", "writeLog", "completedTxEvent", "internalVMErrors", // protected
	} {
		t.Run(name, func(t *testing.T) {
			deployIgnoringFlag(t, namesContract("init", name), func(verify *testcommon.VMOutputVerifier) {
				verify.ContractInvalid()
			})
		})
	}
}

const endpointArityWatTemplate = `(module
  (memory $mem 2)
  (func $init)
  (func $endpoint %s %s)
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "endpoint" (func $endpoint))
)`

func TestDeploy_EndpointArity(t *testing.T) {
	tests := []struct {
		name      string
		signature string
		body      string
		valid     bool
	}{
		{"no params, no result", "", "", true},
		{"i32 param", "(param i32)", "", false},
		{"i64 param", "(param i64)", "", false},
		{"two params", "(param i32 i64)", "", false},
		{"i32 result", "(result i32)", "i32.const 0", false},
		{"i64 result", "(result i64)", "i64.const 0", false},
		{"param and result", "(param i32) (result i32)", "local.get 0", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			code := testcommon.WatToWasm(fmt.Sprintf(endpointArityWatTemplate, test.signature, test.body))
			deployIgnoringFlag(t, code, func(verify *testcommon.VMOutputVerifier) {
				if test.valid {
					verify.Ok()
					return
				}
				verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
			})
		})
	}
}

// A VM hook imported and exported as an endpoint has the hook's signature, not a void one.
func TestDeploy_ImportedHookExportedAsEndpoint(t *testing.T) {
	code := testcommon.WatToWasm(`(module
  (import "env" "bigIntNew" (func $bigIntNew (param i64) (result i32)))
  (memory $mem 2)
  (func $init)
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "endpoint" (func $bigIntNew))
)`)
	deployIgnoringFlag(t, code, func(verify *testcommon.VMOutputVerifier) {
		verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
	})
}

// The same contracts already stored (as a contract deployed before the rules existed could be), when
// they are called: the executor refuses them, whatever the endpoint called. (The arity is only
// verified on deploy.)
func TestCall_InvalidExports(t *testing.T) {
	contracts := map[string][]byte{
		"NUL name":    namesContract("init", `a\00b`),
		"separator":   namesContract("init", "a|b"),
		"digit start": namesContract("init", "1abc"),
	}
	for name, code := range contracts {
		t.Run(name, func(t *testing.T) {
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
		})
	}
}
