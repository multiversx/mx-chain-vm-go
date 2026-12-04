//nolint:all
package hostCoretest

import (
	"encoding/hex"
	"errors"
	"math/big"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/data/vm"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/txDataBuilder"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/mock/contracts"
	gasSchedules "github.com/multiversx/mx-chain-vm-go/scenario/gasSchedules"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var gasUsedByBuiltinClaim = uint64(120)

var LegacyAsyncCallType = []byte{0}
var NewAsyncCallType = []byte{1}

func makeTestConfig() *testcommon.TestConfig {
	return &testcommon.TestConfig{
		GasProvided:           2000,
		GasProvidedToChild:    300,
		GasProvidedToCallback: 50,
		GasUsedByParent:       400,
		GasUsedByChild:        200,
		GasUsedByCallback:     100,
		GasLockCost:           150,
		GasToLock:             150,

		TransferFromParentToChild: 7,

		ParentBalance:        1000,
		ChildBalance:         1000,
		TransferToThirdParty: 3,
		TransferToVault:      4,
		ESDTTokensToTransfer: 0,

		SuccessCallback: "myCallBack",
		ErrorCallback:   "myCallBack",
	}
}

func TestGasUsed_SingleContract(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasParentMock)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("wasteGas").
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasRemaining(testConfig.GasProvided-testConfig.GasUsedByParent).
				GasUsed(testcommon.ParentAddress, testConfig.GasUsedByParent)
		})
	assert.Nil(t, err)
}

func TestGasUsed_SingleContract_BuiltinCall(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnDestCtxParentMock)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execOnDestCtx").
			WithArguments(testcommon.ParentAddress, []byte("builtinClaim"), vmhost.One.Bytes()).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasRemaining(testConfig.GasProvided-testConfig.GasUsedByParent-gasUsedByBuiltinClaim).
				GasUsed(testcommon.ParentAddress, testConfig.GasUsedByParent+gasUsedByBuiltinClaim).
				BalanceDelta(testcommon.ParentAddress, amountToGiveByBuiltinClaim)
		})
	assert.Nil(t, err)
}

func TestGasUsed_SingleContract_BuiltinCallFail(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnDestCtxSingleCallParentMock)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execOnDestCtxSingleCall").
			WithArguments(testcommon.ParentAddress, []byte("builtinFail")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage("return value 1").
				HasRuntimeErrors("whatdidyoudo").
				GasRemaining(0)
		})
	assert.Nil(t, err)
}

func TestGasUsed_SingleContract_TransferFromChild(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithCodeMetadata([]byte{0, vmcommon.MetadataPayable}).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnDestCtxSingleCallParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.TransferEGLDToParent)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execOnDestCtxSingleCall").
			WithArguments(testcommon.ChildAddress, []byte("transferEGLDToParent")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Logs(vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    testcommon.ParentAddress,
					Topics:     [][]byte{big.NewInt(0).Bytes(), testcommon.ChildAddress},
					Data:       vmcommon.FormatLogDataForCall("ExecuteOnDestContext", "transferEGLDToParent", [][]byte{}),
				},
					vmcommon.LogEntry{
						Identifier: []byte("transferValueOnly"),
						Address:    testcommon.ChildAddress,
						Topics:     [][]byte{big.NewInt(testConfig.ChildBalance / 2).Bytes(), testcommon.ParentAddress},
						Data:       vmcommon.FormatLogDataForCall("BackTransfer", "", [][]byte{}),
					})
		})
	assert.Nil(t, err)
}

func TestGasUsed_SingleContract_TransferFromChildWithBuiltIn(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithCodeMetadata([]byte{0, vmcommon.MetadataPayable}).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnDestCtxSingleCallParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.TransferAndExecuteWithBuiltIn)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execOnDestCtxSingleCall").
			WithArguments(testcommon.ChildAddress, []byte("transferAndExecuteWithBuiltIn")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.ReturnCode(vmcommon.ExecutionFailed)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ExecuteOnDestChain(t *testing.T) {
	alphaAddress := testcommon.MakeTestSCAddress("alpha")
	betaAddress := testcommon.MakeTestSCAddress("beta")
	gammaAddress := testcommon.MakeTestSCAddress("gamma")

	testConfig := &testcommon.TestConfig{
		GasUsedByParent:    uint64(400),
		GasProvidedToChild: uint64(1000),
		GasProvided:        uint64(2000),
		GasUsedByChild:     uint64(200),
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(alphaAddress).
				WithBalance(10).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnDestCtxSingleCallParentMock),
			testcommon.CreateMockContract(betaAddress).
				WithBalance(0).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnDestCtxSingleCallParentMock),
			testcommon.CreateMockContract(gammaAddress).
				WithBalance(0).
				WithConfig(testConfig).
				WithMethods(contracts.ReportOriginalCaller),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(alphaAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execOnDestCtxSingleCall").
			WithArguments(betaAddress, []byte("execOnDestCtxSingleCall"),
				gammaAddress, []byte("reportOriginalCaller")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(testcommon.UserAddress, testcommon.UserAddress, testcommon.UserAddress)
		})

	assert.Nil(t, err)
}

func TestGasUsed_TwoContracts_ExecuteOnSameCtx(t *testing.T) {
	testConfig := makeTestConfig()

	for numCalls := uint64(0); numCalls < 3; numCalls++ {
		expectedGasRemaining := testConfig.GasProvided - testConfig.GasUsedByParent - testConfig.GasUsedByChild*numCalls
		numCallsBytes := big.NewInt(0).SetUint64(numCalls).Bytes()

		_, err := testcommon.BuildMockInstanceCallTest(t).
			WithContracts(
				testcommon.CreateMockContract(testcommon.ParentAddress).
					WithBalance(testConfig.ParentBalance).
					WithConfig(testConfig).
					WithMethods(contracts.ExecOnSameCtxParentMock, contracts.ExecOnDestCtxParentMock, contracts.WasteGasParentMock),
				testcommon.CreateMockContract(testcommon.ChildAddress).
					WithBalance(testConfig.ChildBalance).
					WithConfig(testConfig).
					WithMethods(contracts.TransferEGLDToParent),
			).
			WithInput(testcommon.CreateTestContractCallInputBuilder().
				WithRecipientAddr(testcommon.ParentAddress).
				WithGasProvided(testConfig.GasProvided).
				WithFunction("execOnSameCtx").
				WithArguments(testcommon.ChildAddress, []byte("transferEGLDToParent"), numCallsBytes).
				Build()).
			WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
				setZeroCodeCosts(host)
			}).
			AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
				verify.Ok().
					GasRemaining(expectedGasRemaining).
					GasUsed(testcommon.ParentAddress, testConfig.GasUsedByParent+testConfig.GasUsedByChild*numCalls)
				if numCalls > 0 {
					verify.GasUsed(testcommon.ChildAddress, 0)
				}
				if numCalls == 1 {
					verify.
						Logs(vmcommon.LogEntry{
							Identifier: []byte("transferValueOnly"),
							Address:    testcommon.ParentAddress,
							Topics:     [][]byte{big.NewInt(0).Bytes(), testcommon.ParentAddress},
							Data:       vmcommon.FormatLogDataForCall("ExecuteOnSameContext", "transferEGLDToParent", [][]byte{}),
						}, vmcommon.LogEntry{
							Identifier: []byte("transferValueOnly"),
							Address:    testcommon.ParentAddress,
							Topics:     [][]byte{big.NewInt(testConfig.ChildBalance / 2).Bytes(), testcommon.ParentAddress},
							Data:       vmcommon.FormatLogDataForCall("BackTransfer", "", [][]byte{}),
						})
				}
			})
		assert.Nil(t, err)
	}
}

func TestGasUsed_TwoContracts_ExecuteOnDestCtx(t *testing.T) {
	testConfig := makeTestConfig()

	for numCalls := uint64(0); numCalls < 3; numCalls++ {
		expectedGasRemaining := testConfig.GasProvided - testConfig.GasUsedByParent - testConfig.GasUsedByChild*numCalls
		numCallsBytes := big.NewInt(0).SetUint64(numCalls).Bytes()

		_, err := testcommon.BuildMockInstanceCallTest(t).
			WithContracts(
				testcommon.CreateMockContract(testcommon.ParentAddress).
					WithBalance(testConfig.ParentBalance).
					WithConfig(testConfig).
					WithMethods(contracts.ExecOnSameCtxParentMock, contracts.ExecOnDestCtxParentMock, contracts.WasteGasParentMock),
				testcommon.CreateMockContract(testcommon.ChildAddress).
					WithBalance(testConfig.ChildBalance).
					WithConfig(testConfig).
					WithMethods(contracts.WasteGasChildMock),
			).
			WithInput(testcommon.CreateTestContractCallInputBuilder().
				WithRecipientAddr(testcommon.ParentAddress).
				WithGasProvided(testConfig.GasProvided).
				WithFunction("execOnDestCtx").
				WithArguments(testcommon.ChildAddress, []byte("wasteGas"), numCallsBytes).
				Build()).
			WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
				setZeroCodeCosts(host)
			}).
			AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
				verify.Ok().
					GasRemaining(expectedGasRemaining).
					GasUsed(testcommon.ParentAddress, testConfig.GasUsedByParent)
				if numCalls > 0 {
					verify.GasUsed(testcommon.ChildAddress, testConfig.GasUsedByChild*numCalls)
				}
			})
		assert.Nil(t, err)
	}
}

