package wasmer2

import (
	"errors"
	"fmt"
	"runtime"
)

// WatToWasm assembles WebAssembly text format into a binary module, using the executor.
// It only parses; it does not validate, so deliberately invalid modules
// (used by some tests) assemble fine. Meant for tests and tooling, not for production paths.
func WatToWasm(wat []byte) ([]byte, error) {
	if len(wat) == 0 {
		return nil, errors.New("empty WAT input")
	}

	// the executor reports errors through a thread-local last error
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// the binary is usually smaller than the text; if not, the executor tells us the size needed
	wasm := make([]byte, len(wat)+64)
	for attempt := 0; attempt < 2; attempt++ {
		n := cWasmerWatToWasm(&wat[0], cInt(len(wat)), &wasm[0], cInt(len(wasm)), nil)
		if n < 0 {
			message, _ := GetLastError()
			return nil, fmt.Errorf("WAT assembly failed: %s", message)
		}
		if int(n) <= len(wasm) {
			return wasm[:n], nil
		}
		wasm = make([]byte, n)
	}
	return nil, errors.New("WAT assembly failed: unstable output size")
}
