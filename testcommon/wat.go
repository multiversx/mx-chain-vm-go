package testcommon

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/multiversx/mx-chain-vm-go/wasmer2"
)

// WatToWasm assembles WebAssembly text format into a binary module, using the executor.
// It only parses; it does not validate, so deliberately invalid modules
// (used by some tests) assemble fine.
func WatToWasm(wat []byte) ([]byte, error) {
	return wasmer2.WatToWasm(wat)
}

// GetSCCodeFromWat assembles a WebAssembly text file into a binary module.
// Tests that use WAT sources must ask for them explicitly; there is no fallback from .wasm.
func GetSCCodeFromWat(fileName string) []byte {
	wat, err := os.ReadFile(filepath.Clean(fileName))
	if err != nil {
		panic(fmt.Sprintf("GetSCCodeFromWat(): %s: %v", fileName, err))
	}
	code, err := WatToWasm(wat)
	if err != nil {
		panic(fmt.Sprintf("GetSCCodeFromWat(): %s: %v", fileName, err))
	}
	return code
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
