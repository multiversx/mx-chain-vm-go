package hostCoretest

import (
	"bytes"
	"math/big"
	"strconv"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/builtInFunctions"
	"github.com/multiversx/mx-chain-vm-go/config"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
	"github.com/stretchr/testify/require"
)

func setFixRawHooksFlag(host vmhost.VMHost, enabled bool) {
	enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
	enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
		if flag == vmhost.VMHardeningV1Flag {
			return enabled
		}
		return true
	}
}

func TestHost_IsBuiltinFunctionCall_MalformedPrefix(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			world := worldmock.NewMockWorld()
			err := world.InitBuiltinFunctions(config.MakeGasMapForTests())
			require.NoError(t, err)

			host := testcommon.NewTestHostBuilder(t).
				WithBlockchainHook(world).
				WithBuiltinFunctions().
				Build()
			defer host.Reset()

			setFixRawHooksFlag(host, flagEnabled)

			// Malformed odd-length hex argument after built-in prefix
			malformed := []byte(core.BuiltInFunctionESDTTransfer + "@zz")
			// Bare built-in name with 0 arguments
			bare := []byte(core.BuiltInFunctionESDTTransfer)

			if flagEnabled {
				require.True(t, host.IsBuiltinFunctionCall(malformed))
				require.True(t, host.IsBuiltinFunctionCall(bare))
			} else {
				require.False(t, host.IsBuiltinFunctionCall(malformed))
			}
			require.False(t, host.IsBuiltinFunctionCall([]byte("regularEndpoint@01")))
		})
	}
}

func TestHost_TransferExecuteAndCallbacklessAsync_PersistGas(t *testing.T) {
	t.Parallel()

	payload := bytes.Repeat([]byte{0xAA}, 1000)

	t.Run("TransferValueExecute_ChargesPersistPerByte", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var gasUsed uint64
				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("doTransfer", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									gasBefore := host.Metering().GasLeft()
									res := vmhooks.TransferValueExecuteWithTypedArgs(
										host,
										testcommon.UserAddress,
										big.NewInt(0),
										10_000,
										payload,
										nil,
									)
									require.Zero(t, res)
									gasUsed = gasBefore - host.Metering().GasLeft()
									return parentInstance
								})
								parentInstance.AddMockMethod("onSuccess", func() *contextmock.InstanceMock {
									return parentInstance
								})
								parentInstance.AddMockMethod("onError", func() *contextmock.InstanceMock {
									return parentInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("doTransfer").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 1
						host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 50
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					})
				require.NoError(t, err)

				expectedPersistGas := uint64(len(payload)) * 50
				if flagEnabled {
					require.GreaterOrEqual(t, gasUsed, expectedPersistGas)
				} else {
					require.Less(t, gasUsed, expectedPersistGas)
				}
			})
		}
	})

	t.Run("CallbacklessCreateAsyncCall_ChargesPersistPerByte", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var gasUsed uint64
				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("doFireAndForget", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									gasBefore := host.Metering().GasLeft()
									res := vmhooks.CreateAsyncCallWithTypedArgs(
										host,
										testcommon.UserAddress,
										big.NewInt(0).Bytes(),
										payload,
										nil,
										nil,
										50_000,
										0,
										nil,
									)
									require.Zero(t, res)
									gasUsed = gasBefore - host.Metering().GasLeft()
									return parentInstance
								})
								parentInstance.AddMockMethod("onSuccess", func() *contextmock.InstanceMock {
									return parentInstance
								})
								parentInstance.AddMockMethod("onError", func() *contextmock.InstanceMock {
									return parentInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("doFireAndForget").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 1
						host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 50
						host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 100
						host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 1000
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					})
				require.NoError(t, err)

				expectedMinWithPersist := uint64(50_000) + uint64(len(payload))*50
				if flagEnabled {
					require.GreaterOrEqual(t, gasUsed, expectedMinWithPersist)
				} else {
					require.Less(t, gasUsed, expectedMinWithPersist)
				}
			})
		}
	})
}

