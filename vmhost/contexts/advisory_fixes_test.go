package contexts

import (
	"bytes"
	"math/big"
	"strconv"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/data/vm"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/config"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/stretchr/testify/require"
)

func TestAsyncContext_InitState_ResetsCallType(t *testing.T) {
	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			host, _ := initializeVMAndWasmerAsyncContext(t)
			host.EnableEpochsHandlerField = &worldmock.EnableEpochsHandlerStub{
				IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
					return flag == vmhost.FixRawHooksCopyGasLimitsFlag && flagEnabled
				},
			}
			async := makeAsyncContext(t, host, nil)
			async.callType = vm.AsynchronousCallBack

			async.InitState()
			if flagEnabled {
				require.Equal(t, vm.DirectCall, async.callType)
			} else {
				require.Equal(t, vm.AsynchronousCallBack, async.callType)
			}
		})
	}
}

func TestRuntimeContext_VerifyCode_PopSetActiveState(t *testing.T) {
	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			host := InitializeVMAndWasmer()
			host.EnableEpochsHandlerField = &worldmock.EnableEpochsHandlerStub{
				IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
					return flag == vmhost.FixRawHooksCopyGasLimitsFlag && flagEnabled
				},
			}
			runtimeCtx := makeDefaultRuntimeContext(t, host)
			defer runtimeCtx.ClearWarmInstanceCache()
			runtimeCtx.InitState()
			runtimeCtx.iTracker.instance = contextmock.NewInstanceMock(nil)

			runtimeCtx.MustVerifyNextContractCode()
			runtimeCtx.PushState()
			runtimeCtx.verifyCode = false

			runtimeCtx.PopSetActiveState()
			if flagEnabled {
				require.False(t, runtimeCtx.verifyCode)
			} else {
				require.True(t, runtimeCtx.verifyCode)
			}
		})
	}
}

func TestStorageContext_ExtraKeyGasOnCachedAccess(t *testing.T) {
	t.Parallel()

	bigKey := bytes.Repeat([]byte{0xAB}, vmhost.AddressLen+68) // 100 bytes => 68 extra bytes
	val := []byte("v1")
	const dataCopyCost = uint64(3)

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			addr := bytes.Repeat([]byte{1}, vmhost.AddressLen)
			acc := NewVMOutputAccount(addr)
			stubOutput := &contextmock.OutputContextStub{
				GetOutputAccountCalled: func(address []byte) (*vmcommon.OutputAccount, bool) {
					return acc, false
				},
			}
			mockMetering := &contextmock.MeteringContextMock{}
			mockMetering.SetGasSchedule(config.MakeGasMapForTests())
			mockMetering.GasSchedule().BaseOperationCost.DataCopyPerByte = dataCopyCost
			mockMetering.GasSchedule().BaseOperationCost.PersistPerByte = 0
			mockMetering.GasSchedule().BaseOpsAPICost.StorageStore = 10
			mockMetering.BlockGasLimitMock = 1_000_000
			mockMetering.GasLeftMock = 1_000_000

			host := &contextmock.VMHostMock{
				OutputContext:   stubOutput,
				MeteringContext: mockMetering,
				RuntimeContext: &contextmock.RuntimeContextMock{
					FixRawHooksCopyGasLimitsFunc: func() bool { return flagEnabled },
				},
				EnableEpochsHandlerField: &worldmock.EnableEpochsHandlerStub{},
			}
			bcHook := &contextmock.BlockchainHookStub{}
			storageCtx, err := NewStorageContext(host, bcHook, reservedTestPrefix)
			require.NoError(t, err)
			storageCtx.SetAddress(addr)

			// First SetStorage populates cache
			_, err = storageCtx.SetStorage(bigKey, val)
			require.NoError(t, err)

			// Second SetStorage hits cache (usedCache == true)
			gasBeforeSet := mockMetering.GasLeft()
			_, err = storageCtx.SetStorage(bigKey, []byte("v2"))
			require.NoError(t, err)
			setCachedGas := gasBeforeSet - mockMetering.GasLeft()

			// GetStorage also hits cache (usedCache == true)
			gasBeforeGet := mockMetering.GasLeft()
			_, _, usedCache, err := storageCtx.GetStorage(bigKey)
			require.NoError(t, err)
			require.True(t, usedCache)
			getCachedGas := gasBeforeGet - mockMetering.GasLeft()

			expectedExtraKeyGas := uint64(68) * dataCopyCost
			if flagEnabled {
				require.Equal(t, expectedExtraKeyGas, setCachedGas)
				require.Equal(t, expectedExtraKeyGas, getCachedGas)
			} else {
				require.Equal(t, uint64(0), setCachedGas)
				require.Equal(t, uint64(0), getCachedGas)
			}
		})
	}
}