func TestGasUsed_ThreeContracts_ExecuteOnDestCtx(t *testing.T) {
	alphaAddress := testcommon.MakeTestSCAddress("alpha")
	betaAddress := testcommon.MakeTestSCAddress("beta")
	gammaAddress := testcommon.MakeTestSCAddress("gamma")

	testConfig := &testcommon.TestConfig{
		GasUsedByParent:    uint64(400),
		GasProvidedToChild: uint64(300),
		GasProvided:        uint64(1000),
		GasUsedByChild:     uint64(200),
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(alphaAddress).
				WithBalance(0).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnSameCtxParentMock, contracts.ExecOnDestCtxParentMock, contracts.WasteGasParentMock),
			testcommon.CreateMockContract(betaAddress).
				WithBalance(0).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasChildMock),
			testcommon.CreateMockContract(gammaAddress).
				WithBalance(0).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(alphaAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execOnDestCtx").
			WithArguments(betaAddress, []byte("wasteGas"), vmhost.One.Bytes(),
				gammaAddress, []byte("wasteGas"), vmhost.One.Bytes()).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(alphaAddress, testConfig.GasUsedByParent).
				GasUsed(betaAddress, testConfig.GasUsedByChild).
				GasUsed(gammaAddress, testConfig.GasUsedByChild).
				GasRemaining(testConfig.GasProvided - testConfig.GasUsedByParent - 2*testConfig.GasUsedByChild)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransfer_ThenExecuteCall_Success(t *testing.T) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)
	esdtTransferGasCost := uint64(1)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 5

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndCallChild),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("wasteGas")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(testcommon.ParentAddress, testConfig.GasUsedByParent+esdtTransferGasCost).
				GasUsed(testcommon.ChildAddress, testConfig.GasUsedByChild).
				GasRemaining(testConfig.GasProvided - esdtTransferGasCost - testConfig.GasUsedByParent - testConfig.GasUsedByChild).
				Logs(vmcommon.LogEntry{
					Identifier: []byte("ESDTTransfer"),
					Address:    testcommon.ParentAddress,
					Topics:     [][]byte{testcommon.ESDTTestTokenName, {}, big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(), testcommon.ChildAddress},
					Data: vmcommon.FormatLogDataForCall(
						"ExecuteOnDestContext",
						"ESDTTransfer",
						[][]byte{
							testcommon.ESDTTestTokenName,
							big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(),
							[]byte("wasteGas")}),
				})

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer, childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransfer_TwoChaninedCalls(t *testing.T) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.GasProvided = 20000
	testConfig.GasProvidedToChild = 5000
	testConfig.ESDTTokensToTransfer = 5

	firstExpectedTransferFromParentToChild := txDataBuilder.NewBuilder()
	firstExpectedTransferFromParentToChild.
		TransferESDT(
			string(testcommon.ESDTTestTokenName),
			int64(testConfig.ESDTTokensToTransfer)).
		Bytes([]byte("execESDTTransferAndCall")).
		Bytes(testcommon.NephewAddress).
		Bytes([]byte("ESDTTransfer")).
		Bytes([]byte("wasteGas"))

	secondExpectedTransferFromParentToChild := txDataBuilder.NewBuilder()
	secondExpectedTransferFromParentToChild.
		TransferESDT(
			string(testcommon.ESDTTestTokenName),
			int64(testConfig.ESDTTokensToTransfer)).
		Bytes([]byte("wasteGas"))

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndCallChild),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndCallChild),
			testcommon.CreateMockContract(testcommon.NephewAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("execESDTTransferAndCall"),
				testcommon.NephewAddress, []byte("ESDTTransfer"), []byte("wasteGas")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildAddress, 1).
						WithData(firstExpectedTransferFromParentToChild.ToBytes()).
						WithValue(big.NewInt(0)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.NephewAddress, 2).
						WithData(secondExpectedTransferFromParentToChild.ToBytes()).
						WithValue(big.NewInt(0)),
				)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, uint64(0), childESDTBalance)

			nephewAccount := world.AcctMap.GetAccount(testcommon.NephewAddress)
			nephewESDTBalance, _ := nephewAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer, nephewESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransfer_ThenExecuteCall_Fail(t *testing.T) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 5

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndCallChild),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.FailChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("fail")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				HasRuntimeErrors("forced fail").
				GasRemaining(0)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, uint64(0), childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransferFailed(t *testing.T) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 2 * initialESDTTokenBalance

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndCallChild),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.FailChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("fail")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				HasRuntimeErrors("insufficient funds").
				GasRemaining(0)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, uint64(0), childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestMultipleTimes(t *testing.T) {
	for i := 0; i < 20; i++ {
		TestGasUsed_ESDTTransferFromParent_ChildBurnsAndThenFails(t)
	}
}

func TestGasUsed_ESDTTransferFromParent_ChildBurnsAndThenFails(t *testing.T) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 10

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferWithAPICall),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.FailChildAndBurnESDTMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferWithAPICall").
			WithArguments(testcommon.ChildAddress, []byte("failAndBurn"), big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes()).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			_ = childAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, 0)
			_ = childAccount.SetTokenRolesAsStrings(testcommon.ESDTTestTokenName, []string{core.ESDTRoleLocalBurn})
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				HasRuntimeErrors("forced fail")

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, uint64(0), childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_CrossShard_InitCall(t *testing.T) {
	testGasUsedAsyncCallCrossShardInitCall(t, false)
}

func TestGasUsed_LegacyAsyncCall_CrossShard_InitCall(t *testing.T) {
	testGasUsedAsyncCallCrossShardInitCall(t, true)
}

