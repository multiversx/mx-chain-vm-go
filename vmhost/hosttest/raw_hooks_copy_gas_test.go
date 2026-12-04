package hostCoretest

import (
	"bytes"
	"encoding/binary"
	"math/big"
	"strconv"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/data/esdt"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	"github.com/multiversx/mx-chain-vm-go/executor"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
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

			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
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
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testStorageLoad").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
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

			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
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
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testArg").
					WithArguments(largeArg).
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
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

			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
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
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testReturnData").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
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

			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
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
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(10000000).
					WithFunction("testBigIntLoad").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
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
			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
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
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(100).
					WithFunction("testOutOfGas").
					WithArguments(largeArg).
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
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

func TestHost_SmallIntStorageLoad_CachedCopyGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	storageKey := []byte("smallint_storage_key")
	zeroValue := make([]byte, 8192)
	negOneValue := bytes.Repeat([]byte{0xFF}, 8192)

	cases := []struct {
		name     string
		stored   []byte
		expected int64
		callHook func(hooks *vmhooks.VMHooksImpl, keyOffset executor.MemPtr, keyLen executor.MemLength) int64
	}{
		{
			name:     "SmallIntStorageLoadUnsigned_ZeroPadded",
			stored:   zeroValue,
			expected: 0,
			callHook: func(hooks *vmhooks.VMHooksImpl, keyOffset executor.MemPtr, keyLen executor.MemLength) int64 {
				return hooks.SmallIntStorageLoadUnsigned(keyOffset, keyLen)
			},
		},
		{
			name:     "SmallIntStorageLoadSigned_TwosComplementMinusOne",
			stored:   negOneValue,
			expected: -1,
			callHook: func(hooks *vmhooks.VMHooksImpl, keyOffset executor.MemPtr, keyLen executor.MemLength) int64 {
				return hooks.SmallIntStorageLoadSigned(keyOffset, keyLen)
			},
		},
		{
			name:     "Int64storageLoad_ZeroPadded",
			stored:   zeroValue,
			expected: 0,
			callHook: func(hooks *vmhooks.VMHooksImpl, keyOffset executor.MemPtr, keyLen executor.MemLength) int64 {
				return hooks.Int64storageLoad(keyOffset, keyLen)
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, flagEnabled := range []bool{false, true} {
				flagEnabled := flagEnabled
				t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
					var gasUsedCached uint64
					var dataCopyPerByte uint64

					_, err := testcommon.BuildMockInstanceCallTest(t).
						WithContracts(
							testcommon.CreateMockContract(testcommon.ParentAddress).
								WithBalance(100_000_000).
								WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
									parentInstance.AddMockMethod("testSmallIntLoad", func() *contextmock.InstanceMock {
										host := parentInstance.Host
										hooks := vmhooks.NewVMHooksImpl(host)
										dataCopyPerByte = host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte

										_, _ = host.Storage().SetStorage(storageKey, tc.stored)
										keyOffset := executor.MemPtr(0)
										keyLen := executor.MemLength(len(storageKey))
										_ = parentInstance.MemStore(keyOffset, storageKey)

										// Prime storage cache
										firstVal := tc.callHook(hooks, keyOffset, keyLen)
										require.Equal(t, tc.expected, firstVal)

										gasBefore := host.Metering().GasLeft()
										secondVal := tc.callHook(hooks, keyOffset, keyLen)
										require.Equal(t, tc.expected, secondVal)
										gasAfter := host.Metering().GasLeft()

										gasUsedCached = gasBefore - gasAfter
										return parentInstance
									})
								}),
						).
						WithInput(testcommon.CreateTestContractCallInputBuilder().
							WithRecipientAddr(testcommon.ParentAddress).
							WithGasProvided(10_000_000).
							WithFunction("testSmallIntLoad").
							Build()).
						WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
							enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
							enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
								if flag == vmhost.VMHardeningV1Flag {
									return flagEnabled
								}
								return true
							}
						}).
						AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
							verify.Ok()
						})

					require.NoError(t, err)
					expectedCopyGas := uint64(len(tc.stored)) * dataCopyPerByte
					if flagEnabled {
						require.GreaterOrEqual(t, gasUsedCached, expectedCopyGas)
					} else {
						require.Less(t, gasUsedCached, expectedCopyGas)
					}
				})
			}
		})
	}
}