func TestOutputContext_PushState_HeaderCopyGas(t *testing.T) {
	t.Parallel()

	const dataCopyCost = uint64(2)
	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			metering := &contextmock.MeteringContextMock{
				GasCost: &config.GasCost{
					BaseOperationCost: config.BaseOperationCost{DataCopyPerByte: dataCopyCost},
				},
				GasLeftMock: 1_000_000,
			}
			host := &contextmock.VMHostMock{
				RuntimeContext: &contextmock.RuntimeContextMock{
					VMInput:                      &vmcommon.ContractCallInput{},
					FixRawHooksCopyGasLimitsFunc: func() bool { return flagEnabled },
				},
				MeteringContext: metering,
			}
			out, err := NewOutputContext(host)
			require.NoError(t, err)

			// At <= 64 entries, 0 gas is charged
			for i := 0; i < maxFreeHeadersOnPushState; i++ {
				out.Finish([]byte{1})
			}
			out.PushState()
			require.Equal(t, uint64(1_000_000), metering.GasLeft())

			// Add 10 extra ReturnData entries (10*24=240B) and 69 Logs (5 extra => 5*8=40B)
			for i := 0; i < 10; i++ {
				out.Finish([]byte{2})
			}
			for i := 0; i < maxFreeHeadersOnPushState+5; i++ {
				out.WriteLogWithIdentifier([]byte("addr"), nil, nil, []byte("id"))
			}

			gasBefore := metering.GasLeft()
			out.PushState()
			gasUsed := gasBefore - metering.GasLeft()

			if flagEnabled {
				require.Equal(t, (uint64(10*24+5*8))*dataCopyCost, gasUsed)
			} else {
				require.Zero(t, gasUsed)
			}
		})
	}
}

func TestBlockchainContext_GetBalanceBigInt_ShortAddressDoesNotPolluteOutput(t *testing.T) {
	t.Parallel()

	validCtxAddr := bytes.Repeat([]byte{0x11}, vmhost.AddressLen)
	shortAddr := []byte("short_addr")

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			host := &contextmock.VMHostMock{
				RuntimeContext: &contextmock.RuntimeContextMock{
					SCAddress:                    validCtxAddr,
					FixRawHooksCopyGasLimitsFunc: func() bool { return flagEnabled },
				},
				EnableEpochsHandlerField: &worldmock.EnableEpochsHandlerStub{},
			}
			out, err := NewOutputContext(host)
			require.NoError(t, err)
			host.OutputContext = out

			bc, err := NewBlockchainContext(host, worldmock.NewMockWorld())
			require.NoError(t, err)

			bal := bc.GetBalanceBigInt(shortAddr)
			require.Zero(t, bal.Sign())
			if flagEnabled {
				require.Empty(t, out.outputState.OutputAccounts)
			} else {
				require.Len(t, out.outputState.OutputAccounts, 1)
			}
		})
	}
}

