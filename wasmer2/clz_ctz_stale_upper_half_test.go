package wasmer2

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/stretchr/testify/require"
)

// Singlepass x86_64: i32.clz / i32.ctz of a zero whose register holds a stale upper half
// (security finding "stale upper 32 bits of spilled operands"). The emitters tested the register
// with a 64-bit `test`, so clz(0) returned 31 and ctz(0) returned 0 instead of 32.
//
// Checks that the library in this folder was built with the patched wasmer fork: the same contract
// as vm-executor-wasmer/tests/clz_ctz_stale_upper_half_test.rs in the executor (see there for how
// the stale half is made). Only the x86_64 code generator has the bug, so it needs an amd64 library:
// on Apple Silicon run `CGO_ENABLED=1 GOARCH=amd64 go test` (Rosetta, libvmexeccapi.dylib). On arm64 it is skipped,
// since it would pass with or without the patch.
//
// Skipped unless MX_CLZ_CTZ_FIXED=1: the libraries are built with the public wasmer fork in CI, which
// still has the bug. Remove the env check when the fork fix is public and pinned.
//
//	MX_CLZ_CTZ_FIXED=1 CGO_ENABLED=1 GOARCH=amd64 go test -run ClzCtz -count=1 ./wasmer2

const clzCtzData = `(data (i32.const 8) "\ff\ff\ff\ff\ff\ff\ff\ff\01\00\00\00")`

func clzCtzContract(op string, live int) string {
	fill := fmt.Sprintf(`(func $fill (local i64 i64)
    %s%sdrop)`, strings.Repeat("(i64.load (i32.const 8))\n    ", 9), strings.Repeat("i64.add\n    ", 8))
	probe := fmt.Sprintf(`(func $probe (result i32) (local i32 i32)
    %si32.const 5
    i32.const 5
    i32.sub
    local.set 0
    %slocal.get 0
    i32.%s)`, strings.Repeat("(i32.load (i32.const 16))\n    ", live), strings.Repeat("drop\n    ", live), op)
	return fmt.Sprintf(`(module
  (memory $memory 1)
  (export "memory" (memory 0))
  %s
  %s
  %s
  (func $run (call $fill) (i32.store (i32.const 0) (call $probe)))
  (export "run" (func $run)))`, clzCtzData, fill, probe)
}

func runClzCtz(t *testing.T, op string, live int) uint32 {
	code, err := WatToWasm([]byte(clzCtzContract(op, live)))
	require.Nil(t, err)

	gasCostConfig, err := config.CreateGasConfig(config.MakeGasMapForTests())
	require.Nil(t, err)

	exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
		InstanceConfig: executor.InstanceConfig{
			OpcodeVersion: executor.OpcodeVersionV1_1,
			OpcodeCost:    executor.NewOpcodeCost(gasCostConfig.WASMOpcodeCost),
		},
	})
	require.Nil(t, err)

	instance, err := exec.NewInstanceWithOptions(code, executor.CompilationOptions{GasLimit: 1_000_000_000})
	require.Nil(t, err)
	defer instance.Clean()

	require.Nil(t, instance.CallFunction("run"))
	result, err := instance.MemLoad(0, 4)
	require.Nil(t, err)
	return uint32(result[0]) | uint32(result[1])<<8 | uint32(result[2])<<16 | uint32(result[3])<<24
}

func TestWasmer2ClzCtzStaleUpperHalf(t *testing.T) {
	if os.Getenv("MX_CLZ_CTZ_FIXED") != "1" {
		t.Skip("needs libraries built with the wasmer fork fix (not in the pinned public rev yet): set MX_CLZ_CTZ_FIXED=1")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("only the x86_64 code generator has the bug: run with GOARCH=amd64 (Rosetta on Apple Silicon)")
	}
	// the zero is in a spilled slot, copied through a local into a register
	require.Equal(t, uint32(32), runClzCtz(t, "clz", 6), "i32.clz(0): the library has the unpatched wasmer fork")
	require.Equal(t, uint32(32), runClzCtz(t, "ctz", 6), "i32.ctz(0): the library has the unpatched wasmer fork")
	// control: nothing spills
	require.Equal(t, uint32(32), runClzCtz(t, "clz", 3))
	require.Equal(t, uint32(32), runClzCtz(t, "ctz", 3))
}