func TestHost_Deploy_InitializesAsyncCallIDWhenTxHashEmpty(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			world := worldmock.NewMockWorld()
			caller := bytes.Repeat([]byte{0x01}, vmhost.AddressLen)
			world.AcctMap.PutAccount(&worldmock.Account{
				Address: caller,
				Nonce:   1,
				Balance: big.NewInt(1_000_000),
			})

			host := testcommon.NewTestHostBuilder(t).
				WithBlockchainHook(world).
				Build()
			defer host.Reset()

			setFixRawHooksFlag(host, flagEnabled)

			createInput := &vmcommon.ContractCreateInput{
				VMInput: vmcommon.VMInput{
					CallerAddr:         caller,
					OriginalCallerAddr: caller,
					CallValue:          big.NewInt(0),
					GasProvided:        1_000_000,
					CurrentTxHash:      nil, // empty tx hash (e.g., scenario / test deploy)
				},
				ContractCode:         testcommon.GetTestSCCode("init-correct", "../../"),
				ContractCodeMetadata: []byte{1, 0},
			}

			vmOutput, err := host.RunSmartContractCreate(createInput)
			require.NoError(t, err)
			require.Equal(t, vmcommon.Ok, vmOutput.ReturnCode)

			callID1 := bytes.Clone(host.Async().GetCallID())
			if flagEnabled {
				require.Len(t, callID1, 32)
			} else {
				require.Empty(t, callID1)
			}

			var deployedAddr []byte
			for _, outAcc := range vmOutput.OutputAccounts {
				if len(outAcc.Code) > 0 {
					deployedAddr = bytes.Clone(outAcc.Address)
					world.AcctMap.PutAccount(&worldmock.Account{
						Address:         bytes.Clone(outAcc.Address),
						Code:            bytes.Clone(outAcc.Code),
						CodeMetadata:    bytes.Clone(outAcc.CodeMetadata),
						OwnerAddress:    bytes.Clone(caller),
						IsSmartContract: true,
						Nonce:           1,
						Balance:         big.NewInt(0),
						Storage:         make(map[string][]byte),
					})
					break
				}
			}
			require.NotEmpty(t, deployedAddr)

			// Second deploy with empty CurrentTxHash and higher caller nonce must produce a distinct CallID
			world.AcctMap.GetAccount(caller).Nonce = 2
			createInput2 := &vmcommon.ContractCreateInput{
				VMInput: vmcommon.VMInput{
					CallerAddr:         caller,
					OriginalCallerAddr: caller,
					CallValue:          big.NewInt(0),
					GasProvided:        1_000_000,
					CurrentTxHash:      nil,
				},
				ContractCode:         testcommon.GetTestSCCode("init-correct", "../../"),
				ContractCodeMetadata: []byte{1, 0},
			}
			vmOutput2, err := host.RunSmartContractCreate(createInput2)
			require.NoError(t, err)
			require.Equal(t, vmcommon.Ok, vmOutput2.ReturnCode)
			callID2 := bytes.Clone(host.Async().GetCallID())
			if flagEnabled {
				require.Len(t, callID2, 32)
				require.NotEqual(t, callID1, callID2)
			} else {
				require.Empty(t, callID2)
			}

			// Upgrade with empty CurrentTxHash must also initialize a non-empty CallID
			upgradeInput := &vmcommon.ContractCallInput{
				VMInput: vmcommon.VMInput{
					CallerAddr:         caller,
					OriginalCallerAddr: caller,
					CallValue:          big.NewInt(0),
					GasProvided:        1_000_000,
					CurrentTxHash:      nil,
					Arguments:          [][]byte{testcommon.GetTestSCCode("init-correct", "../../"), {1, 0}},
				},
				RecipientAddr: deployedAddr,
				Function:      vmhost.UpgradeFunctionName,
			}
			upgradeOutput, err := host.RunSmartContractCall(upgradeInput)
			require.NoError(t, err)
			require.Equal(t, vmcommon.Ok, upgradeOutput.ReturnCode)
			callIDUpgrade := bytes.Clone(host.Async().GetCallID())
			if flagEnabled {
				require.Len(t, callIDUpgrade, 32)
			} else {
				require.Empty(t, callIDUpgrade)
			}
		})
	}
}

