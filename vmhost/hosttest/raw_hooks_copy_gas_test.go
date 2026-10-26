package hostCoretest

import (
	"strconv"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	"github.com/multiversx/mx-chain-vm-go/executor"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	test "github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHost_StorageLoad_CachedCopyGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	storageKey := []byte("large_data_key")
	storageValue := make([]byte, 2000)
	for i := range storageValue {
		storageValue[i] = byte(i % 251)
	}

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			var gasUsedByCachedLoad uint64
			var dataCopyPerByte uint64

			_, err := test.BuildMockInstanceCallTest(t).
				WithContracts(
					test.CreateMockContract(test.ParentAddress).
						WithBalance(100000000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testStorageLoad", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								dataCopyPerByte = host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte

								// Prime storage
								_, _ = host.Storage().SetStorage(storageKey, storageValue)

								// Write key to memory at offset 0
								keyOffset := executor.MemPtr(0)
								keyLen := executor.MemLength(len(storageKey))
								dataOffset := executor.MemPtr(100)
								_ = parentInstance.MemStore(keyOffset, storageKey)

								// First read loads from storage into cache
								res1 := hooks.StorageLoad(keyOffset, keyLen, dataOffset)
								require.Equal(t, int32(len(storageValue)), res1)

								// Second read is from cache
								gasBefore := host.Metering().GasLeft()
								res2 := hooks.StorageLoad(keyOffset, keyLen, dataOffset)
								require.Equal(t, int32(len(storageValue)), res2)
								gasAfter := host.Metering().GasLeft()

								gasUsedByCachedLoad = gasBefore - gasAfter
								return parentInstance
							})
						}),
				).
				WithInput(test.CreateTestContractCallInputBuilder().
					WithRecipientAddr(test.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testStorageLoad").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.FixRawHooksCopyGasLimitsFlag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
					verify.Ok()
				})

			assert.Nil(t, err)

			expectedCopyGas := uint64(len(storageValue)) * dataCopyPerByte
			if flagEnabled {
				require.GreaterOrEqual(t, gasUsedByCachedLoad, expectedCopyGas,
					"under flag, cached storageLoad must charge per-byte copy gas")
			} else {
				require.Less(t, gasUsedByCachedLoad, expectedCopyGas,
					"without flag, cached storageLoad charges only flat cached price")
			}
		})
	}
}

func TestHost_GetArgument_CopyGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	largeArg := make([]byte, 1500)
	for i := range largeArg {
		largeArg[i] = byte(i % 199)
	}

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			var gasUsedForGetArg uint64
			var dataCopyPerByte uint64

			_, err := test.BuildMockInstanceCallTest(t).
				WithContracts(
					test.CreateMockContract(test.ParentAddress).
						WithBalance(100000000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testArg", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								dataCopyPerByte = host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte

								dataOffset := executor.MemPtr(100)
								gasBefore := host.Metering().GasLeft()
								res := hooks.GetArgument(0, dataOffset)
								require.Equal(t, int32(len(largeArg)), res)
								gasAfter := host.Metering().GasLeft()

								gasUsedForGetArg = gasBefore - gasAfter
								return parentInstance
							})
						}),
				).
				WithInput(test.CreateTestContractCallInputBuilder().
					WithRecipientAddr(test.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testArg").
					WithArguments(largeArg).
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.FixRawHooksCopyGasLimitsFlag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
					verify.Ok()
				})

			assert.Nil(t, err)

			expectedCopyGas := uint64(len(largeArg)) * dataCopyPerByte
			if flagEnabled {
				require.GreaterOrEqual(t, gasUsedForGetArg, expectedCopyGas,
					"under flag, getArgument must charge per-byte copy gas")
			} else {
				require.Less(t, gasUsedForGetArg, expectedCopyGas,
					"without flag, getArgument charges only flat fee")
			}
		})
	}
}