func testGasUsedAsyncCallCrossShardInitCall(t *testing.T, isLegacy bool) {
	testConfig := makeTestConfig()
	testConfig.GasProvided = 1000

	gasUsedByParent := testConfig.GasUsedByParent

	asyncCallData := txDataBuilder.NewBuilder()
	asyncCallData.Func(contracts.AsyncChildFunction)
	asyncCallData.Int64(testConfig.TransferToThirdParty)
	asyncCallData.Str(contracts.AsyncChildData)
	asyncCallData.Bytes([]byte{0})
	asyncChildArgs := asyncCallData.ToBytes()

	gasForAsyncCall := testConfig.GasProvided - gasUsedByParent - testConfig.GasToLock
	gasLocked := testConfig.GasToLock

	testConfig.IsLegacyAsync = isLegacy
	if !isLegacy {
		gasForAsyncCall -= testConfig.GasLockCost
		gasLocked += testConfig.GasLockCost
	}

	parentContract := testcommon.CreateMockContractOnShard(testcommon.ParentAddress, 0).
		WithBalance(testConfig.ParentBalance).
		WithConfig(testConfig).
		WithMethods(contracts.PerformAsyncCallParentMock, contracts.CallBackParentMock)

	expectedStorages := make([]testcommon.StoreEntry, 0)
	expectedStorages = append(expectedStorages,
		testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
		testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
		testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.OriginalCallerParent).WithValue(testcommon.UserAddress))

	expectedTransfers := make([]testcommon.TransferEntry, 0)
	expectedTransfers = append(expectedTransfers,
		testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
			WithData([]byte("hello")).
			WithValue(big.NewInt(testConfig.TransferToThirdParty)),
		testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildAddress, 2).
			WithData(asyncChildArgs).
			WithGasLimit(gasForAsyncCall).
			WithGasLocked(gasLocked).
			WithCallType(vm.AsynchronousCall).
			WithValue(big.NewInt(testConfig.TransferFromParentToChild)))

	// direct parent call
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(parentContract).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.UserAddress).
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("performAsyncCall").
			WithArguments([]byte{0}).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.SelfShardID = 0
			if world.CurrentBlockInfo == nil {
				world.CurrentBlockInfo = &worldmock.BlockInfo{}
			}
			world.CurrentBlockInfo.BlockRound = 0
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
			expectedStorages = append(expectedStorages,
				testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(
					host.Storage().GetVmProtectedPrefix(vmhost.AsyncDataPrefix)).IgnoreValue())
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(testcommon.ParentAddress, gasUsedByParent).
				GasRemaining(0).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB).
				Storage(expectedStorages...).
				Transfers(expectedTransfers...)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_CrossShard_ExecuteCall(t *testing.T) {
	testConfig := makeTestConfig()
	gasForAsyncCall := testConfig.GasProvided - testConfig.GasUsedByParent - testConfig.GasLockCost

	childAsyncReturnData := [][]byte{{0}, []byte("thirdparty"), []byte("vault")}

	// async cross-shard parent -> child
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContractOnShard(testcommon.ChildAddress, 1).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.TransferToThirdPartyAsyncChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.ParentAddress).
			WithRecipientAddr(testcommon.ChildAddress).
			WithCallValue(testConfig.TransferFromParentToChild).
			WithGasProvided(gasForAsyncCall).
			WithFunction(contracts.AsyncChildFunction).
			WithAsyncArguments(
				&vmcommon.AsyncArguments{CallID: []byte{0}, CallerCallID: []byte{0}},
			).
			WithArguments(
				big.NewInt(testConfig.TransferToThirdParty).Bytes(),
				[]byte(contracts.AsyncChildData),
				[]byte{0}).
			WithCallType(vm.AsynchronousCall).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.SelfShardID = 1
			if world.CurrentBlockInfo == nil {
				world.CurrentBlockInfo = &worldmock.BlockInfo{}
			}
			world.CurrentBlockInfo.BlockRound = 1
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(testcommon.ChildAddress, testConfig.GasUsedByChild).
				GasRemaining(gasForAsyncCall-testConfig.GasUsedByChild).
				ReturnData(childAsyncReturnData...).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte(contracts.AsyncChildData)).
						WithValue(big.NewInt(testConfig.TransferToThirdParty)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.VaultAddress, 2).
						WithData([]byte{}).
						WithValue(big.NewInt(testConfig.TransferToVault)),
				)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_CrossShard_ExecuteCall_WithTransfer(t *testing.T) {
	testConfig := makeTestConfig()
	gasUsedByParent := testConfig.GasUsedByParent
	gasForAsyncCall := testConfig.GasProvided - gasUsedByParent - testConfig.GasLockCost

	// async cross-shard parent -> child
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContractOnShard(testcommon.ChildAddress, 1).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.TransferToAsyncParentOnCallbackChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.ParentAddress).
			WithRecipientAddr(testcommon.ChildAddress).
			WithCallValue(testConfig.TransferFromParentToChild).
			WithGasProvided(gasForAsyncCall).
			WithFunction(contracts.AsyncChildFunction).
			WithAsyncArguments(
				&vmcommon.AsyncArguments{CallID: []byte{0}, CallerCallID: []byte{0}},
			).
			WithArguments(
				big.NewInt(testConfig.TransferToThirdParty).Bytes()).
			WithCallType(vm.AsynchronousCall).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.SelfShardID = 1
			if world.CurrentBlockInfo == nil {
				world.CurrentBlockInfo = &worldmock.BlockInfo{}
			}
			world.CurrentBlockInfo.BlockRound = 1
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok().
				GasUsed(testcommon.ChildAddress, testConfig.GasUsedByChild).
				GasRemaining(gasForAsyncCall - testConfig.GasUsedByChild).
				ReturnData().
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ParentAddress, 1).
						WithGasLimit(0).
						WithCallType(vm.DirectCall).
						WithValue(big.NewInt(testConfig.TransferToThirdParty)),
				)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_CrossShard_CallBack_LegacyAsyncCall(t *testing.T) {
	testGasUsedAsyncCallCrossShardCallBack(t, true)
}

func TestGasUsed_AsyncCall_CrossShard_CallBack_AsyncCall(t *testing.T) {
	testGasUsedAsyncCallCrossShardCallBack(t, false)
}

func testGasUsedAsyncCallCrossShardCallBack(t *testing.T, isLegacy bool) {
	testConfig := makeTestConfig()
	testConfig.GasProvided = 1000

	gasUsedByParent := testConfig.GasUsedByParent
	gasUsedByChild := testConfig.GasUsedByChild
	gasForAsyncCall := testConfig.GasProvided - gasUsedByParent - testConfig.GasLockCost

	testConfig.IsLegacyAsync = isLegacy

	parentContract := testcommon.CreateMockContractOnShard(testcommon.ParentAddress, 0).
		WithBalance(testConfig.ParentBalance).
		WithConfig(testConfig).
		WithMethods(contracts.PerformAsyncCallParentMock, contracts.CallBackParentMock)

	asyncArguments := &vmcommon.AsyncArguments{
		CallID:                       []byte{1, 2, 3},
		CallerCallID:                 []byte{3, 2, 1},
		CallbackAsyncInitiatorCallID: []byte{4, 5, 6},
		GasAccumulated:               1,
	}
	arguments := [][]byte{[]byte("thirdparty"), []byte("vault"), {0}}

	// async cross shard callback child -> parent
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(parentContract).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.ChildAddress).
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(gasForAsyncCall - gasUsedByChild + testConfig.GasLockCost).
			WithFunction("callBack").
			WithAsyncArguments(asyncArguments).
			WithArguments(arguments...).
			WithCallType(vm.AsynchronousCallBack).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.SelfShardID = 0
			if world.CurrentBlockInfo == nil {
				world.CurrentBlockInfo = &worldmock.BlockInfo{}
			}
			world.CurrentBlockInfo.BlockRound = 2

			// Mock the storage as if the parent was already executed
			accountHandler, _ := world.GetUserAccount(testcommon.ParentAddress)
			(accountHandler.(*worldmock.Account)).Storage[string(testcommon.ParentKeyA)] = testcommon.ParentDataA
			(accountHandler.(*worldmock.Account)).Storage[string(testcommon.ParentKeyB)] = testcommon.ParentDataB

			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)

			// TODO factor this setup out if necessary for other tests

			// The instance started below will be cached on the InstanceMockBuilder and reused by doRunSmartContractCall().
			// This is necessary for gas usage metering during Save() below.
			// Note that the InstanceMockBuilder uses the address of the contract as
			// if it were its bytecode, hence StartWasmerInstance() receives an
			// address as its first argument.
			err := host.Runtime().StartWasmerInstance(testcommon.ParentAddress, testConfig.GasUsedByParent, false)
			assert.Nil(t, err)

			host.Runtime().GetVMInput().RecipientAddr = testcommon.ParentAddress
			fakeInput := &host.Runtime().GetVMInput().VMInput
			fakeInput.GasProvided = 1000
			fakeInput.CallerAddr = testcommon.ParentAddress
			host.Metering().InitStateFromContractCallInput(fakeInput)

			err = contracts.RegisterAsyncCallToChild(host, testConfig, arguments)
			assert.Nil(t, err)

			host.Async().SetCallID(asyncArguments.CallbackAsyncInitiatorCallID)
			host.Async().SetCallIDForCallInGroup(0, 0, asyncArguments.CallerCallID)
			err = host.Async().Save()
			assert.Nil(t, err)

			for _, account := range host.Output().GetVMOutput().OutputAccounts {
				for _, storageUpdate := range account.StorageUpdates {
					(accountHandler.(*worldmock.Account)).Storage[string(storageUpdate.Offset)] = storageUpdate.Data
				}
			}
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasRemaining(testConfig.GasProvided - gasUsedByParent - gasUsedByChild - testConfig.GasUsedByCallback).
				ReturnData([]byte("succ"))
		})
	assert.Nil(t, err)
}

func TestGasUsed_LegacyAsyncCall_InShard_BuiltinCall(t *testing.T) {
	// all gas for builtin call is consummed on caller
	inShardBuiltinCall(t, true)
}

func TestGasUsed_AsyncCall_InShard_BuiltinCall(t *testing.T) {
	// all gas for builtin call is consummed on caller
	inShardBuiltinCall(t, false)
}

func inShardBuiltinCall(t *testing.T, legacy bool) {
	testConfig := makeTestConfig()
	testConfig.GasProvided = 1000

	expectedGasUsedByParent := testConfig.GasUsedByParent + testConfig.GasUsedByCallback + gasUsedByBuiltinClaim
	expectedGasUsedByChild := uint64(0)

	testConfig.IsLegacyAsync = legacy

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ForwardAsyncCallParentBuiltinMock, contracts.CallBackParentBuiltinMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("forwardAsyncCall").
			WithArguments(testcommon.UserAddress, []byte("builtinClaim")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.AcctMap.CreateAccount(testcommon.UserAddress, world)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				BalanceDelta(testcommon.ParentAddress, amountToGiveByBuiltinClaim).
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.UserAddress, 0).
				GasRemaining(testConfig.GasProvided - expectedGasUsedByParent - expectedGasUsedByChild)
		})
	assert.Nil(t, err)
}

func TestGasUsed_BuiltinCallFail_LegacyAsyncCall(t *testing.T) {
	testGasUsedBuiltinCallFail(t, true)
}

