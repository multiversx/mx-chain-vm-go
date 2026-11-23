package executortest

import (
	"fmt"
	"testing"

	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// textFormatWat is deployed as WebAssembly text, not assembled. Its start function writes 42 at
// address 0 during instantiation, and init and getMarker return that byte. Without
// WasmerHardeningFlag the executor assembles the text and compiles it (the start function runs),
// as it always did: text contracts could be deployed on chain. With the flag, only binary code is
// accepted.
const textFormatWat = `(module
  (import "env" "int64finish" (func $int64finish (param i64)))
  (memory $mem 2)
  (func $start
    (i32.store8 (i32.const 0) (i32.const 42)))
  (start $start)
  (func $init
    (call $int64finish (i64.load8_u (i32.const 0))))
  (func $getMarker
    (call $int64finish (i64.load8_u (i32.const 0))))
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "getMarker" (func $getMarker))
)`

// plainTextWat is a contract with nothing the other WasmerHardeningFlag rules refuse.
const plainTextWat = `(module
  (memory $mem 2)
  (func $init)
  (export "memory" (memory $mem))
  (export "init" (func $init))
)`

// tableTextWat declares a table without a maximum, which the executor always refuses. The Go
// validator, which used to check tables, only looked at code that starts with the wasm magic, so
// in text this table was accepted; now the text is assembled first and checked like binary code.
const tableTextWat = `(module
  (table 1 funcref)
  (memory $mem 2)
  (func $init)
  (export "memory" (memory $mem))
  (export "init" (func $init))
)`

var textFormatCases = []struct {
	name string
	code []byte
	// deploysWithoutFlag is false when the code is refused also without the flag
	deploysWithoutFlag bool
	// deploysWithFlag is true for binary code that nothing else refuses
	deploysWithFlag bool
}{
	{name: "text", code: []byte(plainTextWat), deploysWithoutFlag: true},
	{name: "text after whitespace", code: []byte("\n\t  " + plainTextWat), deploysWithoutFlag: true},
	{name: "text after a comment", code: []byte(";; comment\n" + plainTextWat), deploysWithoutFlag: true},
	{name: "text without (module)", code: []byte(`(memory $mem 2) (func $init) (export "memory" (memory $mem)) (export "init" (func $init))`), deploysWithoutFlag: true},
	{name: "text with a table without maximum", code: []byte(tableTextWat)},
	{name: "not wasm, not text", code: []byte("not a contract")},
	{name: "wasm magic, wrong version", code: append([]byte{0x00, 0x61, 0x73, 0x6d, 0x02, 0x00, 0x00, 0x00}, testcommon.WatToWasm(plainTextWat)[8:]...)},
	{name: "binary", code: testcommon.WatToWasm(plainTextWat), deploysWithoutFlag: true, deploysWithFlag: true},
}

func TestDisallowTextFormatActivation(t *testing.T) {
	for _, tc := range textFormatCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("flag off", func(t *testing.T) {
				deployWithFlag(t, tc.code, vmhost.WasmerHardeningFlag, false, func(verify *testcommon.VMOutputVerifier) {
					if tc.deploysWithoutFlag {
						verify.Ok()
					} else {
						verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
					}
				})
			})

			t.Run("flag on", func(t *testing.T) {
				deployWithFlag(t, tc.code, vmhost.WasmerHardeningFlag, true, func(verify *testcommon.VMOutputVerifier) {
					if tc.deploysWithFlag {
						verify.Ok()
					} else {
						verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
					}
				})
			})
		})
	}
}

// The case of the advisory: a text contract with a start function. Without the flag it deploys and
// its start function runs during instantiation (init returns what it wrote); with the flag it is
// refused.
func TestDisallowTextFormat_StartFunction(t *testing.T) {
	code := []byte(textFormatWat)

	deployWithFlag(t, code, vmhost.WasmerHardeningFlag, false, func(verify *testcommon.VMOutputVerifier) {
		verify.Ok().ReturnData([]byte{42})
	})
	deployWithFlag(t, code, vmhost.WasmerHardeningFlag, true, func(verify *testcommon.VMOutputVerifier) {
		verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
	})
}

// Text deployed without the flag is assembled exactly like the binary it stands for: the same
// outcome for both, whatever the contract.
func TestDisallowTextFormat_TextLikeBinaryWithoutFlag(t *testing.T) {
	for i, wat := range []string{plainTextWat, textFormatWat, tableTextWat, refTypesWat, startFunctionWat} {
		t.Run(fmt.Sprintf("contract %d", i), func(t *testing.T) {
			var binary *vmcommon.VMOutput
			deployWithFlag(t, testcommon.WatToWasm(wat), vmhost.WasmerHardeningFlag, false, func(verify *testcommon.VMOutputVerifier) {
				binary = verify.VmOutput
			})
			deployWithFlag(t, []byte(wat), vmhost.WasmerHardeningFlag, false, func(verify *testcommon.VMOutputVerifier) {
				verify.ReturnCode(binary.ReturnCode).
					ReturnMessage(binary.ReturnMessage).
					ReturnData(binary.ReturnData...)
			})
		})
	}
}