func TestHost_ExecuteSyncCallback_SurvivesOversizedCalleeReturnData(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			callbackInvoked := false
			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								res := vmhooks.CreateAsyncCallWithTypedArgs(
									host,
									testcommon.ChildAddress,
									big.NewInt(0).Bytes(),
									[]byte("bloatedReturn"),
									[]byte("onSuccess"),
									[]byte("onError"),
									100_000,
									20_000,
									nil,
								)
								require.Zero(t, res)
								return parentInstance
							})
							parentInstance.AddMockMethod("onSuccess", func() *contextmock.InstanceMock {
								callbackInvoked = true
								return parentInstance
							})
							parentInstance.AddMockMethod("onError", func() *contextmock.InstanceMock {
								callbackInvoked = true
								parentInstance.Host.Output().Finish([]byte("handledOOG"))
								return parentInstance
							})
						}),
					testcommon.CreateMockContract(testcommon.ChildAddress).
						WithBalance(0).
						WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
							childInstance.AddMockMethod("bloatedReturn", func() *contextmock.InstanceMock {
								// Push huge ReturnData directly so child succeeds with small GasRemaining,
								// causing createCallbackInput's DataCopyPerByte charge to exceed GasRemaining+GasLocked.
								childInstance.Host.Output().Finish(bytes.Repeat([]byte{0x55}, 50_000))
								return childInstance
							})
						}),
				).
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(500_000).
					WithFunction("callChild").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					setFixRawHooksFlag(host, flagEnabled)
					host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 10
					host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 1
					host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 100
					host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 1000
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
					if flagEnabled {
						verify.Ok()
						require.True(t, callbackInvoked)
						require.NotEmpty(t, verify.VmOutput.ReturnData)
						require.Equal(t, []byte("handledOOG"), verify.VmOutput.ReturnData[len(verify.VmOutput.ReturnData)-1])
					} else {
						verify.ExecutionFailed()
						require.False(t, callbackInvoked)
					}
				})
			require.NoError(t, err)
		})
	}
}

func TestHost_CallbackAsyncCall_PersistAndPreMemLoadGas(t *testing.T) {
	t.Parallel()

	payload := bytes.Repeat([]byte{0xBB}, 1000)

	t.Run("CreateAsyncCallWithCallback_ChargesPersistPerByte", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var gasUsed uint64
				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("createWithCallbacks", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									gasBefore := host.Metering().GasLeft()
									res := vmhooks.CreateAsyncCallWithTypedArgs(
										host,
										testcommon.UserAddress,
										big.NewInt(0).Bytes(),
										payload,
										[]byte("onSuccess"),
										[]byte("onError"),
										50_000,
										10_000,
										[]byte("closure"),
									)
									require.Zero(t, res)
									gasUsed = gasBefore - host.Metering().GasLeft()
									return parentInstance
								})
								parentInstance.AddMockMethod("onSuccess", func() *contextmock.InstanceMock {
									return parentInstance
								})
								parentInstance.AddMockMethod("onError", func() *contextmock.InstanceMock {
									return parentInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("createWithCallbacks").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 1
						host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 50
						host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 100
						host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 1000
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					})
				require.NoError(t, err)

				// PersistPerByte = 50 * 1000 bytes + 50 * 7 closure + DataCopyPerByte * (9 + 7) + gasLimit(50_000) + gasLocked(10_000) + CreateAsyncCall(100)
				expectedMinWithPersist := uint64(60_100) + uint64(len(payload))*50 + uint64(len("closure"))*50 + uint64(len("onSuccess")+len("onError"))
				if flagEnabled {
					require.GreaterOrEqual(t, gasUsed, expectedMinWithPersist)
				} else {
					require.Less(t, gasUsed, uint64(60_100)+uint64(len(payload))*50)
				}
			})
		}
	})

	t.Run("ManagedCreateAsyncCall_ChargesPersistPerByte", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var gasUsed uint64
				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("managedAsync", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									hooks := vmhooks.NewVMHooksImpl(host)
									require.NoError(t, hooks.MemStore(0, []byte("onSuccess")))
									require.NoError(t, hooks.MemStore(32, []byte("onError")))

									mt := host.ManagedTypes()
									destHandle := mt.NewManagedBufferFromBytes(testcommon.UserAddress)
									valHandle := mt.NewBigIntFromInt64(0)
									funcHandle := mt.NewManagedBufferFromBytes(payload)
									argsHandle := mt.NewManagedBuffer()
									closureHandle := mt.NewManagedBufferFromBytes([]byte("closure"))

									gasBefore := host.Metering().GasLeft()
									res := hooks.ManagedCreateAsyncCall(
										destHandle,
										valHandle,
										funcHandle,
										argsHandle,
										0, 9,
										32, 7,
										50_000,
										10_000,
										closureHandle,
									)
									require.Zero(t, res, "runtime errors: %v", host.Runtime().GetAllErrors())
									gasUsed = gasBefore - host.Metering().GasLeft()
									return parentInstance
								})
								parentInstance.AddMockMethod("onSuccess", func() *contextmock.InstanceMock {
									return parentInstance
								})
								parentInstance.AddMockMethod("onError", func() *contextmock.InstanceMock {
									return parentInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("managedAsync").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 1
						host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 50
						host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 100
						host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 1000
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					})
				require.NoError(t, err)

				expectedMinPersist := uint64(60_100) + uint64(len(payload))*50
				if flagEnabled {
					require.GreaterOrEqual(t, gasUsed, expectedMinPersist)
				} else {
					require.Less(t, gasUsed, expectedMinPersist)
				}
			})
		}
	})

	t.Run("SetAsyncContextCallback_PreMemLoadOOG", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var hookResult int32
				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("setCallback", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									hooks := vmhooks.NewVMHooksImpl(host)
									require.NoError(t, hooks.MemStore(0, []byte("onCallback")))
									hookResult = hooks.SetAsyncContextCallback(0, 10, 100, 2000, 1000)
									return parentInstance
								})
								parentInstance.AddMockMethod("onCallback", func() *contextmock.InstanceMock {
									return parentInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(10_000).
						WithFunction("setCallback").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 1
						host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 50
						host.Metering().GasSchedule().BaseOpsAPICost.SetAsyncContextCallback = 100
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
						require.Equal(t, int32(1), hookResult)
						if flagEnabled {
							verify.OutOfGas()
						} else {
							verify.ExecutionFailed()
						}
					})
				require.NoError(t, err)
			})
		}
	})
}