func TestHost_GetReturnData_CopyGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	returnData := make([]byte, 1200)
	for i := range returnData {
		returnData[i] = byte(i % 173)
	}

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			var gasUsedForGetReturnData uint64
			var dataCopyPerByte uint64

			_, err := test.BuildMockInstanceCallTest(t).
				WithContracts(
					test.CreateMockContract(test.ParentAddress).
						WithBalance(100000000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testReturnData", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								dataCopyPerByte = host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte

								// Simulate return data present in output
								host.Output().Finish(returnData)

								dataOffset := executor.MemPtr(100)
								gasBefore := host.Metering().GasLeft()
								res := hooks.GetReturnData(0, dataOffset)
								require.Equal(t, int32(len(returnData)), res)
								gasAfter := host.Metering().GasLeft()

								gasUsedForGetReturnData = gasBefore - gasAfter
								return parentInstance
							})
						}),
				).
				WithInput(test.CreateTestContractCallInputBuilder().
					WithRecipientAddr(test.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testReturnData").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.FixRawHooksCopyGasLimitsFlag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
					verify.Ok()
				})

			assert.Nil(t, err)

			expectedCopyGas := uint64(len(returnData)) * dataCopyPerByte
			if flagEnabled {
				require.GreaterOrEqual(t, gasUsedForGetReturnData, expectedCopyGas,
					"under flag, getReturnData must charge per-byte copy gas")
			} else {
				require.Less(t, gasUsedForGetReturnData, expectedCopyGas,
					"without flag, getReturnData charges only flat fee")
			}
		})
	}
}

func TestHost_BigIntStorageLoadUnsigned_CopyGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	storageKey := []byte("bigint_storage_key")
	storageValue := make([]byte, 1000)
	for i := range storageValue {
		storageValue[i] = byte(i%250 + 1)
	}

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			var gasUsedForBigIntLoad uint64
			var dataCopyPerByte uint64

			_, err := test.BuildMockInstanceCallTest(t).
				WithContracts(
					test.CreateMockContract(test.ParentAddress).
						WithBalance(100000000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testBigIntLoad", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								dataCopyPerByte = host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte

								// Prime storage
								_, _ = host.Storage().SetStorage(storageKey, storageValue)

								keyOffset := executor.MemPtr(0)
								keyLen := executor.MemLength(len(storageKey))
								_ = parentInstance.MemStore(keyOffset, storageKey)

								// Prime cache
								_ = hooks.BigIntStorageLoadUnsigned(keyOffset, keyLen, 1)

								gasBefore := host.Metering().GasLeft()
								res := hooks.BigIntStorageLoadUnsigned(keyOffset, keyLen, 2)
								require.Equal(t, int32(len(storageValue)), res)
								gasAfter := host.Metering().GasLeft()

								gasUsedForBigIntLoad = gasBefore - gasAfter
								return parentInstance
							})
						}),
				).
				WithInput(test.CreateTestContractCallInputBuilder().
					WithRecipientAddr(test.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testBigIntLoad").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.FixRawHooksCopyGasLimitsFlag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
					verify.Ok()
				})

			assert.Nil(t, err)

			expectedCopyGas := uint64(len(storageValue)) * dataCopyPerByte
			if flagEnabled {
				require.GreaterOrEqual(t, gasUsedForBigIntLoad, expectedCopyGas,
					"under flag, bigIntStorageLoadUnsigned must charge per-byte copy gas")
			} else {
				require.Less(t, gasUsedForBigIntLoad, expectedCopyGas,
					"without flag, bigIntStorageLoadUnsigned charges only flat cached fee")
			}
		})
	}
}

func TestHost_RawHooks_OutOfGasUnderFlag(t *testing.T) {
	t.Parallel()

	// 5,000 bytes needs at least 5,000 gas for copying under flag (since DataCopyPerByte >= 1)
	largeArg := make([]byte, 5000)

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			_, err := test.BuildMockInstanceCallTest(t).
				WithContracts(
					test.CreateMockContract(test.ParentAddress).
						WithBalance(100000000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testOutOfGas", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)

								// Provide only 100 gas limit on input
								// Not enough for 5,000 copy gas under flag
								dataOffset := executor.MemPtr(100)
								_ = hooks.GetArgument(0, dataOffset)
								return parentInstance
							})
						}),
				).
				WithInput(test.CreateTestContractCallInputBuilder().
					WithRecipientAddr(test.ParentAddress).
					WithGasProvided(100).
					WithFunction("testOutOfGas").
					WithArguments(largeArg).
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.FixRawHooksCopyGasLimitsFlag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
					if flagEnabled {
						verify.OutOfGas()
					} else {
						verify.Ok()
					}
				})

			assert.Nil(t, err)
		})
	}
}