func TestHost_SmallIntGetArgument_CopyGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	zeroArg := make([]byte, 8192)
	negOneArg := bytes.Repeat([]byte{0xFF}, 8192)

	cases := []struct {
		name     string
		arg      []byte
		expected int64
		callHook func(hooks *vmhooks.VMHooksImpl) int64
	}{
		{
			name:     "SmallIntGetUnsignedArgument_ZeroPadded",
			arg:      zeroArg,
			expected: 0,
			callHook: func(hooks *vmhooks.VMHooksImpl) int64 {
				return hooks.SmallIntGetUnsignedArgument(0)
			},
		},
		{
			name:     "SmallIntGetSignedArgument_TwosComplementMinusOne",
			arg:      negOneArg,
			expected: -1,
			callHook: func(hooks *vmhooks.VMHooksImpl) int64 {
				return hooks.SmallIntGetSignedArgument(0)
			},
		},
		{
			name:     "Int64getArgument_TwosComplementMinusOne",
			arg:      negOneArg,
			expected: -1,
			callHook: func(hooks *vmhooks.VMHooksImpl) int64 {
				return hooks.Int64getArgument(0)
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, flagEnabled := range []bool{false, true} {
				flagEnabled := flagEnabled
				t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
					var gasUsed uint64
					var dataCopyPerByte uint64

					_, err := testcommon.BuildMockInstanceCallTest(t).
						WithContracts(
							testcommon.CreateMockContract(testcommon.ParentAddress).
								WithBalance(100_000_000).
								WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
									parentInstance.AddMockMethod("testSmallIntArg", func() *contextmock.InstanceMock {
										host := parentInstance.Host
										hooks := vmhooks.NewVMHooksImpl(host)
										dataCopyPerByte = host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte

										gasBefore := host.Metering().GasLeft()
										val := tc.callHook(hooks)
										require.Equal(t, tc.expected, val)
										gasAfter := host.Metering().GasLeft()

										gasUsed = gasBefore - gasAfter
										return parentInstance
									})
								}),
						).
						WithInput(testcommon.CreateTestContractCallInputBuilder().
							WithRecipientAddr(testcommon.ParentAddress).
							WithGasProvided(10_000_000).
							WithFunction("testSmallIntArg").
							WithArguments(tc.arg).
							Build()).
						WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
							enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
							enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
								if flag == vmhost.VMHardeningV1Flag {
									return flagEnabled
								}
								return true
							}
						}).
						AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
							verify.Ok()
						})

					require.NoError(t, err)
					expectedCopyGas := uint64(len(tc.arg)) * dataCopyPerByte
					if flagEnabled {
						require.GreaterOrEqual(t, gasUsed, expectedCopyGas)
					} else {
						require.Less(t, gasUsed, expectedCopyGas)
					}
				})
			}
		})
	}
}

func TestHost_MBufferSetByteSlice_BufferCopyGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	targetBuffer := make([]byte, 16_384)
	for i := range targetBuffer {
		targetBuffer[i] = byte(i % 251)
	}

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			var gasUsedZeroWrite uint64
			var dataCopyPerByte uint64

			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testMBufferSetSlice", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								dataCopyPerByte = host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte

								handle := host.ManagedTypes().NewManagedBufferFromBytes(targetBuffer)

								gasBefore := host.Metering().GasLeft()
								res := hooks.MBufferSetByteSlice(handle, 0, 0, 0)
								require.Equal(t, int32(0), res)
								gasAfter := host.Metering().GasLeft()

								gasUsedZeroWrite = gasBefore - gasAfter
								return parentInstance
							})
						}),
				).
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(10_000_000).
					WithFunction("testMBufferSetSlice").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
					verify.Ok()
				})

			require.NoError(t, err)
			expectedBufferCopyGas := uint64(len(targetBuffer)) * dataCopyPerByte
			if flagEnabled {
				require.GreaterOrEqual(t, gasUsedZeroWrite, expectedBufferCopyGas,
					"under flag, zero-length MBufferSetByteSlice must charge per-byte copy gas for target buffer")
			} else {
				require.Less(t, gasUsedZeroWrite, expectedBufferCopyGas,
					"without flag, zero-length MBufferSetByteSlice charged only flat MBufferSetBytes")
			}
		})
	}
}