func TestGasUsed_BuiltinCallFail_AsyncCall(t *testing.T) {
	testGasUsedBuiltinCallFail(t, false)
}

func testGasUsedBuiltinCallFail(t *testing.T, isLegacy bool) {
	testConfig := makeTestConfig()
	testConfig.GasProvided = 1000

	gasProvidedForBuiltinCall := testConfig.GasProvided - testConfig.GasUsedByParent - testConfig.GasLockCost
	expectedGasUsedByParent := testConfig.GasUsedByParent + gasProvidedForBuiltinCall + testConfig.GasUsedByCallback

	testConfig.IsLegacyAsync = isLegacy
	if !isLegacy {
		expectedGasUsedByParent -= testConfig.GasLockCost
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ForwardAsyncCallParentBuiltinMock, contracts.CallBackParentBuiltinMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("forwardAsyncCall").
			WithArguments(testcommon.UserAddress, []byte("builtinFail")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.AcctMap.CreateAccount(testcommon.UserAddress, world)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				HasRuntimeErrors("whatdidyoudo").
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.UserAddress, 0).
				GasRemaining(testConfig.GasProvided - expectedGasUsedByParent)
		})
	assert.Nil(t, err)
}

func TestGasUsed_LegacyAsyncCall_CrossShard_BuiltinCall(t *testing.T) {
	testConfig := makeTestConfig()
	testConfig.GasProvided = 1000

	expectedGasUsedByParent := testConfig.GasUsedByParent + gasUsedByBuiltinClaim

	testConfig.IsLegacyAsync = true

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithShardID(1).
				WithMethods(contracts.ForwardAsyncCallParentBuiltinMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("forwardAsyncCall").
			WithArguments(testcommon.UserAddress, []byte("sendMessage"), []byte{2}, vmhost.One.Bytes()).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.SelfShardID = 1
			world.AcctMap.CreateAccount(testcommon.UserAddress, world)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasRemaining(0).
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.UserAddress, 1).
						WithData([]byte("message")).
						WithGasLimit(480).
						WithValue(big.NewInt(0)),
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.UserAddress, 2).
						WithData([]byte("message")).
						WithGasLimit(0).
						WithValue(big.NewInt(0)),
				)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_BuiltinMultiContractChainCall(t *testing.T) {
	// TODO matei-p enable this test for R2
	t.Skip()

	testConfig := makeTestConfig()
	testConfig.TransferFromChildToParent = 5

	expectedGasUsedByParent := testConfig.GasUsedByParent + testConfig.GasUsedByCallback
	expectedGasUsedByChild :=
		testConfig.GasUsedByParent /* due to ForwardAsyncCallParentBuiltinMock */ +
			gasUsedByBuiltinClaim +
			testConfig.GasUsedByCallback /* due to CallBackParentBuiltinMock */

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ForwardAsyncCallMultiContractParentMock, contracts.CallBackMultiContractParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ForwardAsyncCallParentBuiltinMock, contracts.CallBackParentBuiltinMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("forwardAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("forwardAsyncCall"), []byte("builtinClaim"), vmhost.One.Bytes()).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			world.AcctMap.CreateAccount(testcommon.UserAddress, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
			createMockBuiltinFunctions(t, host, world)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.ChildAddress, expectedGasUsedByChild).
				GasRemaining(testConfig.GasProvided - expectedGasUsedByParent - expectedGasUsedByChild)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_ChildFails(t *testing.T) {
	testGasUsedAsyncCallChildFails(t, false)
}

func TestGasUsed_LegacyAsyncCall_ChildFails(t *testing.T) {
	testGasUsedAsyncCallChildFails(t, true)
}

func testGasUsedAsyncCallChildFails(t *testing.T, isLegacy bool) {
	testConfig := makeTestConfig()
	testConfig.GasProvided = 1000

	testConfig.IsLegacyAsync = isLegacy
	expectedGasUsedByParent := testConfig.GasProvided - testConfig.GasToLock + testConfig.GasUsedByCallback

	if !isLegacy {
		expectedGasUsedByParent -= testConfig.GasLockCost
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.PerformAsyncCallParentMock, contracts.CallBackParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.TransferToThirdPartyAsyncChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("performAsyncCall").
			WithArguments(vmhost.One.Bytes()).
			WithCurrentTxHash([]byte("txhash")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				HasRuntimeErrors("child error").
				BalanceDelta(testcommon.ParentAddress, -(testConfig.TransferToThirdParty+testConfig.TransferToVault)).
				BalanceDelta(testcommon.ThirdPartyAddress, testConfig.TransferToThirdParty).
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.ChildAddress, 0).
				GasRemaining(testConfig.GasProvided-expectedGasUsedByParent).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.CallbackKey).WithValue(testcommon.CallbackData),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.OriginalCallerParent).WithValue(testcommon.UserAddress),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.OriginalCallerCallback).WithValue(testcommon.UserAddress),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.VaultAddress, 2).
						WithData([]byte("child error")).
						WithValue(big.NewInt(testConfig.TransferToVault)),
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(testConfig.TransferToThirdParty)),
				)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_CallBackFails(t *testing.T) {
	testGasUsedAsyncCallCallBackFails(t, false)
}

func TestGasUsed_LegacyAsyncCall_CallBackFails(t *testing.T) {
	testGasUsedAsyncCallCallBackFails(t, true)
}

func testGasUsedAsyncCallCallBackFails(t *testing.T, isLegacy bool) {
	testConfig := makeTestConfig()

	var expectedGasUsedByParent uint64
	var expectedRemainingGas uint64
	expectedGasUsedByChild := testConfig.GasUsedByChild

	testConfig.IsLegacyAsync = isLegacy
	if !isLegacy {
		expectedGasUsedByParent =
			testConfig.GasUsedByParent +
				testConfig.GasProvidedToChild +
				testConfig.GasLockCost +
				testConfig.GasToLock -
				testConfig.GasUsedByChild
		expectedRemainingGas =
			testConfig.GasProvided -
				(expectedGasUsedByParent + testConfig.GasUsedByChild)
	} else {
		expectedGasUsedByParent =
			testConfig.GasProvided - testConfig.GasUsedByChild
		expectedRemainingGas = 0
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.PerformAsyncCallParentMock, contracts.CallBackParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.TransferToThirdPartyAsyncChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("performAsyncCall").
			WithArguments([]byte{3}).
			WithCurrentTxHash([]byte("txhash")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				HasRuntimeErrors("callBack error").
				BalanceDelta(testcommon.ParentAddress, -(2*testConfig.TransferToThirdParty+testConfig.TransferToVault)).
				BalanceDelta(testcommon.ThirdPartyAddress, 2*testConfig.TransferToThirdParty).
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.ChildAddress, expectedGasUsedByChild).
				GasRemaining(expectedRemainingGas).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.OriginalCallerParent).WithValue(testcommon.UserAddress),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.OriginalCallerChild).WithValue(testcommon.UserAddress),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(testConfig.TransferToThirdParty)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(testConfig.TransferToThirdParty)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(testConfig.TransferToVault)),
				)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_Recursive(t *testing.T) {
	// TODO reenable test correct assertions after contracts are allowed to call themselves
	// repeatedly with async calls (see restriction in asyncContext.addAsyncCall())

	testConfig := makeTestConfig()
	testConfig.RecursiveChildCalls = 3

	// expectedGasUsedByParent := testConfig.GasUsedByParent + testConfig.GasUsedByCallback
	// expectedGasUsedByChild := uint64(testConfig.RecursiveChildCalls)*testConfig.GasProvidedToChild +
	// 	uint64(testConfig.RecursiveChildCalls-1)*testConfig.GasUsedByCallback

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ForwardAsyncCallRecursiveParentMock, contracts.CallBackRecursiveParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.RecursiveAsyncCallRecursiveChildMock, contracts.CallBackRecursiveChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("forwardAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("recursiveAsyncCall"), big.NewInt(int64(testConfig.RecursiveChildCalls)).Bytes()).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				HasRuntimeErrors(vmhost.ErrExecutionFailed.Error())
			// BalanceDelta(testcommon.ParentAddress, -testConfig.TransferFromParentToChild).
			// GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
			// GasUsed(testcommon.ChildAddress, expectedGasUsedByChild).
			// GasRemaining(testConfig.GasProvided-expectedGasUsedByParent-expectedGasUsedByChild).
			// BalanceDelta(testcommon.ChildAddress, testConfig.TransferFromParentToChild).
			// ReturnData(big.NewInt(2).Bytes(), big.NewInt(1).Bytes(), big.NewInt(0).Bytes())
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_MultiChild(t *testing.T) {
	testConfig := makeTestConfig()
	testConfig.ChildCalls = 2

	expectedGasUsedByParent := testConfig.GasUsedByParent + 2*testConfig.GasUsedByCallback
	expectedGasUsedByChild := uint64(testConfig.ChildCalls) * testConfig.GasUsedByChild

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ForwardAsyncCallMultiChildMock, contracts.CallBackMultiChildMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.RecursiveAsyncCallRecursiveChildMock, contracts.CallBackRecursiveChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("forwardAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("recursiveAsyncCall")).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				BalanceDelta(testcommon.ParentAddress, -2*testConfig.TransferFromParentToChild).
				BalanceDelta(testcommon.ChildAddress, 2*testConfig.TransferFromParentToChild).
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.ChildAddress, expectedGasUsedByChild).
				GasRemaining(testConfig.GasProvided-expectedGasUsedByParent-expectedGasUsedByChild).
				ReturnData(big.NewInt(0).Bytes(), big.NewInt(1).Bytes()).
				Logs(vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    testcommon.ParentAddress,
					Topics:     [][]byte{big.NewInt(testConfig.TransferFromParentToChild).Bytes(), testcommon.ChildAddress},
					Data:       vmcommon.FormatLogDataForCall("AsyncCall", "recursiveAsyncCall", [][]byte{{1}, {}}),
				}, vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    testcommon.ChildAddress,
					Topics:     [][]byte{big.NewInt(0).Bytes(), testcommon.ParentAddress},
					Data:       vmcommon.FormatLogDataForCall("AsyncCallback", "callBack", [][]byte{{0}, {}}),
				}, vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    testcommon.ParentAddress,
					Topics:     [][]byte{big.NewInt(testConfig.TransferFromParentToChild).Bytes(), testcommon.ChildAddress},
					Data:       vmcommon.FormatLogDataForCall("AsyncCall", "recursiveAsyncCall", [][]byte{{1}, {1}}),
				}, vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    testcommon.ChildAddress,
					Topics:     [][]byte{big.NewInt(0).Bytes(), testcommon.ParentAddress},
					Data:       vmcommon.FormatLogDataForCall("AsyncCallback", "callBack", [][]byte{{0}, {1}}),
				})
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransfer_ThenExecuteAsyncCall_Success(t *testing.T) {
	testGasUsedESDTTransferThenExecuteAsyncCallSuccess(t, false)
}

