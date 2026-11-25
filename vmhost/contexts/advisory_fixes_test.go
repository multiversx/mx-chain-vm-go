package contexts

import (
	"bytes"
	"math"
	"math/big"
	"strconv"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/data/vm"
	"github.com/multiversx/mx-chain-core-go/marshal"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/parsers"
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

func TestAsyncContext_RegisterLegacyAsyncCall_PersistGas(t *testing.T) {
	t.Parallel()

	const (
		asyncStepCost = uint64(100_000)
		persistCost   = uint64(1_000)
	)
	sender := bytes.Repeat([]byte{0x01}, vmhost.AddressLen)
	dest := bytes.Repeat([]byte{0x02}, vmhost.AddressLen)

	testCases := []struct {
		name              string
		flagOn            bool
		dataLen           int
		initialGas        uint64
		expectedErr       error
		expectedGasLeft   uint64
		expectedCallCount int
	}{
		{
			name:              "payload <= 256B has 0 persist gas (flag on)",
			flagOn:            true,
			dataLen:           int(maxFreeLegacyAsyncCallDataBytes),
			initialGas:        10_000_000,
			expectedGasLeft:   0,
			expectedCallCount: 1,
		},
		{
			name:              "payload > 256B deducts persist gas before forwarding GasLimit (flag on)",
			flagOn:            true,
			dataLen:           300,
			initialGas:        10_000_000,
			expectedGasLeft:   0,
			expectedCallCount: 1,
		},
		{
			name:              "786KB payload OOG under 600M gas cap (flag on)",
			flagOn:            true,
			dataLen:           786_432,
			initialGas:        600_000_000,
			expectedErr:       vmhost.ErrNotEnoughGas,
			expectedGasLeft:   0,
			expectedCallCount: 0,
		},
		{
			name:              "786KB payload allowed without flag (baseline bypass)",
			flagOn:            false,
			dataLen:           786_432,
			initialGas:        600_000_000,
			expectedGasLeft:   0,
			expectedCallCount: 1,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rt := &contextmock.RuntimeContextMock{
				SCAddress: sender,
				VMInput: &vmcommon.ContractCallInput{
					VMInput: vmcommon.VMInput{
						CallType:    vm.DirectCall,
						GasProvided: tc.initialGas,
					},
				},
				FixRawHooksCopyGasLimitsFunc: func() bool { return tc.flagOn },
			}
			world := worldmock.NewMockWorld()
			host := &contextmock.VMHostStub{
				RuntimeCalled: func() vmhost.RuntimeContext { return rt },
				EnableEpochsHandlerCalled: func() vmhost.EnableEpochsHandler {
					return &worldmock.EnableEpochsHandlerStub{
						IsFlagEnabledCalled: func(core.EnableEpochFlag) bool { return true },
					}
				},
				AreInSameShardCalled: func(left, right []byte) bool {
					return bytes.Equal(left, right)
				},
				IsBuiltinFunctionNameCalled: func(_ string) bool { return false },
			}
			bc, err := NewBlockchainContext(host, world)
			require.NoError(t, err)
			host.BlockchainCalled = func() vmhost.BlockchainContext { return bc }

			storageCtx, err := NewStorageContext(host, world, reservedTestPrefix)
			require.NoError(t, err)
			host.StorageCalled = func() vmhost.StorageContext { return storageCtx }

			outCtx, err := NewOutputContext(host)
			require.NoError(t, err)
			host.OutputCalled = func() vmhost.OutputContext { return outCtx }

			gasMap := config.MakeGasMapForTests()
			gasMap["BaseOperationCost"]["PersistPerByte"] = persistCost
			gasMap["BaseOpsAPICost"]["AsyncCallStep"] = asyncStepCost
			metering, err := NewMeteringContext(host, gasMap, math.MaxUint64)
			require.NoError(t, err)
			host.MeteringCalled = func() vmhost.MeteringContext { return metering }
			metering.InitStateFromContractCallInput(&rt.VMInput.VMInput)

			asyncCtx, err := NewAsyncContext(
				host,
				parsers.NewCallArgsParser(),
				func() vmcommon.ESDTTransferParser {
					p, _ := parsers.NewESDTTransferParser(worldmock.WorldMarshalizer)
					return p
				}(),
				&marshal.GogoProtoMarshalizer{},
			)
			require.NoError(t, err)
			asyncCtx.address = sender

			payload := bytes.Repeat([]byte("a"), tc.dataLen)
			err = asyncCtx.RegisterLegacyAsyncCall(dest, payload, nil)
			if tc.expectedErr != nil {
				require.ErrorIs(t, err, tc.expectedErr)
				require.Empty(t, asyncCtx.asyncCallGroups)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.expectedGasLeft, metering.GasLeft())
			group, ok := asyncCtx.GetCallGroup(vmhost.LegacyAsyncCallGroupID)
			require.True(t, ok)
			require.Len(t, group.AsyncCalls, tc.expectedCallCount)

			expectedPersist := uint64(0)
			if tc.flagOn && uint64(tc.dataLen) > maxFreeLegacyAsyncCallDataBytes {
				expectedPersist = (uint64(tc.dataLen) - maxFreeLegacyAsyncCallDataBytes) * persistCost
			}
			expectedForwardedGas := tc.initialGas - asyncStepCost - expectedPersist
			require.Equal(t, expectedForwardedGas, group.AsyncCalls[0].GasLimit)
		})
	}
}