func TestHost_FinishZeroLength_And_DeleteFromReturnData_MeteredUnderFlag(t *testing.T) {
	t.Parallel()

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			var finishZeroGas uint64
			var deleteFrontGas uint64
			var deleteBackGas uint64
			var persistPerByte uint64
			var dataCopyPerByte uint64
			var deleteBaseCost uint64

			const numEntries = 101

			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testReturnDataOps", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								gasSchedule := host.Metering().GasSchedule()
								persistPerByte = gasSchedule.BaseOperationCost.PersistPerByte
								dataCopyPerByte = gasSchedule.BaseOperationCost.DataCopyPerByte
								deleteBaseCost = gasSchedule.BaseOpsAPICost.DeleteFromReturnData

								_ = parentInstance.MemStore(0, []byte{1})

								gasBeforeFinish := host.Metering().GasLeft()
								hooks.Finish(0, 0)
								finishZeroGas = gasBeforeFinish - host.Metering().GasLeft()

								for i := 1; i < numEntries; i++ {
									host.Output().Finish([]byte{})
								}
								require.Len(t, host.Output().ReturnData(), numEntries)

								// Popping the last element shifts 0 entries
								gasBeforeBack := host.Metering().GasLeft()
								hooks.DeleteFromReturnData(numEntries - 1)
								deleteBackGas = gasBeforeBack - host.Metering().GasLeft()

								// Deleting index 0 shifts (numEntries - 2) entries of 24 bytes each
								gasBeforeFront := host.Metering().GasLeft()
								hooks.DeleteFromReturnData(0)
								deleteFrontGas = gasBeforeFront - host.Metering().GasLeft()

								return parentInstance
							})
						}),
				).
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(10_000_000).
					WithFunction("testReturnDataOps").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 1000
					host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 50
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
					verify.Ok()
				})

			require.NoError(t, err)
			require.Equal(t, deleteBaseCost, deleteBackGas, "deleting tail element must charge 0 shift gas")

			expectedShiftGas := uint64(numEntries-2) * 24 * dataCopyPerByte
			if flagEnabled {
				require.GreaterOrEqual(t, finishZeroGas, persistPerByte)
				require.Equal(t, deleteBaseCost+expectedShiftGas, deleteFrontGas)
			} else {
				require.Less(t, finishZeroGas, persistPerByte)
				require.Equal(t, deleteBaseCost, deleteFrontGas)
			}
		})
	}
}

