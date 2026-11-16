package vmhooks

import (
	"testing"

	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	mockcontext "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/stretchr/testify/require"
)

func TestVMHooksImpl_MemLoad_NilInstance(t *testing.T) {
	t.Parallel()

	t.Run("nil host", func(t *testing.T) {
		hooks := NewVMHooksImpl(nil)
		data, err := hooks.MemLoad(0, 10)
		require.Nil(t, data)
		require.ErrorIs(t, err, vmhost.ErrNilInstance)
	})

	t.Run("nil runtime", func(t *testing.T) {
		host := &mockcontext.VMHostMock{
			RuntimeContext: nil,
		}
		hooks := NewVMHooksImpl(host)
		data, err := hooks.MemLoad(0, 10)
		require.Nil(t, data)
		require.ErrorIs(t, err, vmhost.ErrNilInstance)
	})

	t.Run("nil instance", func(t *testing.T) {
		host := &mockcontext.VMHostMock{
			RuntimeContext: &mockcontext.RuntimeContextMock{
				Instance: nil,
			},
		}
		hooks := NewVMHooksImpl(host)
		data, err := hooks.MemLoad(0, 10)
		require.Nil(t, data)
		require.ErrorIs(t, err, vmhost.ErrNilInstance)
	})
}

func TestVMHooksImpl_MemStore_NilInstance(t *testing.T) {
	t.Parallel()

	t.Run("nil host", func(t *testing.T) {
		hooks := NewVMHooksImpl(nil)
		err := hooks.MemStore(0, []byte{1, 2, 3})
		require.ErrorIs(t, err, vmhost.ErrNilInstance)
	})

	t.Run("nil runtime", func(t *testing.T) {
		host := &mockcontext.VMHostMock{
			RuntimeContext: nil,
		}
		hooks := NewVMHooksImpl(host)
		err := hooks.MemStore(0, []byte{1, 2, 3})
		require.ErrorIs(t, err, vmhost.ErrNilInstance)
	})

	t.Run("nil instance", func(t *testing.T) {
		host := &mockcontext.VMHostMock{
			RuntimeContext: &mockcontext.RuntimeContextMock{
				Instance: nil,
			},
		}
		hooks := NewVMHooksImpl(host)
		err := hooks.MemStore(0, []byte{1, 2, 3})
		require.ErrorIs(t, err, vmhost.ErrNilInstance)
	})
}

func TestVMHooksImpl_ConsumeCopyGas(t *testing.T) {
	t.Parallel()

	t.Run("flag disabled consumes 0 gas", func(t *testing.T) {
		metering := &mockcontext.MeteringContextMock{
			GasCost: &config.GasCost{
				BaseOperationCost: config.BaseOperationCost{
					DataCopyPerByte: 50,
				},
			},
			GasLeftMock: 1_000_000,
		}
		runtime := &mockcontext.RuntimeContextMock{
			FixRawHooksCopyGasLimitsFunc: func() bool {
				return false
			},
		}
		host := &mockcontext.VMHostMock{
			RuntimeContext:  runtime,
			MeteringContext: metering,
		}

		hooks := NewVMHooksImpl(host)
		data := make([]byte, 10_000)

		err := hooks.ConsumeCopyGas(data)
		require.NoError(t, err)
		require.Equal(t, uint64(1_000_000), metering.GasLeft())
	})

	t.Run("flag enabled consumes per-byte gas", func(t *testing.T) {
		metering := &mockcontext.MeteringContextMock{
			GasCost: &config.GasCost{
				BaseOperationCost: config.BaseOperationCost{
					DataCopyPerByte: 50,
				},
			},
			GasLeftMock: 1_000_000,
		}
		runtime := &mockcontext.RuntimeContextMock{
			FixRawHooksCopyGasLimitsFunc: func() bool {
				return true
			},
		}
		host := &mockcontext.VMHostMock{
			RuntimeContext:  runtime,
			MeteringContext: metering,
		}

		hooks := NewVMHooksImpl(host)
		data := make([]byte, 200)

		err := hooks.ConsumeCopyGas(data)
		require.NoError(t, err)
		// 200 bytes * 50 gas = 10,000 gas
		require.Equal(t, uint64(990_000), metering.GasLeft())
	})

	t.Run("flag enabled out of gas returns error", func(t *testing.T) {
		metering := &mockcontext.MeteringContextMock{
			GasCost: &config.GasCost{
				BaseOperationCost: config.BaseOperationCost{
					DataCopyPerByte: 50,
				},
			},
			GasLeftMock: 100,
		}
		runtime := &mockcontext.RuntimeContextMock{
			FixRawHooksCopyGasLimitsFunc: func() bool {
				return true
			},
		}
		host := &mockcontext.VMHostMock{
			RuntimeContext:  runtime,
			MeteringContext: metering,
		}

		hooks := NewVMHooksImpl(host)
		data := make([]byte, 100)

		err := hooks.ConsumeCopyGas(data)
		require.ErrorIs(t, err, vmhost.ErrNotEnoughGas)
	})
}

