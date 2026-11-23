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

				// GetStorageFromAddress on cached key also charges extraBytes before returning
				gasBeforeFromAddr := mockMetering.GasLeft()
				_, _, usedCacheFromAddr, errFromAddr := storageCtx.GetStorageFromAddress(addr, bigKey)
				require.NoError(t, errFromAddr)
				require.True(t, usedCacheFromAddr)
				require.Equal(t, expectedExtraKeyGas, gasBeforeFromAddr-mockMetering.GasLeft())

				// Insufficient gas fails OOG before trie lookup on GetStorageFromAddress
				mockMetering.GasLeftMock = expectedExtraKeyGas - 1
				trieCalled := false
				bcHook.GetStorageDataCalled = func(_, _ []byte) ([]byte, uint32, error) {
					trieCalled = true
					return nil, 0, nil
				}
				_, _, _, errOOG := storageCtx.GetStorageFromAddress(addr, bytes.Repeat([]byte{0xCD}, vmhost.AddressLen+68))
				require.ErrorIs(t, errOOG, vmhost.ErrNotEnoughGas)
				require.False(t, trieCalled)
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

func TestOutputContext_WriteLog_SuppressesProtectedIdentifiers(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		funcName         string
		expectSuppressed bool
	}{
		{name: "SCDeploy", funcName: core.SCDeployIdentifier, expectSuppressed: true},
		{name: "SCUpgrade", funcName: core.SCUpgradeIdentifier, expectSuppressed: true},
		{name: "internalVMErrors", funcName: core.InternalVMErrorsOperation, expectSuppressed: true},
		{name: "transferValueOnly", funcName: vmhost.TransferValueOnlyString, expectSuppressed: true},
		{name: "writeLog", funcName: core.WriteLogIdentifier, expectSuppressed: true},
		{name: "signalError", funcName: core.SignalErrorOperation, expectSuppressed: true},
		{name: "completedTxEvent", funcName: core.CompletedTxEventIdentifier, expectSuppressed: true},
		{name: "normalEndpoint", funcName: "emitEvent", expectSuppressed: false},
	}

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			for _, tc := range testCases {
				tc := tc
				t.Run(tc.name, func(t *testing.T) {
					host := &contextmock.VMHostStub{
						RuntimeCalled: func() vmhost.RuntimeContext {
							return &contextmock.RuntimeContextMock{
								CallFunction:                 tc.funcName,
								FixRawHooksCopyGasLimitsFunc: func() bool { return flagEnabled },
							}
						},
						IsBuiltinFunctionCallCalled: func(functionName []byte) bool {
							return false
						},
					}
					out, err := NewOutputContext(host)
					require.NoError(t, err)

					out.WriteLog([]byte("sc"), [][]byte{[]byte("t")}, [][]byte{[]byte("d")})
					if flagEnabled && tc.expectSuppressed {
						require.Empty(t, out.outputState.Logs)
					} else {
						require.Len(t, out.outputState.Logs, 1)
						require.Equal(t, []byte(tc.funcName), out.outputState.Logs[0].Identifier)
					}

					// WriteLogWithIdentifier bypasses WriteLog filtering so internal protocol events (e.g. SCDeploy/SCUpgrade) still record.
					out.WriteLogWithIdentifier([]byte("sc"), [][]byte{[]byte("t")}, [][]byte{[]byte("d")}, []byte(tc.funcName))
					expectedLen := 1
					if !(flagEnabled && tc.expectSuppressed) {
						expectedLen = 2
					}
					require.Len(t, out.outputState.Logs, expectedLen)
					require.Equal(t, []byte(tc.funcName), out.outputState.Logs[expectedLen-1].Identifier)
				})
			}
		})
	}
}

