package executortest

import (
	"fmt"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// textFormatWat is deployed as WebAssembly text, not assembled. Its start function writes 42 at
// address 0 during instantiation, and init and getMarker return that byte. The executor used to
// assemble text and compile it (and run its start function); no text contract was ever deployed on
// chain, so now only binary code is accepted, with or without VMHardeningV1Flag.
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

// plainTextWat is a contract with nothing the other VMHardeningV1Flag rules refuse.
const plainTextWat = `(module
  (memory $mem 2)
  (func $init)
  (export "memory" (memory $mem))
  (export "init" (func $init))
)`

var textFormatCases = []struct {
	name string
	code []byte
	// deploys is true for binary code that nothing else refuses
	deploys bool
}{
	{name: "text", code: []byte(plainTextWat)},
	{name: "text after whitespace", code: []byte("\n\t  " + plainTextWat)},
	{name: "text after a comment", code: []byte(";; comment\n" + plainTextWat)},
	{name: "text without (module)", code: []byte(`(memory $mem 2) (func $init) (export "memory" (memory $mem)) (export "init" (func $init))`)},
	{name: "text with a start function", code: []byte(textFormatWat)},
	{name: "not wasm, not text", code: []byte("not a contract")},
	{name: "wasm magic, wrong version", code: append([]byte{0x00, 0x61, 0x73, 0x6d, 0x02, 0x00, 0x00, 0x00}, testcommon.WatToWasm(plainTextWat)[8:]...)},
	{name: "binary", code: testcommon.WatToWasm(plainTextWat), deploys: true},
}

func TestDisallowTextFormat(t *testing.T) {
	for _, tc := range textFormatCases {
		for _, flag := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, flag %v", tc.name, flag), func(t *testing.T) {
				deployWithFlag(t, tc.code, vmhost.VMHardeningV1Flag, flag, func(verify *testcommon.VMOutputVerifier) {
					if tc.deploys {
						verify.Ok()
					} else {
						verify.ContractInvalid().ReturnMessage(vmhost.ErrContractInvalid.Error())
					}
				})
			})
		}
	}
}
