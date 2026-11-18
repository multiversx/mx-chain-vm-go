package testcommon

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/multiversx/mx-chain-vm-go/wasmer2"
)

// WatToWasm assembles WebAssembly text format into a binary module, using the executor.
// It only parses; it does not validate, so deliberately invalid modules
// (used by some tests) assemble fine. Panics on error, since it is meant for tests.
func WatToWasm(wat string) []byte {
	code, err := wasmer2.WatToWasm([]byte(wat))
	if err != nil {
		panic(fmt.Sprintf("WatToWasm(): %v", err))
	}
	return code
}

// GetSCCodeFromWat assembles a WebAssembly text file into a binary module.
// Tests that use WAT sources must ask for them explicitly; there is no fallback from .wasm.
func GetSCCodeFromWat(fileName string) []byte {
	wat, err := os.ReadFile(filepath.Clean(fileName))
	if err != nil {
		panic(fmt.Sprintf("GetSCCodeFromWat(): %s: %v", fileName, err))
	}
	return WatToWasm(string(wat))
}

// GetTestSCCodeFromWat assembles the WAT source of a testing contract,
// at test/contracts/<scName>/output/<scName>.wat.
func GetTestSCCodeFromWat(scName string, prefixToTestSC string) []byte {
	return GetSCCodeFromWat(prefixToTestSC + "test/contracts/" + scName + "/output/" + scName + ".wat")
}

// GetTestSCCodeModuleFromWat assembles the WAT source of a module of a testing contract,
// at test/contracts/<scName>/output/<moduleName>.wat.
func GetTestSCCodeModuleFromWat(scName string, moduleName string, prefixToTestSC string) []byte {
	return GetSCCodeFromWat(prefixToTestSC + "test/contracts/" + scName + "/output/" + moduleName + ".wat")
}