func TestGasUsed_Legacy_ESDTTransfer_ThenExecuteAsyncCall_Success(t *testing.T) {
	testGasUsedESDTTransferThenExecuteAsyncCallSuccess(t, true)
}

func testGasUsedESDTTransferThenExecuteAsyncCallSuccess(t *testing.T, isLegacy bool) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 5

	asyncCallType := NewAsyncCallType
	if isLegacy {
		asyncCallType = LegacyAsyncCallType
	}

	expectedTransferFromParentToChild := txDataBuilder.NewBuilder()
	expectedTransferFromParentToChild.TransferESDT(string(testcommon.ESDTTestTokenName), int64(testConfig.ESDTTokensToTransfer))

	expectedTransfers := make([]testcommon.TransferEntry, 0)
	expectedTransfers = append(expectedTransfers,
		testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildAddress, 1).
			WithData(expectedTransferFromParentToChild.ToBytes()).
			WithGasLimit(0).
			WithGasLocked(0).
			WithCallType(vm.AsynchronousCall).
			WithValue(big.NewInt(0)))

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndAsyncCallChild),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("wasteGas"), asyncCallType).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Transfers(expectedTransfers...)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer, childESDTBalance)
		})
	assert.Nil(t, err)
}

// ParentAddress.execESDTTransferAndAsyncCall -> ChildAddress.wasteGasOnNephew (with async with ESDTTransfer)
// ChildAddress.wasteGasOnNephew -> NephewAddress.wasteGas
// -> ParentAddress.callBack
// ParentAddress.callBack -> ChildAddress.wasteGas
func TestGasUsed_ESDTTransfer_ThenExecuteAsyncCall_ThenExecuteOnDest(t *testing.T) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 5

	expectedTransferFromParentToChild := txDataBuilder.NewBuilder()
	expectedTransferFromParentToChild.TransferESDT(string(testcommon.ESDTTestTokenName), int64(testConfig.ESDTTokensToTransfer))

	expectedTransfers := make([]testcommon.TransferEntry, 0)
	expectedTransfers = append(expectedTransfers,
		testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildAddress, 1).
			WithData(expectedTransferFromParentToChild.ToBytes()).
			WithGasLimit(0).
			WithGasLocked(0).
			WithCallType(vm.AsynchronousCall).
			WithValue(big.NewInt(0)))

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(
					contracts.ExecESDTTransferAndAsyncCallChild,
					contracts.WasteGasParentMock,
					contracts.LocalCallAnotherContract("callBack", testcommon.ChildAddress, "wasteGas")),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(
					contracts.LocalCallAnotherContract("wasteGasOnNewphew", testcommon.NephewAddress, "wasteGas"),
					contracts.WasteGasChildMock),
			testcommon.CreateMockContract(testcommon.NephewAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("wasteGasOnNewphew"), NewAsyncCallType).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Transfers(expectedTransfers...).
				Logs(
					vmcommon.LogEntry{
						Identifier: []byte("ESDTTransfer"),
						Address:    testcommon.ParentAddress,
						Topics:     [][]byte{testcommon.ESDTTestTokenName, {}, big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(), testcommon.ChildAddress},
						Data: vmcommon.FormatLogDataForCall(
							"AsyncCall",
							"ESDTTransfer",
							[][]byte{
								testcommon.ESDTTestTokenName,
								big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(),
								[]byte("wasteGasOnNewphew"),
								{1}}),
					},
					vmcommon.LogEntry{
						Identifier: []byte("transferValueOnly"),
						Address:    testcommon.ChildAddress,
						Topics:     [][]byte{{}, testcommon.NephewAddress},
						Data:       vmcommon.FormatLogDataForCall("ExecuteOnDestContext", "wasteGas", [][]byte{}),
					},
					vmcommon.LogEntry{
						Identifier: []byte("transferValueOnly"),
						Address:    testcommon.ChildAddress,
						Topics:     [][]byte{{}, testcommon.ParentAddress},
						Data:       vmcommon.FormatLogDataForCall("AsyncCallback", "callBack", [][]byte{{0}, testcommon.UserAddress}),
					},
					vmcommon.LogEntry{
						Identifier: []byte("transferValueOnly"),
						Address:    testcommon.ParentAddress,
						Topics:     [][]byte{{}, testcommon.ChildAddress},
						Data:       vmcommon.FormatLogDataForCall("ExecuteOnDestContext", "wasteGas", [][]byte{}),
					})

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer, childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransfer_ThenExecuteAsyncCall_ChildFails(t *testing.T) {
	testGasUsedESDTTransferThenExecuteAsyncCallChildFails(t, false)
}

func TestGasUsed_Legacy_ESDTTransfer_ThenExecuteAsyncCall_ChildFails(t *testing.T) {
	testGasUsedESDTTransferThenExecuteAsyncCallChildFails(t, true)
}

func testGasUsedESDTTransferThenExecuteAsyncCallChildFails(t *testing.T, isLegacy bool) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 5

	var asyncCallType []byte
	var expectedGasUsedByParent uint64
	var expectedGasRemaining uint64
	if !isLegacy {
		asyncCallType = NewAsyncCallType
		expectedGasUsedByParent =
			testConfig.GasUsedByParent +
				testConfig.GasProvidedToChild +
				testConfig.GasLockCost +
				testConfig.GasToLock -
				testConfig.GasUsedByChild
		expectedGasRemaining =
			testConfig.GasProvided -
				expectedGasUsedByParent
	} else {
		asyncCallType = LegacyAsyncCallType
		expectedGasRemaining = uint64(50)
		expectedGasUsedByParent = testConfig.GasProvided - expectedGasRemaining
	}

	expectedTransferFromParentToChild := txDataBuilder.NewBuilder()
	expectedTransferFromParentToChild.TransferESDT(string(testcommon.ESDTTestTokenName), int64(testConfig.ESDTTokensToTransfer))

	expectedTransfers := make([]testcommon.TransferEntry, 0)
	expectedTransfers = append(expectedTransfers,
		testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildAddress, 1).
			WithData(expectedTransferFromParentToChild.ToBytes()).
			WithGasLimit(0).
			WithGasLocked(0).
			WithCallType(vm.AsynchronousCall).
			WithValue(big.NewInt(0)))

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndAsyncCallChild, contracts.SimpleCallbackMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.FailChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("fail"), asyncCallType).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasRemaining(expectedGasRemaining).
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.ChildAddress, 0)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, uint64(0), childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransfer_ThenExecuteAsyncCall_CallbackFails(t *testing.T) {
	testGasUsedESDTTransferThenExecuteAsyncCallCallbackFails(t, false)
}

