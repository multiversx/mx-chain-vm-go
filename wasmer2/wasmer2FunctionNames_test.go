package wasmer2

import (
	"testing"

	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/stretchr/testify/require"
)

func newInstanceFromWat(t *testing.T, wat string) executor.Instance {
	code, err := WatToWasm([]byte(wat))
	require.Nil(t, err)

	gasCostConfig, err := config.CreateGasConfig(config.MakeGasMapForTests())
	require.Nil(t, err)

	exec, err := ExecutorFactory().CreateExecutor(executor.ExecutorFactoryArgs{
		InstanceConfig: executor.InstanceConfig{
			OpcodeVersion:     executor.OpcodeVersionV1_1,
			OperatorCostTable: executor.NewOperatorCostTable(gasCostConfig.WASMOpcodeCost),
		},
	})
	require.Nil(t, err)

	instance, err := exec.NewInstanceWithOptions(code, executor.CompilationOptions{
		GasLimit: 1_000_000,
	})
	require.Nil(t, err)
	return instance
}

func TestWasmer2Instance_GetFunctionNames(t *testing.T) {
	tests := []struct {
		name     string
		wat      string
		expected []string
	}{
		{
			// the C API gives an empty string, which must not become [""]
			name: "no functions exported",
			wat: `(module
  (memory $mem 2)
  (func $f)
  (global $g (mut i32) (i32.const 0))
  (export "memory" (memory $mem))
  (export "global" (global $g))
)`,
			expected: []string{},
		},
		{
			name: "one function",
			wat: `(module
  (memory $mem 2)
  (func $f)
  (export "memory" (memory $mem))
  (export "init" (func $f))
)`,
			expected: []string{"init"},
		},
		{
			name: "several functions",
			wat: `(module
  (memory $mem 2)
  (func $f)
  (export "memory" (memory $mem))
  (export "init" (func $f))
  (export "a" (func $f))
  (export "b_2" (func $f))
)`,
			expected: []string{"init", "a", "b_2"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			instance := newInstanceFromWat(t, test.wat)
			defer instance.Clean()

			names := instance.GetFunctionNames()
			require.NotNil(t, names)
			require.ElementsMatch(t, test.expected, names)
		})
	}
}
