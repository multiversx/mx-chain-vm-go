package vmhooks

import (
	"bytes"
	"math"
	"math/big"
	"testing"

	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	mockcontext "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	twos "github.com/multiversx/mx-components-big-int/twos-complement"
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

type memLoadSpyInstance struct {
	*mockcontext.InstanceMock
	memLoadCalls int
}

func (s *memLoadSpyInstance) MemLoad(memPtr executor.MemPtr, length executor.MemLength) ([]byte, error) {
	s.memLoadCalls++
	return s.InstanceMock.MemLoad(memPtr, length)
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
		instance.Memory = &mockcontext.MemoryMock{
			Pages:    1,
			PageSize: 200,
			Contents: make([]byte, 200),
		}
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
		require.Equal(t, make([]byte, len(data)), instance.Memory.Data()[100:100+len(data)])
	})

	t.Run("MemLoadWithCopyGas meters before reading and handles zero and negative lengths", func(t *testing.T) {
		baseInstance := mockcontext.NewInstanceMock(nil)
		baseInstance.Memory = &mockcontext.MemoryMock{
			Pages:    1,
			PageSize: 200,
			Contents: make([]byte, 200),
		}
		copy(baseInstance.Memory.Data()[10:20], []byte("0123456789"))
		spyInstance := &memLoadSpyInstance{InstanceMock: baseInstance}
		runtime := &mockcontext.RuntimeContextMock{
			Instance: spyInstance,
			FixRawHooksCopyGasLimitsFunc: func() bool {
				return true
			},
		}
		metering := &mockcontext.MeteringContextMock{
			GasCost: &config.GasCost{
				BaseOperationCost: config.BaseOperationCost{
					DataCopyPerByte: 1,
				},
			},
			GasLeftMock: 5, // dataCopyPerByte=1, reading 10 bytes must fail OOG before MemLoad
		}
		host := &mockcontext.VMHostMock{
			RuntimeContext:  runtime,
			MeteringContext: metering,
		}
		hooks := NewVMHooksImpl(host)
		got, err := hooks.MemLoadWithCopyGas(10, 10)
		require.ErrorIs(t, err, vmhost.ErrNotEnoughGas)
		require.Nil(t, got)
		require.Equal(t, 0, spyInstance.memLoadCalls)

		got, err = hooks.MemLoadWithCopyGas(10, 0)
		require.NoError(t, err)
		require.Empty(t, got)
		require.Equal(t, uint64(5), metering.GasLeft())
		require.Equal(t, 1, spyInstance.memLoadCalls)

		got, err = hooks.MemLoadWithCopyGas(10, -1)
		require.ErrorIs(t, err, executor.ErrMemoryNegativeLength)
		require.Nil(t, got)
		require.Equal(t, uint64(5), metering.GasLeft())
		require.Equal(t, 2, spyInstance.memLoadCalls)

		metering.GasLeftMock = 100
		got, err = hooks.MemLoadWithCopyGas(10, 10)
		require.NoError(t, err)
		require.Equal(t, []byte("0123456789"), got)
		require.Equal(t, uint64(90), metering.GasLeft())
		require.Equal(t, 3, spyInstance.memLoadCalls)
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

func TestVMHooksImpl_MemLoadMultiple(t *testing.T) {
	t.Parallel()

	instance := mockcontext.NewInstanceMock(nil)
	instance.Memory = &mockcontext.MemoryMock{
		Pages:    1,
		PageSize: 64,
		Contents: []byte("abcdef0123456789" + string(make([]byte, 48))),
	}
	hooks := NewVMHooksImpl(&mockcontext.VMHostMock{
		RuntimeContext: &mockcontext.RuntimeContextMock{
			Instance: instance,
		},
	})

	emptyRes, err := hooks.MemLoadMultiple(0, nil)
	require.NoError(t, err)
	require.Empty(t, emptyRes)

	multiRes, err := hooks.MemLoadMultiple(0, []int32{3, 0, 5})
	require.NoError(t, err)
	require.Equal(t, [][]byte{[]byte("abc"), {}, []byte("def01")}, multiRes)

	badRes, err := hooks.MemLoadMultiple(60, []int32{10, 2})
	require.Nil(t, badRes)
	require.ErrorIs(t, err, executor.ErrMemoryBadBounds)
}

type drainMeteringMock struct {
	*mockcontext.MeteringContextMock
}

func (d *drainMeteringMock) UseGasBounded(gas uint64) error {
	if d.GasLeftMock < gas {
		return vmhost.ErrNotEnoughGas
	}
	d.GasLeftMock -= gas
	return nil
}

func TestVMHooksImpl_FailExecution(t *testing.T) {
	t.Parallel()

	t.Run("nil error is a no-op", func(t *testing.T) {
		metering := &drainMeteringMock{MeteringContextMock: &mockcontext.MeteringContextMock{GasLeftMock: 500}}
		var baseRuntime vmhost.RuntimeContext = &mockcontext.RuntimeContextMock{}
		runtimeWrapper := mockcontext.NewRuntimeContextWrapper(&baseRuntime)
		var capturedErr error
		runtimeWrapper.FailExecutionFunc = func(err error) {
			capturedErr = err
		}
		hooks := NewVMHooksImpl(&mockcontext.VMHostMock{
			RuntimeContext:  runtimeWrapper,
			MeteringContext: metering,
		})

		hooks.FailExecution(nil)
		require.NoError(t, capturedErr)
		require.Equal(t, uint64(500), metering.GasLeft())
	})

	t.Run("non-nil error drains remaining gas and calls FailExecution", func(t *testing.T) {
		metering := &drainMeteringMock{MeteringContextMock: &mockcontext.MeteringContextMock{GasLeftMock: 500}}
		var baseRuntime vmhost.RuntimeContext = &mockcontext.RuntimeContextMock{}
		runtimeWrapper := mockcontext.NewRuntimeContextWrapper(&baseRuntime)
		var capturedErr error
		runtimeWrapper.FailExecutionFunc = func(err error) {
			capturedErr = err
		}
		hooks := NewVMHooksImpl(&mockcontext.VMHostMock{
			RuntimeContext:  runtimeWrapper,
			MeteringContext: metering,
		})

		hooks.FailExecution(vmhost.ErrNotEnoughGas)
		require.ErrorIs(t, capturedErr, vmhost.ErrNotEnoughGas)
		require.Zero(t, metering.GasLeft())
	})
}

func TestSmallIntGetArgument_FastPath(t *testing.T) {
	t.Parallel()

	newHooks := func(args [][]byte, gasLeft uint64) (*VMHooksImpl, *mockcontext.MeteringContextMock, *error) {
		var failedErr error
		var baseRuntime vmhost.RuntimeContext = &mockcontext.RuntimeContextMock{
			VMInput: &vmcommon.ContractCallInput{
				VMInput: vmcommon.VMInput{
					Arguments: args,
				},
			},
			FixRawHooksCopyGasLimitsFunc: func() bool {
				return true
			},
		}
		runtimeWrapper := mockcontext.NewRuntimeContextWrapper(&baseRuntime)
		runtimeWrapper.FailExecutionFunc = func(err error) {
			failedErr = err
		}
		metering := &mockcontext.MeteringContextMock{
			GasLeftMock: gasLeft,
			GasCost: &config.GasCost{
				BaseOpsAPICost:    config.BaseOpsAPICost{Int64GetArgument: 10},
				BaseOperationCost: config.BaseOperationCost{DataCopyPerByte: 2},
			},
		}
		hooks := NewVMHooksImpl(&mockcontext.VMHostMock{
			RuntimeContext:  runtimeWrapper,
			MeteringContext: metering,
		})
		return hooks, metering, &failedErr
	}

	unsignedCases := []struct {
		name      string
		arg       []byte
		wantVal   int64
		expectErr error
	}{
		{name: "empty", arg: []byte{}, wantVal: 0},
		{name: "zero byte", arg: []byte{0x00}, wantVal: 0},
		{name: "one", arg: []byte{0x01}, wantVal: 1},
		{name: "0x80", arg: []byte{0x80}, wantVal: 0x80},
		{name: "MaxInt64", arg: []byte{0x7f, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, wantVal: math.MaxInt64},
		{name: "MinInt64 bit pattern", arg: []byte{0x80, 0, 0, 0, 0, 0, 0, 0}, wantVal: math.MinInt64},
		{name: "MaxUint64", arg: []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, wantVal: -1},
		{name: "9-byte zero-padded MaxUint64", arg: []byte{0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, wantVal: -1},
		{name: "9-byte overflow", arg: []byte{0x01, 0, 0, 0, 0, 0, 0, 0, 0}, expectErr: vmhost.ErrArgOutOfRange},
	}

	for _, tc := range unsignedCases {
		tc := tc
		t.Run("unsigned/"+tc.name, func(t *testing.T) {
			hooks, _, failedErr := newHooks([][]byte{tc.arg}, 1_000)
			got := hooks.SmallIntGetUnsignedArgument(0)
			if tc.expectErr != nil {
				require.ErrorIs(t, *failedErr, tc.expectErr)
				require.Zero(t, got)
				return
			}
			require.NoError(t, *failedErr)
			require.Equal(t, tc.wantVal, got)
			expectedBig := big.NewInt(0).SetBytes(tc.arg)
			require.True(t, expectedBig.IsUint64())
			require.Equal(t, int64(expectedBig.Uint64()), got)
		})
	}

	signedCases := []struct {
		name      string
		arg       []byte
		wantVal   int64
		expectErr error
	}{
		{name: "empty", arg: []byte{}, wantVal: 0},
		{name: "zero byte", arg: []byte{0x00}, wantVal: 0},
		{name: "one", arg: []byte{0x01}, wantVal: 1},
		{name: "0x80 (-128)", arg: []byte{0x80}, wantVal: -128},
		{name: "0xff (-1)", arg: []byte{0xff}, wantVal: -1},
		{name: "MaxInt64", arg: []byte{0x7f, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, wantVal: math.MaxInt64},
		{name: "MinInt64", arg: []byte{0x80, 0, 0, 0, 0, 0, 0, 0}, wantVal: math.MinInt64},
		{name: "9-byte zero-padded MaxInt64", arg: []byte{0x00, 0x7f, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, wantVal: math.MaxInt64},
		{name: "9-byte sign-extended -1", arg: bytes.Repeat([]byte{0xff}, 9), wantVal: -1},
		{name: "9-byte sign-extended MinInt64", arg: []byte{0xff, 0x80, 0, 0, 0, 0, 0, 0, 0}, wantVal: math.MinInt64},
		{name: "9-byte underflow", arg: []byte{0xff, 0x7f, 0, 0, 0, 0, 0, 0, 0}, expectErr: vmhost.ErrArgOutOfRange},
	}

	for _, tc := range signedCases {
		tc := tc
		t.Run("signed/"+tc.name, func(t *testing.T) {
			hooks, _, failedErr := newHooks([][]byte{tc.arg}, 1_000)
			got := hooks.SmallIntGetSignedArgument(0)
			if tc.expectErr != nil {
				require.ErrorIs(t, *failedErr, tc.expectErr)
				require.Zero(t, got)
				return
			}
			require.NoError(t, *failedErr)
			require.Equal(t, tc.wantVal, got)
			expectedBig := twos.SetBytes(big.NewInt(0), tc.arg)
			require.True(t, expectedBig.IsInt64())
			require.Equal(t, expectedBig.Int64(), got)
		})
	}

	t.Run("index out of range and copy gas OOG", func(t *testing.T) {
		hooks, _, failedErr := newHooks([][]byte{{1}}, 1_000)
		require.Zero(t, hooks.SmallIntGetUnsignedArgument(1))
		require.ErrorIs(t, *failedErr, vmhost.ErrArgIndexOutOfRange)

		hooks, _, failedErr = newHooks([][]byte{bytes.Repeat([]byte{0}, 20)}, 20) // 10 base + 40 copy > 20
		require.Equal(t, int64(1), hooks.SmallIntGetSignedArgument(0))
		require.ErrorIs(t, *failedErr, vmhost.ErrNotEnoughGas)
	})
}