func TestOutputContext_TransferESDT_CallDataPersistGas(t *testing.T) {
	t.Parallel()

	const (
		persistCost       = uint64(1_000)
		builtInCost       = uint64(200_000)
		largeRawArgBytes  = 393_188
		mainnetBlockLimit = uint64(600_000_000)
	)
	senderSC := append(bytes.Repeat([]byte{0x00}, 10), bytes.Repeat([]byte{0x11}, 22)...)
	destEOA := bytes.Repeat([]byte{0x22}, vmhost.AddressLen)
	destSC := append(bytes.Repeat([]byte{0x00}, 10), bytes.Repeat([]byte{0x33}, 22)...)

	testCases := []struct {
		name             string
		flagOn           bool
		sameShard        bool
		dest             []byte
		function         string
		arguments        [][]byte
		withCallInput    bool
		callType         vm.CallType
		returnAfterError bool
		initialGas       uint64
		expectedErr      error
		expectedUsed     uint64
	}{
		{
			name:         "cross-shard EOA <= 256B has 0 persist gas (flag on)",
			flagOn:       true,
			sameShard:    false,
			dest:         destEOA,
			function:     "a",
			arguments:    [][]byte{bytes.Repeat([]byte{0x00}, 100)}, // "a@" + 200 hex chars = 202B
			initialGas:   10_000_000,
			expectedUsed: builtInCost,
		},
		{
			name:         "cross-shard EOA > 256B deducts exact persist gas (flag on)",
			flagOn:       true,
			sameShard:    false,
			dest:         destEOA,
			function:     "a",
			arguments:    [][]byte{bytes.Repeat([]byte{0x00}, 200)}, // 1 + 1 + 400 = 402B -> 146*1000
			initialGas:   10_000_000,
			expectedUsed: builtInCost + (402-maxFreeESDTCallDataBytes)*persistCost,
		},
		{
			name:         "cross-shard SC > 256B deducts exact persist gas (flag on)",
			flagOn:       true,
			sameShard:    false,
			dest:         destSC,
			function:     "fn",
			arguments:    [][]byte{bytes.Repeat([]byte{0x00}, 200)}, // 2 + 1 + 400 = 403B -> 147*1000
			initialGas:   10_000_000,
			expectedUsed: builtInCost + (403-maxFreeESDTCallDataBytes)*persistCost,
		},
		{
			name:        "cross-shard EOA with 393KB raw arg OOG under 600M cap (flag on)",
			flagOn:      true,
			sameShard:   false,
			dest:        destEOA,
			function:    "a",
			arguments:   [][]byte{bytes.Repeat([]byte{0x00}, largeRawArgBytes)}, // 786,378B -> ~786.1M > 600M
			initialGas:  mainnetBlockLimit,
			expectedErr: vmhost.ErrNotEnoughGas,
		},
		{
			name:         "cross-shard EOA with 393KB raw arg allowed without flag",
			flagOn:       false,
			sameShard:    false,
			dest:         destEOA,
			function:     "a",
			arguments:    [][]byte{bytes.Repeat([]byte{0x00}, largeRawArgBytes)},
			initialGas:   mainnetBlockLimit,
			expectedUsed: builtInCost,
		},
		{
			name:          "same-shard SC > 256B has 0 persist gas (flag on)",
			flagOn:        true,
			sameShard:     true,
			dest:          destSC,
			function:      "fn",
			arguments:     [][]byte{bytes.Repeat([]byte{0x00}, 2_000)},
			withCallInput: true,
			initialGas:    10_000_000,
			expectedUsed:  builtInCost,
		},
		{
			name:         "same-shard EOA > 256B charges persist gas (flag on)",
			flagOn:       true,
			sameShard:    true,
			dest:         destEOA,
			function:     "a",
			arguments:    [][]byte{bytes.Repeat([]byte{0x00}, 200)}, // 402B
			initialGas:   10_000_000,
			expectedUsed: builtInCost + (402-maxFreeESDTCallDataBytes)*persistCost,
		},
		{
			name:             "ReturnAfterError skips persist gas",
			flagOn:           true,
			sameShard:        false,
			dest:             destEOA,
			function:         "a",
			arguments:        [][]byte{bytes.Repeat([]byte{0x00}, 2_000)},
			returnAfterError: true,
			initialGas:       10_000_000,
			expectedUsed:     builtInCost,
		},
		{
			name:         "AsynchronousCallBack skips persist gas",
			flagOn:       true,
			sameShard:    false,
			dest:         destSC,
			function:     "callBack",
			arguments:    [][]byte{bytes.Repeat([]byte{0x00}, 2_000)},
			callType:     vm.AsynchronousCallBack,
			initialGas:   10_000_000,
			expectedUsed: builtInCost,
		},
		{
			name:         "empty function and arguments charges 0 persist gas (no double charge with NFT metadata)",
			flagOn:       true,
			sameShard:    false,
			dest:         destEOA,
			function:     "",
			arguments:    nil,
			initialGas:   10_000_000,
			expectedUsed: builtInCost,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			metering := &contextmock.MeteringContextMock{
				GasCost: &config.GasCost{
					BaseOperationCost: config.BaseOperationCost{PersistPerByte: persistCost},
				},
				GasLeftMock: tc.initialGas,
			}
			rt := &contextmock.RuntimeContextMock{
				SCAddress:                    senderSC,
				VMInput:                      &vmcommon.ContractCallInput{VMInput: vmcommon.VMInput{CallerAddr: bytes.Repeat([]byte{0x99}, vmhost.AddressLen)}},
				FixRawHooksCopyGasLimitsFunc: func() bool { return tc.flagOn },
			}
			world := worldmock.NewMockWorld()
			host := &contextmock.VMHostStub{
				RuntimeCalled:  func() vmhost.RuntimeContext { return rt },
				MeteringCalled: func() vmhost.MeteringContext { return metering },
				AreInSameShardCalled: func(_, _ []byte) bool {
					return tc.sameShard
				},
				ExecuteESDTTransferCalled: func(_ *vmhost.ESDTTransfersArgs, _ vm.CallType) (*vmcommon.VMOutput, uint64, error) {
					errUse := metering.UseGasBounded(builtInCost)
					if errUse != nil {
						return nil, tc.initialGas, errUse
					}
					return &vmcommon.VMOutput{ReturnCode: vmcommon.Ok}, builtInCost, nil
				},
			}
			bc, err := NewBlockchainContext(host, world)
			require.NoError(t, err)
			host.BlockchainCalled = func() vmhost.BlockchainContext { return bc }

			out, err := NewOutputContext(host)
			require.NoError(t, err)
			host.OutputCalled = func() vmhost.OutputContext { return out }

			callType := tc.callType
			var callInput *vmcommon.ContractCallInput
			if tc.withCallInput || callType == vm.AsynchronousCallBack {
				callInput = &vmcommon.ContractCallInput{
					VMInput: vmcommon.VMInput{
						CallType:    callType,
						GasProvided: builtInCost,
						Arguments:   tc.arguments,
					},
					Function:      tc.function,
					RecipientAddr: tc.dest,
				}
			}

			transfersArgs := &vmhost.ESDTTransfersArgs{
				Destination:      tc.dest,
				OriginalCaller:   senderSC,
				Sender:           senderSC,
				SenderForExec:    senderSC,
				Function:         tc.function,
				Arguments:        tc.arguments,
				ReturnAfterError: tc.returnAfterError,
				Transfers: []*vmcommon.ESDTTransfer{
					{ESDTTokenName: []byte("TOK-abcdef"), ESDTValue: big.NewInt(1)},
				},
			}

			_, err = out.TransferESDT(transfersArgs, callInput)
			if tc.expectedErr != nil {
				require.ErrorIs(t, err, tc.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.expectedUsed, tc.initialGas-metering.GasLeft())
		})
	}
}