func TestOutputContext_NumLogs_PersistsAcrossCensorAndResetsOnInit(t *testing.T) {
	t.Parallel()

	host := &contextmock.VMHostStub{
		RuntimeCalled: func() vmhost.RuntimeContext {
			return &contextmock.RuntimeContextMock{}
		},
	}
	out, err := NewOutputContext(host)
	require.NoError(t, err)
	require.Equal(t, 0, out.NumLogs())

	out.WriteLogWithIdentifier([]byte("sc"), nil, nil, []byte("ev1"))
	out.WriteLogWithIdentifier([]byte("sc"), nil, nil, []byte("ev2"))
	require.Equal(t, 2, out.NumLogs())

	// Nested ExecuteOnDestContext snapshots and censors outputState.Logs,
	// while NumLogs must remain monotonic within the transaction.
	out.PushState()
	out.CensorVMOutput()
	require.Empty(t, out.outputState.Logs)
	require.Equal(t, 2, out.NumLogs())

	out.WriteLogWithIdentifier([]byte("sc"), nil, nil, []byte("ev3"))
	require.Equal(t, 3, out.NumLogs())

	out.InitState()
	require.Equal(t, 0, out.NumLogs())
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

func TestOutputContext_PushState_OutOfGasFailsExecution(t *testing.T) {
	t.Parallel()

	const dataCopyCost = uint64(2)
	metering := &contextmock.MeteringContextMock{
		GasCost: &config.GasCost{
			BaseOperationCost: config.BaseOperationCost{DataCopyPerByte: dataCopyCost},
		},
		GasLeftMock: 10,
	}
	var failErr error
	var rt vmhost.RuntimeContext = &contextmock.RuntimeContextMock{
		VMInput:                      &vmcommon.ContractCallInput{},
		FixRawHooksCopyGasLimitsFunc: func() bool { return true },
	}
	runtimeWrapper := contextmock.NewRuntimeContextWrapper(&rt)
	runtimeWrapper.FailExecutionFunc = func(err error) {
		failErr = err
	}

	host := &contextmock.VMHostMock{
		RuntimeContext:  runtimeWrapper,
		MeteringContext: metering,
	}
	out, err := NewOutputContext(host)
	require.NoError(t, err)

	for i := 0; i < maxFreeHeadersOnPushState+10; i++ {
		out.Finish([]byte{1})
	}

	errPush := out.PushStateChecked()
	require.ErrorIs(t, errPush, vmhost.ErrNotEnoughGas)
	require.Equal(t, uint64(10), metering.GasLeft())
	require.Equal(t, 0, len(out.stateStack))
	require.Nil(t, failErr)

	out.PushState()
	require.ErrorIs(t, failErr, vmhost.ErrNotEnoughGas)
	require.Equal(t, uint64(10), metering.GasLeft())
	require.Equal(t, 0, len(out.stateStack))
}

func TestOutputContext_Transfer_ReadOnlyRejectsAsyncEmptyTransfer(t *testing.T) {
	t.Parallel()

	sender := bytes.Repeat([]byte{0x01}, vmhost.AddressLen)
	dest := bytes.Repeat([]byte{0x02}, vmhost.AddressLen)

	mockWorld := worldmock.NewMockWorld()
	mockWorld.AcctMap.PutAccount(&worldmock.Account{
		Address: sender,
		Balance: big.NewInt(100),
	})
	mockWorld.AcctMap.PutAccount(&worldmock.Account{
		Address: dest,
		Balance: big.NewInt(0),
	})

	rt := &contextmock.RuntimeContextMock{
		ReadOnlyFlag:                       true,
		FixCorrectSmallIntAndGasLimitsFunc: func() bool { return true },
		FixRawHooksCopyGasLimitsFunc:       func() bool { return true },
		VMInput:                            &vmcommon.ContractCallInput{},
	}
	host := &contextmock.VMHostMock{
		RuntimeContext:           rt,
		EnableEpochsHandlerField: &worldmock.EnableEpochsHandlerStub{},
	}
	out, err := NewOutputContext(host)
	require.NoError(t, err)
	host.OutputContext = out
	bc, err := NewBlockchainContext(host, mockWorld)
	require.NoError(t, err)
	host.BlockchainContext = bc

	// Direct 0/0/empty call still allowed as no-op under ReadOnly
	err = out.Transfer(dest, sender, 0, 0, big.NewInt(0), nil, nil, vm.DirectCall)
	require.NoError(t, err)

	// Non-zero gasLocked under ReadOnly must be rejected even with 0/0/empty
	err = out.Transfer(dest, sender, 0, 1, big.NewInt(0), nil, nil, vm.DirectCall)
	require.ErrorIs(t, err, vmhost.ErrInvalidCallOnReadOnlyMode)

	// AsynchronousCall and AsynchronousCallBack or non-empty asyncData under ReadOnly must be rejected as ErrInvalidCallOnReadOnlyMode
	err = out.Transfer(dest, sender, 0, 0, big.NewInt(0), nil, nil, vm.AsynchronousCall)
	require.ErrorIs(t, err, vmhost.ErrInvalidCallOnReadOnlyMode)
	err = out.Transfer(dest, sender, 0, 0, big.NewInt(0), []byte("async"), nil, vm.DirectCall)
	require.ErrorIs(t, err, vmhost.ErrInvalidCallOnReadOnlyMode)
	err = out.Transfer(dest, sender, 0, 0, big.NewInt(0), []byte("cb"), nil, vm.AsynchronousCallBack)
	require.ErrorIs(t, err, vmhost.ErrInvalidCallOnReadOnlyMode)
	destOut, exists := out.outputState.OutputAccounts[string(dest)]
	require.True(t, !exists || len(destOut.OutputTransfers) == 0)
}
