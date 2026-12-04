package hostCoretest

import (
	"testing"

	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/mock/contracts"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/stretchr/testify/assert"
)

var smallKey = []byte("testKey")
var bigKey = make([]byte, 50)

const storageLoadGasForOneLeaf = uint64(0)
const cachedStorageLoadGas = uint64(5)
const dataCopyGas = uint64(1)

func TestGasUsed_LoadStorage_SmallKey_FlagEnabled(t *testing.T) {
	loadStorage(t, smallKey)
}

func TestGasUsed_LoadStorage_BigKey_FlagEnabled(t *testing.T) {
	loadStorage(t, bigKey)
}

func loadStorage(t *testing.T, key []byte) {
	testConfig := makeTestConfig()
	value := []byte("testValue")

	var fixRawHooksCopyGasLimits bool

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(0).
				WithConfig(nil).
				WithMethods(contracts.LoadStore)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("loadStore").
			WithArguments(key).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			host.Metering().GasSchedule().BaseOpsAPICost.StorageLoad = storageLoadGasForOneLeaf
			host.Metering().GasSchedule().BaseOpsAPICost.CachedStorageLoad = cachedStorageLoadGas
			host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = dataCopyGas
			host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 0
			fixRawHooksCopyGasLimits = host.Runtime().FixRawHooksCopyGasLimits()

			accountHandler, _ := world.GetUserAccount(testcommon.ParentAddress)
			(accountHandler.(*worldmock.Account)).Storage[string(key)] = value
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			expectedUsedGas := computeExpectedGasForGetStorage(key, value, fixRawHooksCopyGasLimits)
			verify.
				Ok().
				GasRemaining(testConfig.GasProvided-expectedUsedGas).
				GasUsed(testcommon.ParentAddress, expectedUsedGas).
				ReturnData(value)
		})
	assert.Nil(t, err)
}

func TestGasUsed_LoadStorageFromAddress_SmallKey_FlagEnabled(t *testing.T) {
	loadStorageFromAddress(t, smallKey)
}

func TestGasUsed_LoadStorageFromAddress_BigKey_FlagEnabled(t *testing.T) {
	loadStorageFromAddress(t, bigKey)
}

func loadStorageFromAddress(t *testing.T, key []byte) {
	testConfig := makeTestConfig()
	value := []byte("testValue")

	var fixRawHooksCopyGasLimits bool

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.UserAddress).
				WithBalance(0).
				WithConfig(nil).
				WithMethods(),
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(0).
				WithConfig(nil).
				WithMethods(contracts.LoadStoreFromAddress)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("loadStoreFromAddress").
			WithArguments(testcommon.UserAddress, key).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			host.Metering().GasSchedule().BaseOpsAPICost.StorageLoad = storageLoadGasForOneLeaf
			host.Metering().GasSchedule().BaseOpsAPICost.CachedStorageLoad = cachedStorageLoadGas
			host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = dataCopyGas
			host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 0
			fixRawHooksCopyGasLimits = host.Runtime().FixRawHooksCopyGasLimits()

			account := world.AcctMap[string(testcommon.UserAddress)]
			account.Storage[string(key)] = value
			account.CodeMetadata = []byte{vmcommon.MetadataReadable, 0}
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			expectedUsedGas := computeExpectedGasForGetStorage(key, value, fixRawHooksCopyGasLimits)
			verify.
				Ok().
				GasRemaining(testConfig.GasProvided-expectedUsedGas).
				GasUsed(testcommon.ParentAddress, expectedUsedGas).
				ReturnData(value)
		})
	assert.Nil(t, err)
}

func computeExpectedGasForGetStorage(key []byte, value []byte, fixRawHooksCopyGasLimits bool) uint64 {
	extraBytesForKey := len(key) - vmhost.AddressLen
	if extraBytesForKey < 0 {
		extraBytesForKey = 0
	}

	keyCount := uint64(1)
	if fixRawHooksCopyGasLimits {
		keyCount = 2
	}
	expectedUsedGas := storageLoadGasForOneLeaf + uint64(len(value))*dataCopyGas + cachedStorageLoadGas + keyCount*uint64(extraBytesForKey)*dataCopyGas
	return expectedUsedGas
}

func TestGasUsed_SetStorage_FlagEnabled(t *testing.T) {
	setStorage(t, smallKey)
}