func TestGasUsed_Legacy_ESDTTransfer_ThenExecuteAsyncCall_CallbackFails(t *testing.T) {
	testGasUsedESDTTransferThenExecuteAsyncCallCallbackFails(t, true)
}

func testGasUsedESDTTransferThenExecuteAsyncCallCallbackFails(t *testing.T, isLegacy bool) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 5

	var expectedGasUsedByParent uint64
	var expectedRemainingGas uint64

	asyncCallType := LegacyAsyncCallType
	if !isLegacy {
		asyncCallType = NewAsyncCallType
		expectedGasUsedByParent =
			testConfig.GasUsedByParent +
				testConfig.GasProvidedToChild +
				testConfig.GasLockCost +
				testConfig.GasToLock -
				testConfig.GasUsedByChild
		expectedRemainingGas =
			testConfig.GasProvided -
				(expectedGasUsedByParent + testConfig.GasUsedByChild)
	} else {
		expectedGasUsedByParent =
			testConfig.GasProvided - testConfig.GasUsedByChild
		expectedRemainingGas = 0
	}

	expectedTransferFromParentToChild := txDataBuilder.NewBuilder()
	expectedTransferFromParentToChild.TransferESDT(string(testcommon.ESDTTestTokenName), int64(testConfig.ESDTTokensToTransfer))

	expectedTransfers := make([]testcommon.TransferEntry, 0)
	expectedTransfers = append(expectedTransfers,
		testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildAddress, 1).
			WithData(expectedTransferFromParentToChild.ToBytes()).
			WithGasLimit(0).
			WithGasLocked(0).
			WithCallType(vm.AsynchronousCall).
			WithValue(big.NewInt(0)))

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecESDTTransferAndAsyncCallChild, contracts.CallBackParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasChildMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("wasteGas"), asyncCallType).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.ChildAddress, testConfig.GasUsedByChild).
				GasRemaining(expectedRemainingGas).
				Transfers(expectedTransfers...)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer, childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransferInCallback(t *testing.T) {
	testGasUsedESDTTransferInCallback(t, false, 2)
}

func TestGasUsed_Legacy_ESDTTransferInCallback(t *testing.T) {
	testGasUsedESDTTransferInCallback(t, true, 2)
}

func testGasUsedESDTTransferInCallback(t *testing.T, isLegacy bool, numOfTransfersInChild int) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.GasProvidedToChild += 20000
	testConfig.GasProvided += 40000
	testConfig.ESDTTokensToTransfer = 5
	testConfig.CallbackESDTTokensToTransfer = 2

	asyncCallType := LegacyAsyncCallType
	if !isLegacy {
		asyncCallType = NewAsyncCallType
	}

	expectedTransferFromParentToChild := txDataBuilder.NewBuilder()
	expectedTransferFromParentToChild.TransferESDT(string(testcommon.ESDTTestTokenName), int64(testConfig.ESDTTokensToTransfer))

	expectedTransferFromChildToParent := txDataBuilder.NewBuilder()
	expectedTransferFromChildToParent.TransferESDT(string(testcommon.ESDTTestTokenName), int64(testConfig.CallbackESDTTokensToTransfer))

	expectedTransfers := make([]testcommon.TransferEntry, 0)
	expectedLogs := make([]vmcommon.LogEntry, 0)

	expectedTransfers = append(expectedTransfers,
		testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildAddress, 1).
			WithData(expectedTransferFromParentToChild.ToBytes()).
			WithGasLimit(0).
			WithGasLocked(0).
			WithCallType(vm.AsynchronousCall).
			WithValue(big.NewInt(0)))
	expectedLogs = append(expectedLogs,
		vmcommon.LogEntry{
			Identifier: []byte("ESDTTransfer"),
			Address:    testcommon.ParentAddress,
			Topics:     [][]byte{testcommon.ESDTTestTokenName, {}, big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(), testcommon.ChildAddress},
			Data: vmcommon.FormatLogDataForCall(
				"AsyncCall",
				"ESDTTransfer",
				[][]byte{
					testcommon.ESDTTestTokenName,
					big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(),
					[]byte("transferESDTToParent"),
					big.NewInt(int64(testConfig.CallbackESDTTokensToTransfer)).Bytes()}),
		})

	for transfer := 0; transfer < numOfTransfersInChild; transfer++ {
		expectedTransfers = append(expectedTransfers,
			testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ParentAddress, uint32(2+transfer)).
				WithData(expectedTransferFromChildToParent.ToBytes()).
				WithGasLimit(0).
				WithGasLocked(0).
				WithCallType(vm.DirectCall).
				WithValue(big.NewInt(0)))
		expectedLogs = append(expectedLogs,
			vmcommon.LogEntry{
				Identifier: []byte("ESDTTransfer"),
				Address:    testcommon.ChildAddress,
				Topics:     [][]byte{testcommon.ESDTTestTokenName, {}, big.NewInt(int64(testConfig.CallbackESDTTokensToTransfer)).Bytes(), testcommon.ParentAddress},
				Data: vmcommon.FormatLogDataForCall(
					"BackTransfer",
					"ESDTTransfer",
					[][]byte{
						testcommon.ESDTTestTokenName,
						big.NewInt(int64(testConfig.CallbackESDTTokensToTransfer)).Bytes()}),
			})
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithCodeMetadata([]byte{0, vmcommon.MetadataPayable}).
				WithMethods(contracts.ExecESDTTransferAndAsyncCallChild, contracts.SimpleCallbackMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ESDTTransferToParentMockNoReturnData),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("transferESDTToParent"), asyncCallType, []byte{byte(numOfTransfersInChild)}).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok().
				Transfers(expectedTransfers...).
				ReturnData(
					[]byte(testcommon.ESDTTestTokenName),
					big.NewInt(int64(testConfig.CallbackESDTTokensToTransfer)).Bytes()).
				Logs(expectedLogs...)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer+uint64(numOfTransfersInChild)*testConfig.CallbackESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer-uint64(numOfTransfersInChild)*testConfig.CallbackESDTTokensToTransfer, childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransferInCallbackAndTryNewAsync(t *testing.T) {
	testGasUsedESDTTransferInCallbackAndTryNewAsync(t, false)
}

func TestGasUsed_Legacy_ESDTTransferInCallbackAndTryNewAsync(t *testing.T) {
	testGasUsedESDTTransferInCallbackAndTryNewAsync(t, true)
}