func TestHost_AsyncLocal_PushStateCheckedOOG(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			childExecuted := false
			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("parentCall", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								res := vmhooks.CreateAsyncCallWithTypedArgs(
									host,
									testcommon.ChildAddress,
									big.NewInt(0).Bytes(),
									[]byte("childMethod"),
									nil,
									nil,
									500,
									0,
									nil,
								)
								require.Zero(t, res)
								// Push > 64 ReturnData items after scheduling so PushStateChecked charges header copy gas at executeAsyncLocalCall.
								for i := 0; i < 80; i++ {
									host.Output().Finish([]byte{0x01, 0x02, 0x03})
								}
								// Ensure remaining gas before async dispatch is positive (< extraHeaders*DataCopyPerByte = 16*24*100 = 38400).
								remaining := host.Metering().GasLeft()
								if remaining > 1_000 {
									_ = host.Metering().UseGasBounded(remaining - 1_000)
								}
								return parentInstance
							})
						}),
					testcommon.CreateMockContract(testcommon.ChildAddress).
						WithBalance(0).
						WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
							childInstance.AddMockMethod("childMethod", func() *contextmock.InstanceMock {
								childExecuted = true
								return childInstance
							})
						}),
				).
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(100_000).
					WithFunction("parentCall").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					setFixRawHooksFlag(host, flagEnabled)
					host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 100
					host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 1
					host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 10
					host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallStep = 10
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
					if flagEnabled {
						verify.OutOfGas()
						require.False(t, childExecuted)
					} else {
						verify.Ok()
						require.True(t, childExecuted)
					}
				})
			require.NoError(t, err)
		})
	}
}

func buildMinimalWasmModuleWithExports(exports ...string) []byte {
	encodeSection := func(id byte, payload []byte) []byte {
		sec := []byte{id}
		var uleb []byte
		v := uint32(len(payload))
		for {
			b := byte(v & 0x7F)
			v >>= 7
			if v != 0 {
				b |= 0x80
			}
			uleb = append(uleb, b)
			if v == 0 {
				break
			}
		}
		sec = append(sec, uleb...)
		sec = append(sec, payload...)
		return sec
	}

	mod := []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}
	// Type section: 1 func type () -> ()
	mod = append(mod, encodeSection(0x01, []byte{0x01, 0x60, 0x00, 0x00})...)

	// Function section: N funcs of type 0
	funcSec := []byte{byte(len(exports))}
	for range exports {
		funcSec = append(funcSec, 0x00)
	}
	mod = append(mod, encodeSection(0x03, funcSec)...)

	// Memory section: 1 memory min=1 max=1
	mod = append(mod, encodeSection(0x05, []byte{0x01, 0x01, 0x01, 0x01})...)

	// Export section: N exported funcs + "memory"
	exportSec := []byte{byte(len(exports) + 1)}
	for i, name := range exports {
		exportSec = append(exportSec, byte(len(name)))
		exportSec = append(exportSec, []byte(name)...)
		exportSec = append(exportSec, 0x00, byte(i))
	}
	memName := "memory"
	exportSec = append(exportSec, byte(len(memName)))
	exportSec = append(exportSec, []byte(memName)...)
	exportSec = append(exportSec, 0x02, 0x00)
	mod = append(mod, encodeSection(0x07, exportSec)...)

	// Code section: N empty bodies
	codeSec := []byte{byte(len(exports))}
	for range exports {
		codeSec = append(codeSec, 0x02, 0x00, 0x0B)
	}
	mod = append(mod, encodeSection(0x0A, codeSec)...)

	return mod
}