func TestHost_AsyncHooks_CopyAndClosureGasMeteredUnderFlag(t *testing.T) {
	t.Parallel()

	largeClosure := bytes.Repeat([]byte{0xAB}, 2000)

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			var gasUsed uint64
			var persistPerByte uint64

			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("mySuccessCb", func() *contextmock.InstanceMock {
								return parentInstance
							})
							parentInstance.AddMockMethod("testPromiseClosure", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								managedTypes := host.ManagedTypes()
								persistPerByte = host.Metering().GasSchedule().BaseOperationCost.PersistPerByte

								destHandle := managedTypes.NewManagedBufferFromBytes(testcommon.ChildAddress)
								valHandle := managedTypes.NewBigIntFromInt64(0)
								fnHandle := managedTypes.NewManagedBufferFromBytes([]byte("childFn"))
								argsHandle := managedTypes.NewManagedBuffer()
								closureHandle := managedTypes.NewManagedBufferFromBytes(largeClosure)

								cbName := []byte("mySuccessCb")
								_ = parentInstance.MemStore(0, cbName)

								gasBefore := host.Metering().GasLeft()
								res := hooks.ManagedCreateAsyncCall(
									destHandle,
									valHandle,
									fnHandle,
									argsHandle,
									0,
									executor.MemLength(len(cbName)),
									0,
									0,
									100_000,
									100_000,
									closureHandle,
								)
								require.Equal(t, int32(0), res)
								gasUsed = gasBefore - host.Metering().GasLeft()
								return parentInstance
							})
						}),
					testcommon.CreateMockContract(testcommon.ChildAddress).
						WithBalance(0).
						WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
							childInstance.AddMockMethod("childFn", func() *contextmock.InstanceMock {
								return childInstance
							})
						}),
				).
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(50_000_000).
					WithFunction("testPromiseClosure").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 1000
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
					verify.Ok()
				})

			require.NoError(t, err)
			expectedClosureGas := uint64(len(largeClosure)) * persistPerByte
			if flagEnabled {
				require.GreaterOrEqual(t, gasUsed, expectedClosureGas)
			} else {
				require.Less(t, gasUsed, expectedClosureGas)
			}
		})
	}
}

func TestHost_ManagedCreateEC_OversizedNameCopyGasUnderFlag(t *testing.T) {
	t.Parallel()

	oversizedCurveName := bytes.Repeat([]byte("p"), 5000)

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			_, err := testcommon.BuildMockInstanceCallTest(t).
				WithContracts(
					testcommon.CreateMockContract(testcommon.ParentAddress).
						WithBalance(100_000_000).
						WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
							parentInstance.AddMockMethod("testCreateEC", func() *contextmock.InstanceMock {
								host := parentInstance.Host
								hooks := vmhooks.NewVMHooksImpl(host)
								handle := host.ManagedTypes().NewManagedBufferFromBytes(oversizedCurveName)

								// Set low remaining gas: enough for EllipticCurveNew, not enough for 5000 * DataCopyPerByte
								_ = host.Metering().UseGasBounded(host.Metering().GasLeft() - 1000)
								_ = hooks.ManagedCreateEC(handle)
								return parentInstance
							})
						}),
				).
				WithInput(testcommon.CreateTestContractCallInputBuilder().
					WithRecipientAddr(testcommon.ParentAddress).
					WithGasProvided(1_000_000).
					WithFunction("testCreateEC").
					Build()).
				WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
					host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 50
					enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
					enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
						if flag == vmhost.VMHardeningV1Flag {
							return flagEnabled
						}
						return true
					}
				}).
				AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
					if flagEnabled {
						verify.OutOfGas()
					} else {
						verify.ExecutionFailed()
					}
				})

			require.NoError(t, err)
		})
	}
}