func TestOutputContext_WriteLog_SuppressesBuiltinSpoofing(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			host := &contextmock.VMHostStub{
				RuntimeCalled: func() vmhost.RuntimeContext {
					return &contextmock.RuntimeContextMock{
						CallFunction:                 core.BuiltInFunctionESDTTransfer,
						FixRawHooksCopyGasLimitsFunc: func() bool { return flagEnabled },
					}
				},
				IsBuiltinFunctionCallCalled: func(functionName []byte) bool {
					return string(functionName) == core.BuiltInFunctionESDTTransfer
				},
			}
			out, err := NewOutputContext(host)
			require.NoError(t, err)

			out.WriteLog([]byte("sc"), [][]byte{[]byte("t")}, [][]byte{[]byte("d")})
			if flagEnabled {
				require.Empty(t, out.outputState.Logs)
			} else {
				require.Len(t, out.outputState.Logs, 1)
			}
		})
	}
}

func TestOutputContext_Transfer_ReadOnlyNoOpDoesNotAppendOutputTransfer(t *testing.T) {
	t.Parallel()

	sender := bytes.Repeat([]byte{1}, vmhost.AddressLen)
	dest := bytes.Repeat([]byte{2}, vmhost.AddressLen)

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			world := worldmock.NewMockWorld()
			world.AcctMap.PutAccount(&worldmock.Account{
				Address: sender,
				Balance: big.NewInt(100),
			})
			host := &contextmock.VMHostMock{
				RuntimeContext: &contextmock.RuntimeContextMock{
					SCAddress:                    sender,
					ReadOnlyFlag:                 true,
					VMInput:                      &vmcommon.ContractCallInput{},
					FixRawHooksCopyGasLimitsFunc: func() bool { return flagEnabled },
				},
				EnableEpochsHandlerField: &worldmock.EnableEpochsHandlerStub{},
			}
			out, err := NewOutputContext(host)
			require.NoError(t, err)
			host.OutputContext = out
			bc, err := NewBlockchainContext(host, world)
			require.NoError(t, err)
			host.BlockchainContext = bc

			err = out.Transfer(dest, sender, 0, 0, big.NewInt(0), nil, nil, vm.DirectCall)
			require.NoError(t, err)

			destAcc, exists := out.outputState.OutputAccounts[string(dest)]
			if flagEnabled {
				require.False(t, exists)
			} else {
				require.True(t, exists)
				require.Len(t, destAcc.OutputTransfers, 1)
			}
		})
	}
}

func TestManagedTypesContext_PopBackTransferIfAsyncCallBack_MoveSemantics(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			host := &contextmock.VMHostMock{
				RuntimeContext: &contextmock.RuntimeContextMock{
					FixRawHooksCopyGasLimitsFunc: func() bool { return flagEnabled },
				},
				EnableEpochsHandlerField: &worldmock.EnableEpochsHandlerStub{},
			}
			mCtx, err := NewManagedTypesContext(host)
			require.NoError(t, err)
			mCtx.InitState()

			mCtx.AddBackTransfers(big.NewInt(500), []*vmcommon.ESDTTransfer{
				{ESDTTokenName: []byte("TOK-123456"), ESDTValue: big.NewInt(77)},
			}, 1)
			mCtx.PushState()
			mCtx.InitState()

			cbInput := &vmcommon.ContractCallInput{
				VMInput: vmcommon.VMInput{CallType: vm.AsynchronousCallBack},
			}

			// First pop into callback frame
			mCtx.PopBackTransferIfAsyncCallBack(cbInput)
			esdt1, val1 := mCtx.GetBackTransfers()
			require.Equal(t, big.NewInt(500), val1)
			require.Len(t, esdt1, 1)

			// Second pop from same parent stack entry
			mCtx.PopBackTransferIfAsyncCallBack(cbInput)
			esdt2, val2 := mCtx.GetBackTransfers()
			if flagEnabled {
				require.Zero(t, val2.Sign())
				require.Empty(t, esdt2)
			} else {
				require.Equal(t, big.NewInt(500), val2)
				require.Len(t, esdt2, 1)
			}
		})
	}
}