func TestHost_VM08_ESDTBurnDeployAndNestedTransferValueIsolation(t *testing.T) {
	t.Parallel()

	t.Run("Deploy_RejectsInactiveReservedESDTBurnExport", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				enableEpochs := &worldmock.EnableEpochsHandlerStub{
					IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
						if flag == builtInFunctions.GlobalMintBurnFlag {
							return false
						}
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					},
				}
				world := worldmock.NewMockWorld()
				world.EnableEpochsHandler = enableEpochs
				caller := bytes.Repeat([]byte{0x02}, vmhost.AddressLen)
				world.AcctMap.PutAccount(&worldmock.Account{
					Address: caller,
					Nonce:   1,
					Balance: big.NewInt(1_000_000),
				})

				host := testcommon.NewTestHostBuilder(t).
					WithBlockchainHook(world).
					WithBuiltinFunctions().
					WithEnableEpochsHandler(enableEpochs).
					Build()
				defer host.Reset()

				esdtBurnFunc, err := world.BuiltinFuncs.Container.Get(core.BuiltInFunctionESDTBurn)
				require.NoError(t, err)
				require.False(t, esdtBurnFunc.IsActive())

				wasmWithESDTBurn := buildMinimalWasmModuleWithExports("init", core.BuiltInFunctionESDTBurn)
				vmOutput, err := host.RunSmartContractCreate(&vmcommon.ContractCreateInput{
					VMInput: vmcommon.VMInput{
						CallerAddr:         caller,
						OriginalCallerAddr: caller,
						CallValue:          big.NewInt(0),
						GasProvided:        1_000_000,
					},
					ContractCode:         wasmWithESDTBurn,
					ContractCodeMetadata: []byte{1, 0},
				})
				require.NoError(t, err)
				if flagEnabled {
					require.Equal(t, vmcommon.ContractInvalid, vmOutput.ReturnCode)
				} else {
					require.Equal(t, vmcommon.Ok, vmOutput.ReturnCode)
				}
			})
		}
	})

	t.Run("NestedTransferValueExecute_MalformedESDTCallIsolatedWithoutOutputVerifierAbort", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var transferRes int32
				_, vmOutput, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("outerCall", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									// Sync call child; even if child fails on malformed ESDT call, parent survives cleanly.
									_ = vmhooks.ExecuteOnDestContextWithTypedArgs(
										host,
										100_000,
										big.NewInt(0),
										[]byte("innerBadTransfer"),
										testcommon.ChildAddress,
										nil,
										false,
									)
									host.Output().Finish([]byte("parentRecovered"))
									return parentInstance
								})
							}),
						testcommon.CreateMockContract(testcommon.ChildAddress).
							WithBalance(10_000).
							WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
								childInstance.AddMockMethod("innerBadTransfer", func() *contextmock.InstanceMock {
									transferRes = vmhooks.TransferValueExecuteWithTypedArgs(
										childInstance.Host,
										testcommon.UserAddress,
										big.NewInt(10),
										10_000,
										[]byte(core.BuiltInFunctionESDTTransfer+"@zz"),
										nil,
									)
									return childInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(1_000_000).
						WithFunction("outerCall").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setupErr := world.InitBuiltinFunctions(host.GetGasScheduleMap())
						require.NoError(t, setupErr)
						host.SetBuiltInFunctionsContainer(world.BuiltinFuncs.Container)
						enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
						enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
							if flag == vmhost.VMHardeningV1Flag {
								return flagEnabled
							}
							return true
						}
						enableEpochsHandler.GetActivationEpochCalled = func(flag core.EnableEpochFlag) uint32 {
							if flag == vmhost.CheckBuiltInCallOnTransferValueAndFailExecutionFlag {
								return 999_999
							}
							return 0
						}
					}).
					RunTest(nil, true, testcommon.RunTest)
				if flagEnabled {
					require.NoError(t, err)
					require.NotNil(t, vmOutput)
					require.Equal(t, vmcommon.Ok, vmOutput.ReturnCode)
					require.Equal(t, [][]byte{[]byte("parentRecovered")}, vmOutput.ReturnData)
					require.Equal(t, int32(1), transferRes)
				} else {
					require.Error(t, err)
					require.Contains(t, err.Error(), "malformed ESDT transfer data")
					require.Zero(t, transferRes)
				}
			})
		}
	})
}