func TestGasUsed_SetStorage_BigKey_FlagEnabled(t *testing.T) {
	setStorage(t, bigKey)
}

func setStorage(t *testing.T, key []byte) {
	testConfig := makeTestConfig()
	value := []byte("testValue")

	storageStoreGas := uint64(10)
	dataCopyGas := uint64(1)
	var fixRawHooksCopyGasLimits bool

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.UserAddress).
				WithBalance(0).
				WithConfig(nil).
				WithMethods(),
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(0).
				WithConfig(nil).
				WithMethods(contracts.SetStore)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("setStore").
			WithArguments(key, value).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			host.Metering().GasSchedule().BaseOpsAPICost.StorageStore = storageStoreGas
			host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = dataCopyGas
			host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 0
			fixRawHooksCopyGasLimits = host.Runtime().FixRawHooksCopyGasLimits()

			account := world.AcctMap[string(testcommon.UserAddress)]
			account.Storage[string(key)] = value
			account.CodeMetadata = []byte{vmcommon.MetadataReadable, 0}
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			expectedUsedGas := 2 * storageStoreGas
			if len(key) > vmhost.AddressLen {
				keyCount := uint64(1)
				if fixRawHooksCopyGasLimits {
					keyCount = 2
				}
				expectedUsedGas += keyCount * uint64(len(key)-vmhost.AddressLen)
			}
			verify.
				Ok().
				GasUsed(testcommon.ParentAddress, expectedUsedGas).
				GasRemaining(testConfig.GasProvided - expectedUsedGas)
		})
	assert.Nil(t, err)
}

var expectedAddByParent = len(contracts.TestStorageValue1) +
	len(contracts.TestStorageValue2)

var expectedDeletedByParent = (len(contracts.TestStorageValue1) - len(contracts.TestStorageValue2)) +
	(len(contracts.TestStorageValue2) - len(contracts.TestStorageValue3))

var expectedAddByChild = len(contracts.TestStorageValue2) +
	(len(contracts.TestStorageValue1) - len(contracts.TestStorageValue2)) +
	len(contracts.TestStorageValue1)

var expectedDeletedByChild = len(contracts.TestStorageValue1) - len(contracts.TestStorageValue4)

func TestBytesCount_SetStorage_ExecuteOnSameCtx(t *testing.T) {
	simpleGasTestConfig := makeTestConfig()
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(simpleGasTestConfig.ParentBalance).
				WithConfig(simpleGasTestConfig).
				WithMethods(contracts.ParentSetStorageMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(simpleGasTestConfig.ChildBalance).
				WithConfig(simpleGasTestConfig).
				WithMethods(contracts.ChildSetStorageMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(simpleGasTestConfig.GasProvided).
			WithFunction("parentSetStorage").
			WithArguments([]byte{0}).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok().
				BytesAddedToStorage(testcommon.ParentAddress,
					expectedAddByParent+expectedAddByChild).
				BytesAddedToStorage(testcommon.ChildAddress,
					0).
				BytesDeletedFromStorage(testcommon.ParentAddress,
					expectedDeletedByParent+expectedDeletedByChild).
				BytesDeletedFromStorage(testcommon.ChildAddress,
					0)
		})
	assert.Nil(t, err)
}

func TestBytesCount_SetStorage_ExecuteOnDestCtx(t *testing.T) {
	simpleGasTestConfig := makeTestConfig()
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(simpleGasTestConfig.ParentBalance).
				WithConfig(simpleGasTestConfig).
				WithMethods(contracts.ParentSetStorageMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(simpleGasTestConfig.ChildBalance).
				WithConfig(simpleGasTestConfig).
				WithMethods(contracts.ChildSetStorageMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(simpleGasTestConfig.GasProvided).
			WithFunction("parentSetStorage").
			WithArguments([]byte{1}).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok().
				BytesAddedToStorage(testcommon.ParentAddress,
					expectedAddByParent).
				BytesAddedToStorage(testcommon.ChildAddress,
					expectedAddByChild).
				BytesDeletedFromStorage(testcommon.ParentAddress,
					expectedDeletedByParent).
				BytesDeletedFromStorage(testcommon.ChildAddress,
					expectedDeletedByChild)
		})
	assert.Nil(t, err)
}
