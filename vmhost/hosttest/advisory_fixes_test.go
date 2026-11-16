package hostCoretest

import (
	"bytes"
	"math/big"
	"strconv"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/config"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	test "github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
	"github.com/stretchr/testify/require"
)

func setFixRawHooksFlag(host vmhost.VMHost, enabled bool) {
	enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
	enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
		if flag == vmhost.FixRawHooksCopyGasLimitsFlag {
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

			host := test.NewTestHostBuilder(t).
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
				_, err := test.BuildMockInstanceCallTest(t).
					WithContracts(
						test.CreateMockContract(test.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("doTransfer", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									gasBefore := host.Metering().GasLeft()
									res := vmhooks.TransferValueExecuteWithTypedArgs(
										host,
										test.UserAddress,
										big.NewInt(0),
										10_000,
										payload,
										nil,
									)
									require.Zero(t, res)
									gasUsed = gasBefore - host.Metering().GasLeft()
									return parentInstance
								})
							}),
					).
					WithInput(test.CreateTestContractCallInputBuilder().
						WithRecipientAddr(test.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("doTransfer").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 1
						host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 50
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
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
				_, err := test.BuildMockInstanceCallTest(t).
					WithContracts(
						test.CreateMockContract(test.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("doFireAndForget", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									gasBefore := host.Metering().GasLeft()
									res := vmhooks.CreateAsyncCallWithTypedArgs(
										host,
										test.UserAddress,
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
							}),
					).
					WithInput(test.CreateTestContractCallInputBuilder().
						WithRecipientAddr(test.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("doFireAndForget").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						setFixRawHooksFlag(host, flagEnabled)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 1
						host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 50
						host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 100
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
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

			host := test.NewTestHostBuilder(t).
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
				ContractCode:         test.GetTestSCCode("init-correct", "../../"),
				ContractCodeMetadata: []byte{1, 0},
			}

			vmOutput, err := host.RunSmartContractCreate(createInput)
			require.NoError(t, err)
			require.Equal(t, vmcommon.Ok, vmOutput.ReturnCode)
		})
	}
}

func TestHost_ExecuteSyncCallback_SurvivesOversizedCalleeReturnData(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			callbackInvoked := false
			_, err := test.BuildMockInstanceCallTest(t).
				WithContracts(
					test.CreateMockContract(test.ParentAddress).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								res := vmhooks.CreateAsyncCallWithTypedArgs(
									host,
									test.ChildAddress,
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
					test.CreateMockContract(test.ChildAddress).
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
				WithInput(test.CreateTestContractCallInputBuilder().
					WithRecipientAddr(test.ParentAddress).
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
				AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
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