func TestHost_VM10_LocalAsyncBackTransfersAndGasLocked(t *testing.T) {
	t.Parallel()

	t.Run("LocalAsyncCallback_IsolatesPriorSyncAndCallbacklessBackTransfers", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var callbackSeenTotal *big.Int
				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("runFlow", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									// 1. Sync call leaves an unread back-transfer (500).
									res := vmhooks.ExecuteOnDestContextWithTypedArgs(
										host,
										100_000,
										big.NewInt(0),
										[]byte("sendBack500"),
										testcommon.ChildAddress,
										nil,
										true,
									)
									require.Zero(t, res)

									// 2. Callbackless local async call leaves another unread back-transfer (300).
									res = vmhooks.CreateAsyncCallWithTypedArgs(
										host,
										testcommon.ChildAddress,
										big.NewInt(0).Bytes(),
										[]byte("sendBack300"),
										nil,
										nil,
										100_000,
										0,
										nil,
									)
									require.Zero(t, res)

									// 3. Local async call with callback where target returns 77.
									res = vmhooks.CreateAsyncCallWithTypedArgs(
										host,
										testcommon.NephewAddress,
										big.NewInt(0).Bytes(),
										[]byte("sendBack77"),
										[]byte("onSuccess"),
										[]byte("onError"),
										100_000,
										50_000,
										nil,
									)
									require.Zero(t, res)
									return parentInstance
								})
								parentInstance.AddMockMethod("onSuccess", func() *contextmock.InstanceMock {
									_, totalValue := parentInstance.Host.ManagedTypes().GetBackTransfers()
									callbackSeenTotal = big.NewInt(0).Set(totalValue)
									parentInstance.Host.Output().Finish(callbackSeenTotal.Bytes())
									return parentInstance
								})
								parentInstance.AddMockMethod("onError", func() *contextmock.InstanceMock {
									return parentInstance
								})
							}),
						testcommon.CreateMockContract(testcommon.ChildAddress).
							WithBalance(100_000).
							WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
								childInstance.AddMockMethod("sendBack500", func() *contextmock.InstanceMock {
									res := vmhooks.TransferValueExecuteWithTypedArgs(
										childInstance.Host,
										testcommon.ParentAddress,
										big.NewInt(500),
										0,
										nil,
										nil,
									)
									require.Zero(t, res)
									return childInstance
								})
								childInstance.AddMockMethod("sendBack300", func() *contextmock.InstanceMock {
									res := vmhooks.TransferValueExecuteWithTypedArgs(
										childInstance.Host,
										testcommon.ParentAddress,
										big.NewInt(300),
										0,
										nil,
										nil,
									)
									require.Zero(t, res)
									return childInstance
								})
							}),
						testcommon.CreateMockContract(testcommon.NephewAddress).
							WithBalance(100_000).
							WithMethods(func(nephewInstance *contextmock.InstanceMock, config interface{}) {
								nephewInstance.AddMockMethod("sendBack77", func() *contextmock.InstanceMock {
									res := vmhooks.TransferValueExecuteWithTypedArgs(
										nephewInstance.Host,
										testcommon.ParentAddress,
										big.NewInt(77),
										0,
										nil,
										nil,
									)
									require.Zero(t, res)
									return nephewInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("runFlow").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
						verify.Ok()
						require.NotNil(t, callbackSeenTotal)
						if flagEnabled {
							require.Equal(t, big.NewInt(77), callbackSeenTotal)
						} else {
							require.Equal(t, big.NewInt(500+300+77), callbackSeenTotal)
						}
					})
				require.NoError(t, err)
			})
		}
	})

	t.Run("ExecuteSyncCallback_EmptyErrorCallbackAndSecondOOG_RestoreGasLocked", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			errorCb   []byte
			gasLocked int64
		}{
			{
				name:      "SuccessCallbackSet_ErrorCallbackEmpty",
				errorCb:   nil,
				gasLocked: 20_000,
			},
			{
				name:      "SecondCreateCallbackInputOOG_SmallGasLocked",
				errorCb:   []byte("onError"),
				gasLocked: 50,
			},
		} {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				for _, flagEnabled := range []bool{false, true} {
					flagEnabled := flagEnabled
					t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
						var errorCbCalled bool
						_, err := testcommon.BuildMockInstanceCallTest(t).
							WithContracts(
								testcommon.CreateMockContract(testcommon.ParentAddress).
									WithBalance(100_000_000).
									WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
										parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
											res := vmhooks.CreateAsyncCallWithTypedArgs(
												parentInstance.Host,
												testcommon.ChildAddress,
												big.NewInt(0).Bytes(),
												[]byte("bloatedReturn"),
												[]byte("onSuccess"),
												tc.errorCb,
												100_000,
												tc.gasLocked,
												nil,
											)
											require.Zero(t, res)
											return parentInstance
										})
										parentInstance.AddMockMethod("onSuccess", func() *contextmock.InstanceMock {
											return parentInstance
										})
										parentInstance.AddMockMethod("onError", func() *contextmock.InstanceMock {
											errorCbCalled = true
											return parentInstance
										})
									}),
								testcommon.CreateMockContract(testcommon.ChildAddress).
									WithBalance(0).
									WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
										childInstance.AddMockMethod("bloatedReturn", func() *contextmock.InstanceMock {
											childInstance.Host.Output().Finish(bytes.Repeat([]byte{0x55}, 50_000))
											return childInstance
										})
									}),
							).
							WithInput(testcommon.CreateTestContractCallInputBuilder().
								WithRecipientAddr(testcommon.ParentAddress).
								WithGasProvided(500_000).
								WithFunction("callChild").
								Build()).
							WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
								setFixRawHooksFlag(host, flagEnabled)
								host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 10
								host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 1
								host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 100
								host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 0
							}).
							AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
								require.False(t, errorCbCalled)
								if flagEnabled {
									verify.Ok()
									// GasLocked must be restored cleanly rather than drained on second OOG / missing ErrorCallback.
									require.GreaterOrEqual(t, verify.VmOutput.GasRemaining, uint64(tc.gasLocked))
								} else {
									verify.ExecutionFailed()
								}
							})
						require.NoError(t, err)
					})
				}
			})
		}
	})
}