func TestHost_ESDTMetadataAndStorageLoadLength_MeteredUnderFlag(t *testing.T) {
	t.Parallel()

	tokenID := []byte("NFT-123456")
	largeNFT := &esdt.ESDigitalToken{
		Type:  uint32(core.NonFungible),
		Value: big.NewInt(1),
		TokenMetaData: &esdt.MetaData{
			Nonce:      1,
			Name:       bytes.Repeat([]byte("N"), 500),
			Hash:       bytes.Repeat([]byte("H"), 500),
			Creator:    testcommon.ParentAddress,
			Attributes: bytes.Repeat([]byte("A"), 1000),
			URIs:       [][]byte{bytes.Repeat([]byte("U"), 2000)},
		},
	}

	t.Run("ManagedGetESDTBalance_OutOfGasOnLargeNFTMetadataUnderFlag", func(t *testing.T) {
		t.Parallel()

		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("testNFTBalance", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									hooks := vmhooks.NewVMHooksImpl(host)
									managedTypes := host.ManagedTypes()

									addrHandle := managedTypes.NewManagedBufferFromBytes(testcommon.ParentAddress)
									tokHandle := managedTypes.NewManagedBufferFromBytes(tokenID)
									valHandle := managedTypes.NewBigIntFromInt64(0)

									// Leave 5,000 gas: enough for flat GetExternalBalance, not enough for >4,000 bytes * 50 gas/byte
									_ = host.Metering().UseGasBounded(host.Metering().GasLeft() - 5_000)
									hooks.ManagedGetESDTBalance(addrHandle, tokHandle, 1, valHandle)
									return parentInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(1_000_000).
						WithFunction("testNFTBalance").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						createMockBuiltinFunctions(t, host, world)
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 50
						errSet := world.BuiltinFuncs.SetTokenData(testcommon.ParentAddress, tokenID, 1, largeNFT)
						require.NoError(t, errSet)

						enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
						enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
							if flag == vmhost.VMHardeningV1Flag {
								return flagEnabled
							}
							return true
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
			})
		}
	})

	t.Run("StorageLoadLength_UncachedReadChargesPerByteUnderFlag", func(t *testing.T) {
		t.Parallel()

		storageKey := []byte("unmetered_len_key")
		largeVal := bytes.Repeat([]byte{0x42}, 4000)

		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				var gasUsed uint64
				var storageLoadPerByte uint64

				_, err := testcommon.BuildMockInstanceCallTest(t).
					WithContracts(
						testcommon.CreateMockContract(testcommon.ParentAddress).
							WithBalance(100_000_000).
							WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
								parentInstance.AddMockMethod("testStorageLen", func() *contextmock.InstanceMock {
									host := parentInstance.Host
									hooks := vmhooks.NewVMHooksImpl(host)
									dataCopyPerByte := host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte
									storageLoadPerByte = dataCopyPerByte

									_ = parentInstance.MemStore(0, storageKey)
									gasBefore := host.Metering().GasLeft()
									res := hooks.StorageLoadLength(0, executor.MemLength(len(storageKey)))
									require.Equal(t, int32(len(largeVal)), res)
									gasUsed = gasBefore - host.Metering().GasLeft()
									return parentInstance
								})
							}),
					).
					WithInput(testcommon.CreateTestContractCallInputBuilder().
						WithRecipientAddr(testcommon.ParentAddress).
						WithGasProvided(10_000_000).
						WithFunction("testStorageLen").
						Build()).
					WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
						host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 50
						acct := world.AcctMap.GetAccount(testcommon.ParentAddress)
						acct.Storage[string(storageKey)] = largeVal

						enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
						enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
							if flag == vmhost.VMHardeningV1Flag {
								return flagEnabled
							}
							return true
						}
					}).
					AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					})

				require.NoError(t, err)
				expectedPerByteLoad := uint64(len(largeVal)) * storageLoadPerByte
				if flagEnabled {
					require.GreaterOrEqual(t, gasUsed, expectedPerByteLoad)
				} else {
					require.Less(t, gasUsed, expectedPerByteLoad)
				}
			})
		}
	})
}