func TestVMHooksImpl_MemStoreWithCopyGas(t *testing.T) {
	t.Parallel()

	gasCost := &config.GasCost{
		BaseOperationCost: config.BaseOperationCost{
			DataCopyPerByte: 50,
		},
	}
	data := []byte("hello world")

	t.Run("success stores data into instance memory", func(t *testing.T) {
		instance := mockcontext.NewInstanceMock(nil)
		runtime := &mockcontext.RuntimeContextMock{
			Instance: instance,
			FixRawHooksCopyGasLimitsFunc: func() bool {
				return true
			},
		}
		metering := &mockcontext.MeteringContextMock{
			GasCost:     gasCost,
			GasLeftMock: 1_000_000,
		}
		host := &mockcontext.VMHostMock{
			RuntimeContext:  runtime,
			MeteringContext: metering,
		}

		hooks := NewVMHooksImpl(host)
		err := hooks.MemStoreWithCopyGas(100, data)
		require.NoError(t, err)

		readBack, err := hooks.MemLoad(100, executor.MemLength(len(data)))
		require.NoError(t, err)
		require.Equal(t, data, readBack)
	})

	t.Run("out of gas fails before storing", func(t *testing.T) {
		instance := mockcontext.NewInstanceMock(nil)
		runtime := &mockcontext.RuntimeContextMock{
			Instance: instance,
			FixRawHooksCopyGasLimitsFunc: func() bool {
				return true
			},
		}
		metering := &mockcontext.MeteringContextMock{
			GasCost: gasCost,
			Err:     vmhost.ErrNotEnoughGas,
		}
		host := &mockcontext.VMHostMock{
			RuntimeContext:  runtime,
			MeteringContext: metering,
		}

		hooks := NewVMHooksImpl(host)
		err := hooks.MemStoreWithCopyGas(100, data)
		require.ErrorIs(t, err, vmhost.ErrNotEnoughGas)
	})
}

func TestVMHooksImpl_MemLoadAddress(t *testing.T) {
	t.Parallel()

	mem := &mockcontext.MemoryMock{
		Pages:    1,
		PageSize: 100,
		Contents: make([]byte, 100),
	}
	expectedAddr := make([]byte, vmhost.AddressLen)
	for i := range expectedAddr {
		expectedAddr[i] = byte(i + 1)
	}
	copy(mem.Contents[10:42], expectedAddr)

	makeHooks := func(flagEnabled bool) *VMHooksImpl {
		instance := mockcontext.NewInstanceMock(nil)
		instance.Memory = mem
		host := &mockcontext.VMHostMock{
			RuntimeContext: &mockcontext.RuntimeContextMock{
				Instance: instance,
				FixRawHooksCopyGasLimitsFunc: func() bool {
					return flagEnabled
				},
			},
		}
		return NewVMHooksImpl(host)
	}

	t.Run("valid 32-byte address succeeds", func(t *testing.T) {
		addr, err := makeHooks(true).MemLoadAddress(10)
		require.NoError(t, err)
		require.Equal(t, expectedAddr, addr)
	})

	t.Run("truncated slice near end of memory fails under flag", func(t *testing.T) {
		addr, err := makeHooks(true).MemLoadAddress(90)
		require.Nil(t, addr)
		require.ErrorIs(t, err, vmhost.ErrLengthOfBufferNotCorrect)
	})

	t.Run("truncated slice near end of memory preserved when flag disabled", func(t *testing.T) {
		addr, err := makeHooks(false).MemLoadAddress(90)
		require.NoError(t, err)
		require.Len(t, addr, 10)
	})
}