func testGasUsedESDTTransferInCallbackAndTryNewAsync(t *testing.T, isLegacy bool) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.GasProvided += 4000
	testConfig.GasProvidedToChild += 2000

	testConfig.ESDTTokensToTransfer = 5
	testConfig.CallbackESDTTokensToTransfer = 1

	var expectedGasUsedByParent uint64
	var expectedRemainingGas uint64

	asyncCallType := LegacyAsyncCallType
	if !isLegacy {
		asyncCallType = NewAsyncCallType
		expectedGasUsedByParent =
			testConfig.GasUsedByParent +
				testConfig.GasProvidedToChild +
				testConfig.GasLockCost +
				testConfig.GasToLock -
				(testConfig.GasUsedByChild + 1)
		expectedRemainingGas =
			testConfig.GasProvided -
				(expectedGasUsedByParent + testConfig.GasUsedByChild + 1)
	} else {
		expectedGasUsedByParent =
			testConfig.GasProvided - (testConfig.GasUsedByChild + 1)
		expectedRemainingGas = 0
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithCodeMetadata([]byte{0, vmcommon.MetadataPayable}).
				WithMethods(contracts.ExecESDTTransferAndAsyncCallChild, contracts.SimpleCallbackMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ESDTTransferToParentAndNewAsyncFromCallbackMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("transferESDTToParent"), asyncCallType).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(testcommon.ParentAddress, expectedGasUsedByParent).
				GasUsed(testcommon.ChildAddress, testConfig.GasUsedByChild+1 /* ESDTTransfer */).
				GasRemaining(expectedRemainingGas)

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer+testConfig.CallbackESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer-testConfig.CallbackESDTTokensToTransfer, childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_ESDTTransfer_CallbackFail(t *testing.T) {
	testGasUsedESDTTransferCallbackFail(t, false)
}

func TestGasUsed_Legacy_ESDTTransfer_CallbackFail(t *testing.T) {
	testGasUsedESDTTransferCallbackFail(t, true)
}

func testGasUsedESDTTransferCallbackFail(t *testing.T, isLegacy bool) {
	var parentAccount *worldmock.Account
	initialESDTTokenBalance := uint64(100)

	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 5
	testConfig.CallbackESDTTokensToTransfer = 2

	asyncCallType := LegacyAsyncCallType
	if !isLegacy {
		asyncCallType = NewAsyncCallType
		testConfig.GasProvided += 4000
		testConfig.GasProvidedToChild += 2000
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithCodeMetadata([]byte{0, vmcommon.MetadataPayable}).
				WithMethods(contracts.ExecESDTTransferAndAsyncCallChild, contracts.SimpleCallbackMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ESDTTransferToParentCallbackWillFail),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execESDTTransferAndAsyncCall").
			WithArguments(testcommon.ChildAddress, []byte("ESDTTransfer"), []byte("transferESDTToParent"), asyncCallType).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			parentAccount = world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = parentAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, initialESDTTokenBalance)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				HasRuntimeErrors("callback failed intentionally")

			parentESDTBalance, _ := parentAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, initialESDTTokenBalance-testConfig.ESDTTokensToTransfer+testConfig.CallbackESDTTokensToTransfer, parentESDTBalance)

			childAccount := world.AcctMap.GetAccount(testcommon.ChildAddress)
			childESDTBalance, _ := childAccount.GetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0)
			require.Equal(t, testConfig.ESDTTokensToTransfer-testConfig.CallbackESDTTokensToTransfer, childESDTBalance)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCall_Groups(t *testing.T) {
	testConfig := makeTestConfig()
	testConfig.GasProvided = 10_000
	testConfig.GasLockCost = 10
	testConfig.GasProvidedToCallback = 60

	asyncGroupCallbackEnabled := false
	asyncContextCallbackEnabled := false
	expectedReturnData := make([][]byte, 0)
	for _, groupConfig := range contracts.AsyncGroupsConfig {
		groupName := groupConfig[0]
		for g := 1; g < len(groupConfig); g++ {
			functionReturnData := groupConfig[g] + testcommon.TestReturnDataSuffix
			expectedReturnData = append(expectedReturnData, []byte(functionReturnData))
			expectedReturnData = append(expectedReturnData, []byte(testcommon.TestCallbackPrefix+functionReturnData))
		}
		if asyncGroupCallbackEnabled {
			expectedReturnData = append(expectedReturnData, []byte(testcommon.TestCallbackPrefix+groupName+testcommon.TestReturnDataSuffix))
		}
	}
	if asyncContextCallbackEnabled {
		expectedReturnData = append(expectedReturnData, []byte(testcommon.TestContextCallbackFunction+testcommon.TestReturnDataSuffix))
	}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ForwardAsyncCallMultiGroupsMock, contracts.CallBackMultiGroupsMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ChildAsyncMultiGroupsMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("forwardMultiGroupAsyncCall").
			WithArguments(testcommon.ChildAddress).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Print().
				ReturnDataDoesNotContain([]byte("out of gas")).
				ReturnData(expectedReturnData...)
		})
	assert.Nil(t, err)
}

func TestGasUsed_TransferAndExecute_CrossShard(t *testing.T) {
	testConfig := makeTestConfig()

	noOfTransfers := 3

	childContracts := []testcommon.MockTestSmartContract{
		testcommon.CreateMockContractOnShard(testcommon.ParentAddress, 0).
			WithBalance(testConfig.ParentBalance).
			WithConfig(testConfig).
			WithMethods(contracts.TransferAndExecute),
	}

	startShard := 1
	for transfer := 0; transfer < noOfTransfers; transfer++ {
		childContracts = append(childContracts,
			testcommon.CreateMockContractOnShard(contracts.GetChildAddressForTransfer(transfer), uint32(startShard+transfer)).
				WithBalance(0).
				WithConfig(testConfig).
				WithCodeMetadata([]byte{0, vmcommon.MetadataPayable}).
				WithMethods(contracts.WasteGasChildMock))
	}

	expectedTransfers := make([]testcommon.TransferEntry, 0)
	expectedLogs := make([]vmcommon.LogEntry, 0)
	for transfer := 0; transfer < noOfTransfers; transfer++ {
		expectedTransfer := testcommon.CreateTransferEntry(testcommon.ParentAddress, contracts.GetChildAddressForTransfer(transfer), uint32(transfer+1)).
			WithData(big.NewInt(int64(transfer)).Bytes()).
			WithGasLimit(testConfig.GasProvidedToChild).
			WithCallType(vm.DirectCall).
			WithValue(big.NewInt(testConfig.TransferFromParentToChild))
		expectedTransfers = append(expectedTransfers, expectedTransfer)
		if transfer == 0 {
			expectedLog := vmcommon.LogEntry{
				Address: testcommon.ParentAddress,
				Topics: [][]byte{
					big.NewInt(testConfig.TransferFromParentToChild).Bytes(),
					contracts.GetChildAddressForTransfer(transfer)},
				Data:       [][]byte{[]byte("DirectCall"), []byte("")},
				Identifier: []byte("transferValueOnly"),
			}
			expectedLogs = append(expectedLogs, expectedLog)
		} else {
			expectedLog := vmcommon.LogEntry{
				Address: testcommon.ParentAddress,
				Topics: [][]byte{
					big.NewInt(testConfig.TransferFromParentToChild).Bytes(),
					contracts.GetChildAddressForTransfer(transfer)},
				Data:       [][]byte{[]byte("TransferAndExecute"), big.NewInt(int64(transfer)).Bytes()},
				Identifier: []byte("transferValueOnly"),
			}
			expectedLogs = append(expectedLogs, expectedLog)
		}
	}

	gasRemaining := testConfig.GasProvided - testConfig.GasUsedByParent - uint64(noOfTransfers)*testConfig.GasProvidedToChild

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			childContracts...,
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.UserAddress).
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction(contracts.TransferAndExecuteFuncName).
			WithArguments(big.NewInt(int64(noOfTransfers)).Bytes()).
			WithCallType(vm.DirectCall).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok().
				GasUsed(testcommon.ParentAddress, testConfig.GasUsedByParent).
				GasRemaining(gasRemaining).
				ReturnData(contracts.TransferAndExecuteReturnData).
				Transfers(expectedTransfers...).
				Logs(expectedLogs...)
		})
	assert.Nil(t, err)
}

func TestGasUsed_AsyncCallManaged_Mocks(t *testing.T) {
	testConfig := makeTestConfig()
	startValue := uint64(3000)
	outOfGasValue := uint64(150)
	stopValue := uint64(100)
	decrement := uint64(1)

	tester := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.GasMismatchAsyncCallParentMock, contracts.GasMismatchCallBackParentMock),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(contracts.GasMismatchAsyncCallChildMock),
		).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
		})

	for gasLimit := startValue; gasLimit >= stopValue; gasLimit -= decrement {

		_, err := tester.WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(gasLimit).
			WithFunction("gasMismatchParent").
			Build()).
			AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
				if gasLimit > outOfGasValue {
					verify.
						Ok()
				} else {
					verify.
						OutOfGas()
				}
			})
		assert.Nil(t, err)
	}
}

func TestGasUsed_AsyncCallManaged(t *testing.T) {
	startValue := uint64(5000000)
	outOfGasValue := uint64(5300000)
	stopValue := uint64(3000000)
	decrement := uint64(1000)

	gasSchedule, err := gasSchedules.LoadGasScheduleConfig(gasSchedules.GetV4())
	require.Nil(t, err)

	tester := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("async-call-parent-managed", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("async-call-child-managed", "../../")).
				WithBalance(1000),
		).
		WithGasSchedule(gasSchedule)

	for gasLimit := startValue; gasLimit >= stopValue; gasLimit -= decrement {
		tester.WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("foo").
			WithGasProvided(gasLimit).
			WithArguments(testcommon.ChildAddress).
			Build()).
			AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
				if gasLimit > outOfGasValue {
					verify.Ok()
				} else {
					verify.OutOfGas()
				}
			})
	}
}

func TestGasUsed_Async_CallbackWithOnSameContext(t *testing.T) {
	testConfig := makeTestConfig()
	testConfig.SuccessCallback = "callBack"
	testConfig.ErrorCallback = "callBack"
	testConfig.GasProvided = 1000

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithOwnerAddress(testcommon.UserAddress).
				WithMethods(contracts.PerformAsyncCallParentMock, contracts.CallbackWithOnSameContext),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithOwnerAddress(testcommon.UserAddress2).
				WithMethods(contracts.TransferToThirdPartyAsyncChildMock, contracts.ExecutedOnSameContextByCallback),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("performAsyncCall").
			WithArguments([]byte{0}).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
			setAsyncCosts(host, testConfig.GasLockCost)
			world.AcctMap.CreateAccount(testcommon.UserAddress, world)
			world.AcctMap.CreateAccount(testcommon.UserAddress2, world)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok().
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					// overriden by ExecutedOnSameContextByCallback called from CallbackWithOnSameContext
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.OriginalCallerParent).WithValue(testcommon.UserAddress),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.OriginalCallerChild).WithValue(testcommon.UserAddress),
				)
		})
	assert.Nil(t, err)
}