func TestHost_LogHooks_GasMetering(t *testing.T) {
	t.Parallel()

	const (
		persistPerByte   = uint64(1000)
		dataCopyPerByte  = uint64(50)
		logBaseCost      = uint64(3750)
		minTopicGasBytes = uint64(4)
		lowCostLimit     = uint64(256)
	)

	setupLogGasAndFlag := func(flagEnabled bool) func(host vmhost.VMHost, world *worldmock.MockWorld) {
		return func(host vmhost.VMHost, world *worldmock.MockWorld) {
			gasSchedule := host.Metering().GasSchedule()
			gasSchedule.BaseOperationCost.PersistPerByte = persistPerByte
			gasSchedule.BaseOperationCost.DataCopyPerByte = dataCopyPerByte
			gasSchedule.BaseOpsAPICost.Log = logBaseCost

			enableEpochsHandler := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
			enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
				if flag == vmhost.VMHardeningV1Flag {
					return flagEnabled
				}
				return true
			}
		}
	}

	runLogHookTest := func(
		t *testing.T,
		funcName string,
		gasProvided uint64,
		flagEnabled bool,
		body func(parentInstance *contextmock.InstanceMock, host vmhost.VMHost, hooks *vmhooks.VMHooksImpl),
		assertResults func(verify *testcommon.VMOutputVerifier),
	) {
		t.Helper()

		_, err := testcommon.BuildMockInstanceCallTest(t).
			WithContracts(
				testcommon.CreateMockContract(testcommon.ParentAddress).
					WithBalance(100_000_000).
					WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
						parentInstance.AddMockMethod(funcName, func() *contextmock.InstanceMock {
							host := parentInstance.Host
							body(parentInstance, host, vmhooks.NewVMHooksImpl(host))
							return parentInstance
						})
					}),
			).
			WithInput(testcommon.CreateTestContractCallInputBuilder().
				WithRecipientAddr(testcommon.ParentAddress).
				WithGasProvided(gasProvided).
				WithFunction(funcName).
				Build()).
			WithSetup(setupLogGasAndFlag(flagEnabled)).
			AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
				assertResults(verify)
			})
		require.NoError(t, err)
	}

	t.Run("WriteEventLog_SmallEventProgressiveBase", func(t *testing.T) {
		t.Parallel()

		topic := []byte{'A'}
		data := []byte("recorded")
		const numEvents = 5

		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				gasPerCall := make([]uint64, numEvents)
				runLogHookTest(t, "smallEvents", 10_000_000, flagEnabled,
					func(parentInstance *contextmock.InstanceMock, host vmhost.VMHost, hooks *vmhooks.VMHooksImpl) {
						lenBuf := make([]byte, 4)
						binary.LittleEndian.PutUint32(lenBuf, uint32(len(topic)))
						_ = parentInstance.MemStore(0, lenBuf)
						_ = parentInstance.MemStore(16, topic)
						_ = parentInstance.MemStore(32, data)

						for i := 0; i < numEvents; i++ {
							gasBefore := host.Metering().GasLeft()
							hooks.WriteEventLog(1, 0, 16, 32, executor.MemLength(len(data)))
							gasPerCall[i] = gasBefore - host.Metering().GasLeft()
						}
					},
					func(verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					},
				)

				argsCopyGas := uint64(len(topic)) * dataCopyPerByte
				for i := 0; i < numEvents; i++ {
					if flagEnabled {
						byteGas := (minTopicGasBytes + uint64(len(data))) * dataCopyPerByte
						require.Equal(t, argsCopyGas+logBaseCost*uint64(i+1)+byteGas, gasPerCall[i])
					} else {
						require.Equal(t, argsCopyGas+logBaseCost+uint64(len(data))*dataCopyPerByte, gasPerCall[i])
					}
				}
			})
		}
	})

	t.Run("WriteEventLog_ByteThresholdEscalation", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name        string
			dataLen     int
			gasProvided uint64
			expectOOG   bool
		}{
			{
				name:        "At256BThreshold",
				dataLen:     256,
				gasProvided: 10_000_000,
			},
			{
				name:        "Above256BThreshold",
				dataLen:     300,
				gasProvided: 10_000_000,
			},
			{
				name:        "LargeDataOOGUnderFlag",
				dataLen:     1024,
				gasProvided: 200_000,
				expectOOG:   true,
			},
		}

		for _, tc := range testCases {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				payload := bytes.Repeat([]byte{0x5A}, tc.dataLen)
				for _, flagEnabled := range []bool{false, true} {
					flagEnabled := flagEnabled
					t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
						var gasUsed uint64
						runLogHookTest(t, "thresholdEvent", tc.gasProvided, flagEnabled,
							func(parentInstance *contextmock.InstanceMock, host vmhost.VMHost, hooks *vmhooks.VMHooksImpl) {
								_ = parentInstance.MemStore(0, payload)
								gasBefore := host.Metering().GasLeft()
								hooks.WriteEventLog(0, 0, 0, 0, executor.MemLength(len(payload)))
								gasUsed = gasBefore - host.Metering().GasLeft()
							},
							func(verify *testcommon.VMOutputVerifier) {
								if flagEnabled && tc.expectOOG {
									verify.OutOfGas()
								} else {
									verify.Ok()
								}
							},
						)

						if tc.expectOOG && flagEnabled {
							return
						}
						if !flagEnabled || uint64(tc.dataLen) <= lowCostLimit {
							require.Equal(t, logBaseCost+uint64(tc.dataLen)*dataCopyPerByte, gasUsed)
							return
						}
						expected := logBaseCost + lowCostLimit*dataCopyPerByte + (uint64(tc.dataLen)-lowCostLimit)*persistPerByte
						require.Equal(t, expected, gasUsed)
					})
				}
			})
		}
	})

	t.Run("WriteEventLog_NegativeDataLengthRejected", func(t *testing.T) {
		t.Parallel()

		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				runLogHookTest(t, "negLen", 10_000_000, flagEnabled,
					func(parentInstance *contextmock.InstanceMock, host vmhost.VMHost, hooks *vmhooks.VMHooksImpl) {
						hooks.WriteEventLog(0, 0, 0, 0, -1)
					},
					func(verify *testcommon.VMOutputVerifier) {
						if flagEnabled {
							verify.ExecutionFailed().ReturnMessage(vmhost.ErrNegativeLength.Error())
						} else {
							verify.OutOfGas()
						}
					},
				)
			})
		}
	})

	t.Run("ManagedWriteLog_EmptyTopicsProgressiveAndLargeData", func(t *testing.T) {
		t.Parallel()

		const (
			numTopics = 10
			numEvents = 3
		)
		smallData := []byte("payload12345")

		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				gasPerCall := make([]uint64, numEvents)
				runLogHookTest(t, "managedTopics", 50_000_000, flagEnabled,
					func(parentInstance *contextmock.InstanceMock, host vmhost.VMHost, hooks *vmhooks.VMHooksImpl) {
						managedTypes := host.ManagedTypes()
						vecBytes := make([]byte, 4*numTopics)
						for i := 0; i < numTopics; i++ {
							emptyHandle := managedTypes.NewManagedBuffer()
							binary.BigEndian.PutUint32(vecBytes[i*4:(i+1)*4], uint32(emptyHandle))
						}
						vecHandle := managedTypes.NewManagedBufferFromBytes(vecBytes)
						dataHandle := managedTypes.NewManagedBufferFromBytes(smallData)

						for i := 0; i < numEvents; i++ {
							gasBefore := host.Metering().GasLeft()
							hooks.ManagedWriteLog(vecHandle, dataHandle)
							gasPerCall[i] = gasBefore - host.Metering().GasLeft()
						}
					},
					func(verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					},
				)

				readGas := uint64(4*numTopics+len(smallData)) * dataCopyPerByte
				for i := 0; i < numEvents; i++ {
					if flagEnabled {
						byteGas := (uint64(numTopics)*minTopicGasBytes + uint64(len(smallData))) * dataCopyPerByte
						require.Equal(t, readGas+logBaseCost*uint64(i+1)+byteGas, gasPerCall[i])
					} else {
						require.Equal(t, readGas+logBaseCost+uint64(len(smallData))*dataCopyPerByte, gasPerCall[i])
					}
				}
			})
		}

		largePayload := bytes.Repeat([]byte{0x7C}, 1024)
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("largeData/flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				runLogHookTest(t, "managedLarge", 200_000, flagEnabled,
					func(parentInstance *contextmock.InstanceMock, host vmhost.VMHost, hooks *vmhooks.VMHooksImpl) {
						managedTypes := host.ManagedTypes()
						vecHandle := managedTypes.NewManagedBuffer()
						dataHandle := managedTypes.NewManagedBufferFromBytes(largePayload)
						hooks.ManagedWriteLog(vecHandle, dataHandle)
					},
					func(verify *testcommon.VMOutputVerifier) {
						if flagEnabled {
							verify.OutOfGas()
						} else {
							verify.Ok()
						}
					},
				)
			})
		}
	})

	t.Run("WriteLog_ProgressiveBase", func(t *testing.T) {
		t.Parallel()

		const numEvents = 5
		for _, flagEnabled := range []bool{false, true} {
			flagEnabled := flagEnabled
			t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
				gasPerCall := make([]uint64, numEvents)
				runLogHookTest(t, "deprecatedEmpty", 10_000_000, flagEnabled,
					func(parentInstance *contextmock.InstanceMock, host vmhost.VMHost, hooks *vmhooks.VMHooksImpl) {
						for i := 0; i < numEvents; i++ {
							gasBefore := host.Metering().GasLeft()
							hooks.WriteLog(0, 0, 0, 0)
							gasPerCall[i] = gasBefore - host.Metering().GasLeft()
						}
					},
					func(verify *testcommon.VMOutputVerifier) {
						verify.Ok()
					},
				)

				for i := 0; i < numEvents; i++ {
					if flagEnabled {
						require.Equal(t, logBaseCost*uint64(i+1), gasPerCall[i])
					} else {
						require.Equal(t, logBaseCost, gasPerCall[i])
					}
				}
			})
		}
	})
}