func TestHost_CrossShardESDTLegacyAsync_PersistGas(t *testing.T) {
	t.Parallel()

	const (
		gasProvided     = uint64(10_000_000)
		persistPerByte  = uint64(1_000)
		dataCopyPerByte = uint64(50)
		payloadBytes    = 10_000
	)

	setupCrossShardHost := func(host vmhost.VMHost, world *worldmock.MockWorld, flagEnabled bool) {
		world.SelfShardID = 1
		if world.AcctMap.GetAccount(testcommon.UserAddress) == nil {
			world.AcctMap.CreateAccount(testcommon.UserAddress, world)
		}
		world.AcctMap.GetAccount(testcommon.UserAddress).ShardID = 0

		err := world.InitBuiltinFunctions(host.GetGasScheduleMap())
		require.NoError(t, err)
		host.SetBuiltInFunctionsContainer(world.BuiltinFuncs.Container)
		setFixRawHooksFlag(host, flagEnabled)

		gasSchedule := host.Metering().GasSchedule()
		gasSchedule.BaseOperationCost.PersistPerByte = persistPerByte
		gasSchedule.BaseOperationCost.DataCopyPerByte = dataCopyPerByte
		gasSchedule.BaseOpsAPICost.AsyncCallStep = 10_000
		gasSchedule.BaseOpsAPICost.AsyncCallbackGasLock = 10_000
		gasSchedule.BaseOpsAPICost.CreateContract = 10_000
		gasSchedule.BaseOpsAPICost.TransferValue = 10_000
	}

	runSubtest := func(t *testing.T, flagEnabled bool, contracts []testcommon.MockTestSmartContract, methodName string, extraSetup func(vmhost.VMHost, *worldmock.MockWorld)) {
		t.Helper()
		_, err := testcommon.BuildMockInstanceCallTest(t).
			WithContracts(contracts...).
			WithInput(testcommon.CreateTestContractCallInputBuilder().
				WithRecipientAddr(testcommon.ParentAddress).
				WithGasProvided(gasProvided).
				WithFunction(methodName).
				Build()).
			WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
				setupCrossShardHost(host, world, flagEnabled)
				if extraSetup != nil {
					extraSetup(host, world)
				}
			}).
			AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
				if flagEnabled {
					verify.OutOfGas()
				} else {
					verify.Ok()
				}
			})
		require.NoError(t, err)
	}

	t.Run("Bypass1_CrossShardTransferESDTExecute_LargeArg", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				contracts := []testcommon.MockTestSmartContract{
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithShardID(1).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, _ interface{}) {
							parentInstance.AddMockMethod("callTransferESDT", func() *contextmock.InstanceMock {
								transfers := []*vmcommon.ESDTTransfer{
									{ESDTTokenName: testcommon.ESDTTestTokenName, ESDTValue: big.NewInt(1)},
								}
								_ = vmhooks.TransferESDTNFTExecuteWithTypedArgs(
									parentInstance.Host,
									testcommon.UserAddress,
									transfers,
									0,
									[]byte("a"),
									[][]byte{bytes.Repeat([]byte{0xAA}, payloadBytes)},
								)
								return parentInstance
							})
						}),
				}
				runSubtest(t, flagEnabled, contracts, "callTransferESDT", func(_ vmhost.VMHost, world *worldmock.MockWorld) {
					parentAccount := world.AcctMap.GetAccount(testcommon.ParentAddress)
					err := parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, 1_000)
					require.NoError(t, err)
				})
			})
		}
	})

	t.Run("Bypass2_CrossShardUpgradeFromSourceContract_LargeCode", func(t *testing.T) {
		sourceAddr := testcommon.MakeTestSCAddressWithDefaultVM("sourceSC")
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				contracts := []testcommon.MockTestSmartContract{
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithShardID(1).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, _ interface{}) {
							parentInstance.AddMockMethod("callUpgradeFromSource", func() *contextmock.InstanceMock {
								vmhooks.UpgradeFromSourceContractWithTypedArgs(
									parentInstance.Host,
									sourceAddr,
									testcommon.ChildAddress,
									big.NewInt(0).Bytes(),
									nil,
									100_000,
									[]byte{1, 0},
								)
								return parentInstance
							})
						}),
					testcommon.CreateMockContract(sourceAddr).
						WithShardID(1).
						WithMethods(),
					testcommon.CreateMockContract(testcommon.ChildAddress).
						WithShardID(0).
						WithMethods(),
				}
				runSubtest(t, flagEnabled, contracts, "callUpgradeFromSource", func(_ vmhost.VMHost, world *worldmock.MockWorld) {
					world.AcctMap.GetAccount(sourceAddr).Code = bytes.Repeat([]byte{0xAA}, payloadBytes)
				})
			})
		}
	})

	t.Run("Bypass2_CrossShardManagedDeleteContract_LargeArg", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				contracts := []testcommon.MockTestSmartContract{
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithShardID(1).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, _ interface{}) {
							parentInstance.AddMockMethod("callManagedDelete", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								mt := host.ManagedTypes()
								destHandle := mt.NewManagedBufferFromBytes(testcommon.ChildAddress)
								argsHandle := mt.NewManagedBuffer()
								require.NoError(t, mt.WriteManagedVecOfManagedBuffers(
									[][]byte{bytes.Repeat([]byte{0xBB}, payloadBytes)},
									argsHandle,
								))
								vmhooks.ManagedDeleteContractWithHost(host, destHandle, 100_000, argsHandle)
								return parentInstance
							})
						}),
					testcommon.CreateMockContract(testcommon.ChildAddress).
						WithShardID(0).
						WithMethods(),
				}
				runSubtest(t, flagEnabled, contracts, "callManagedDelete", nil)
			})
		}
	})

	t.Run("Bypass2_CrossShardManagedAsyncCall_LargeArg", func(t *testing.T) {
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				contracts := []testcommon.MockTestSmartContract{
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithShardID(1).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, _ interface{}) {
							parentInstance.AddMockMethod("callManagedAsync", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								mt := host.ManagedTypes()
								destHandle := mt.NewManagedBufferFromBytes(testcommon.UserAddress)
								valHandle := mt.NewBigIntFromInt64(0)
								funcHandle := mt.NewManagedBufferFromBytes([]byte("a"))
								argsHandle := mt.NewManagedBuffer()
								require.NoError(t, mt.WriteManagedVecOfManagedBuffers(
									[][]byte{bytes.Repeat([]byte{0xCC}, payloadBytes)},
									argsHandle,
								))
								hooks.ManagedAsyncCall(destHandle, valHandle, funcHandle, argsHandle)
								return parentInstance
							})
						}),
				}
				runSubtest(t, flagEnabled, contracts, "callManagedAsync", nil)
			})
		}
	})
}