func Test_DifferentVM_ExecuteOnDestCtx(t *testing.T) {
	testConfig := makeTestConfig()

	fakeVMType, _ := hex.DecodeString("beaf")
	childAddress, _ := hex.DecodeString("0000000000000000beaf00000000000022cd8429ce92f8973bba2a9fb51e0eb3a1")

	world := worldmock.NewMockWorld()
	vmOutput := vmhost.MakeEmptyVMOutput()
	vmhost.AddNewOutputAccountWithSender(vmOutput,
		testcommon.ThirdPartyAddress,
		testcommon.ParentAddress,
		testConfig.TransferToThirdParty,
		[]byte("test"))
	vmhost.AddNewOutputAccount(vmOutput,
		testcommon.ParentAddress,
		-testConfig.TransferToThirdParty,
		nil)
	world.OtherVMOutputMap[string(fakeVMType)] = vmOutput

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.ExecOnDestCtxParentMock, contracts.WasteGasParentMock),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("execOnDestCtx").
			WithArguments(childAddress, []byte("wasteGas"), big.NewInt(2).Bytes()).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResultsWithWorld(world, true, nil, nil, func(startNode *testcommon.TestCallNode, world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier, expectedErrorsForRound []string) {
			verify.Ok().
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte("test")).
						WithValue(big.NewInt(testConfig.TransferToThirdParty)),
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 2).
						WithData([]byte("test")).
						WithValue(big.NewInt(testConfig.TransferToThirdParty)),
				)
		})

	if err != nil {
		t.Error(err)
	}
}

func TestGasUsed_MockCreateContract(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.InitFunctionMock, contracts.WasteGasParentMock)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("wasteGas").
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndCreateAndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte(vmhost.InitFunctionName))
		})
	assert.Nil(t, err)
}

func TestGasUsed_MockUpgradeContract(t *testing.T) {
	testConfig := makeTestConfig()

	codeMetadata := []byte{vmcommon.MetadataUpgradeable, 0}

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithOwnerAddress(testcommon.UserAddress).
				WithCodeMetadata(codeMetadata).
				WithMethods(contracts.UpgradeFunctionMock, contracts.WasteGasParentMock)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction(vmhost.UpgradeFunctionName).
			WithArguments(testcommon.ParentAddress, codeMetadata).
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte(vmhost.UpgradeFunctionName))
		})
	assert.Nil(t, err)
}

type MockClaimBuiltin struct {
	testcommon.MockBuiltin
	AmountToGive int64
	GasCost      uint64
}

var amountToGiveByBuiltinClaim = int64(42)

func createMockBuiltinFunctions(tb testing.TB, host vmhost.VMHost, world *worldmock.MockWorld) {
	err := world.InitBuiltinFunctions(host.GetGasScheduleMap())
	require.Nil(tb, err)

	mockClaimBuiltin := &MockClaimBuiltin{
		AmountToGive: amountToGiveByBuiltinClaim,
		GasCost:      gasUsedByBuiltinClaim,
	}

	_ = world.BuiltinFuncs.Container.Add("builtinClaim", &testcommon.MockBuiltin{
		ProcessBuiltinFunctionCall: func(acntSnd, _ vmcommon.UserAccountHandler, vmInput *vmcommon.ContractCallInput) (*vmcommon.VMOutput, error) {
			vmOutput := testcommon.MakeEmptyVMOutput()
			testcommon.AddNewOutputTransfer(
				vmOutput,
				1,
				nil,
				acntSnd.AddressBytes(),
				mockClaimBuiltin.AmountToGive,
				nil)
			vmOutput.GasRemaining = vmInput.GasProvided - mockClaimBuiltin.GasCost
			vmOutput.Logs = []*vmcommon.LogEntry{
				{
					Identifier: []byte(core.BuiltInFunctionClaimDeveloperRewards),
					Address:    acntSnd.AddressBytes(),
					Topics:     [][]byte{big.NewInt(mockClaimBuiltin.AmountToGive).Bytes()},
				},
			}
			return vmOutput, nil
		},
	})

	_ = world.BuiltinFuncs.Container.Add("builtinFail", &testcommon.MockBuiltin{
		ProcessBuiltinFunctionCall: func(acntSnd, _ vmcommon.UserAccountHandler, vmInput *vmcommon.ContractCallInput) (*vmcommon.VMOutput, error) {
			return nil, errors.New("whatdidyoudo")
		},
	})

	err = world.BuiltinFuncs.Container.Add("sendMessage", &testcommon.MockBuiltin{
		ProcessBuiltinFunctionCall: func(acntSnd, acntRecv vmcommon.UserAccountHandler, vmInput *vmcommon.ContractCallInput) (*vmcommon.VMOutput, error) {
			vmOutput := testcommon.MakeEmptyVMOutput()
			if acntRecv != nil {
				testcommon.AddFinishData(vmOutput, []byte("ok"))
				vmOutput.GasRemaining = vmInput.GasProvided - mockClaimBuiltin.GasCost
				return vmOutput, nil
			}

			numberOfTransfers := 1
			args := vmInput.Arguments
			if len(args) > 0 {
				numberOfTransfers = int(big.NewInt(0).SetBytes(args[0]).Int64())
			}

			for transfer := 1; transfer <= numberOfTransfers; transfer++ {
				account := testcommon.AddNewOutputTransfer(
					vmOutput,
					uint32(transfer),
					acntSnd.AddressBytes(),
					vmInput.RecipientAddr,
					0,
					[]byte("message"),
				)
				account.OutputTransfers[0].GasLimit = vmInput.GasProvided - mockClaimBuiltin.GasCost
			}
			vmOutput.GasRemaining = 0
			return vmOutput, nil
		},
	})
	assert.Nil(tb, err)

	host.SetBuiltInFunctionsContainer(world.BuiltinFuncs.Container)
}

func setZeroCodeCosts(host vmhost.VMHost) {
	host.Metering().GasSchedule().BaseOperationCost.CompilePerByte = 0
	host.Metering().GasSchedule().BaseOperationCost.AoTPreparePerByte = 0
	host.Metering().GasSchedule().BaseOperationCost.GetCode = 0
	host.Metering().GasSchedule().BaseOperationCost.StorePerByte = 0
	host.Metering().GasSchedule().BaseOperationCost.DataCopyPerByte = 0
	host.Metering().GasSchedule().BaseOperationCost.PersistPerByte = 0
	host.Metering().GasSchedule().BaseOperationCost.ReleasePerByte = 0
	host.Metering().GasSchedule().BaseOpsAPICost.SignalError = 0
	host.Metering().GasSchedule().BaseOpsAPICost.ExecuteOnSameContext = 0
	host.Metering().GasSchedule().BaseOpsAPICost.ExecuteOnDestContext = 0
	host.Metering().GasSchedule().BaseOpsAPICost.StorageLoad = 0
	host.Metering().GasSchedule().BaseOpsAPICost.StorageStore = 0
	host.Metering().GasSchedule().BaseOpsAPICost.TransferValue = 0
	host.Metering().GasSchedule().BaseOpsAPICost.CreateContract = 0
	host.Metering().GasSchedule().DynamicStorageLoad.MinGasCost = 0
	host.Metering().GasSchedule().DynamicStorageLoad.Linear = 0
	host.Metering().GasSchedule().DynamicStorageLoad.Constant = 0
	host.Metering().GasSchedule().DynamicStorageLoad.Quadratic = 0
}

func setAsyncCosts(host vmhost.VMHost, gasLockCost uint64) {
	host.Metering().GasSchedule().BaseOpsAPICost.CreateAsyncCall = 0
	host.Metering().GasSchedule().BaseOpsAPICost.SetAsyncCallback = 0
	host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallStep = 0
	host.Metering().GasSchedule().BaseOpsAPICost.GetCallbackClosure = 0
	host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = gasLockCost
}

func computeReturnDataForCallback(returnCode vmcommon.ReturnCode, returnData [][]byte) []byte {
	builtReturnData := txDataBuilder.NewBuilder()
	builtReturnData.Func("<callback>")
	builtReturnData.Bytes([]byte{})
	builtReturnData.Bytes([]byte{})
	builtReturnData.Bytes([]byte{})
	builtReturnData.Bytes([]byte{})
	builtReturnData.Int(int(returnCode))
	for _, data := range returnData {
		builtReturnData.Bytes(data)
	}
	return builtReturnData.ToBytes()
	// TODO(check) commented code

	// retCode := string(big.NewInt(int64(returnCode)).Bytes())
	// retData := []byte("@" + hex.EncodeToString(prevTxHash))
	// retData = append(retData, []byte("@"+retCode)...)
	// for _, data := range returnData {
	// 	retData = append(retData, []byte("@"+hex.EncodeToString(data))...)
	// }
	// return retData
}