func BenchmarkRawHooksCopyGas_UnderFlag(b *testing.B) {
	largeZero := make([]byte, 65_536)
	largeNegOne := bytes.Repeat([]byte{0xFF}, 65_536)

	b.Run("SmallIntGetUnsignedArgument_64KiB", func(b *testing.B) {
		host := testcommon.NewTestHostBuilder(b).WithBlockchainHook(worldmock.NewMockWorld()).Build()
		defer host.Reset()

		input := testcommon.DefaultTestContractCallInput()
		input.GasProvided = uint64(b.N+1) * 10_000_000
		input.Arguments = [][]byte{largeZero}
		host.InitState()
		host.Runtime().InitStateFromContractCallInput(input)
		host.Metering().InitStateFromContractCallInput(&input.VMInput)
		hooks := vmhooks.NewVMHooksImpl(host)

		b.ResetTimer()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = hooks.SmallIntGetUnsignedArgument(0)
		}
	})

	b.Run("SmallIntGetSignedArgument_64KiB_MinusOne", func(b *testing.B) {
		host := testcommon.NewTestHostBuilder(b).WithBlockchainHook(worldmock.NewMockWorld()).Build()
		defer host.Reset()

		input := testcommon.DefaultTestContractCallInput()
		input.GasProvided = uint64(b.N+1) * 10_000_000
		input.Arguments = [][]byte{largeNegOne}
		host.InitState()
		host.Runtime().InitStateFromContractCallInput(input)
		host.Metering().InitStateFromContractCallInput(&input.VMInput)
		hooks := vmhooks.NewVMHooksImpl(host)

		b.ResetTimer()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = hooks.SmallIntGetSignedArgument(0)
		}
	})

	b.Run("MBufferSetByteSlice_ZeroLenWrite_64KiB", func(b *testing.B) {
		host := testcommon.NewTestHostBuilder(b).WithBlockchainHook(worldmock.NewMockWorld()).Build()
		defer host.Reset()

		input := testcommon.DefaultTestContractCallInput()
		input.GasProvided = uint64(b.N+1) * 10_000_000
		host.InitState()
		host.Runtime().InitStateFromContractCallInput(input)
		host.Metering().InitStateFromContractCallInput(&input.VMInput)
		handle := host.ManagedTypes().NewManagedBufferFromBytes(largeZero)

		b.ResetTimer()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = vmhooks.ManagedBufferSetByteSliceWithTypedArgs(host, handle, 0, 0, nil)
		}
	})
}
