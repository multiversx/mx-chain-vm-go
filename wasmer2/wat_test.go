package wasmer2

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWatToWasm(t *testing.T) {
	wasm, err := WatToWasm([]byte(`(module (func $f (export "f")))`))
	require.Nil(t, err)
	require.True(t, bytes.HasPrefix(wasm, []byte("\x00asm")))
	require.False(t, bytes.Contains(wasm, []byte("name")))
}

func TestWatToWasm_NotValidated(t *testing.T) {
	_, err := WatToWasm([]byte(`(module (memory 1) (memory 1))`))
	require.Nil(t, err)
}

func TestWatToWasm_LargerThanText(t *testing.T) {
	// data segment bytes are escaped in the text (3 chars each), so this is not larger,
	// but exercise a big module anyway
	wat := `(module (memory 1) (data (i32.const 0) "` + strings.Repeat("a", 5000) + `"))`
	wasm, err := WatToWasm([]byte(wat))
	require.Nil(t, err)
	require.Greater(t, len(wasm), 5000)
}

func TestWatToWasm_Errors(t *testing.T) {
	_, err := WatToWasm([]byte(`(module (bogus))`))
	require.NotNil(t, err)
	_, err = WatToWasm(nil)
	require.NotNil(t, err)
}
