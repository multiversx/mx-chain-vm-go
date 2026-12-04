package hostCoretest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	logger "github.com/multiversx/mx-chain-logger-go"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	executorwrapper "github.com/multiversx/mx-chain-vm-go/executor/wrapper"
	vmMath "github.com/multiversx/mx-chain-vm-go/math"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/mock/contracts"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/testcommon/testexecutor"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
	"github.com/multiversx/mx-chain-vm-go/wasmer2"
	twoscomplement "github.com/multiversx/mx-components-big-int/twos-complement"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var counterKey = []byte("COUNTER")
var WASMLocalsLimit = uint64(4000)
var maxUint8AsInt = math.MaxUint8
var newAddress = testcommon.MakeTestSCAddress("new smartcontract")
var mBufferKey = []byte("mBuffer")
var managedBuffer = []byte{0xff, 0x2a, 0x26, 0x5f, 0x8b, 0xcb, 0xdc, 0xaf,
	0xd5, 0x85, 0x19, 0x14, 0x1e, 0x57, 0x81, 0x24,
	0xcb, 0x40, 0xd6, 0x4a, 0x50, 0x1f, 0xba, 0x9c,
	0x11, 0x84, 0x7b, 0x28, 0x96, 0x5b, 0xc7, 0x37,
	0xd5, 0x85, 0x19, 0x14, 0x1e, 0x57, 0x81, 0x24,
	0xcb, 0x40, 0xd6, 0x4a, 0x50, 0x1f, 0xba, 0x9c,
	0x11, 0x84, 0x7b, 0x28, 0x96, 0x5b, 0xc7, 0x37,
	0xd5, 0x85, 0x19, 0x14, 0x1e, 0x57, 0x81, 0x24}

var UniqueCodeHash = []byte{1}

const (
	get                     = "get"
	increment               = "increment"
	callRecursive           = "callRecursive"
	parentCallsChild        = "parentCallsChild"
	parentPerformAsyncCall  = "parentPerformAsyncCall"
	parentFunctionChildCall = "parentFunctionChildCall"
)

func init() {
	testcommon.ParentCompilationCostSameCtx = uint64(len(testcommon.GetTestSCCode("exec-same-ctx-parent", "../../", "../../../")))
	testcommon.ChildCompilationCostSameCtx = uint64(len(testcommon.GetTestSCCode("exec-same-ctx-child", "../../", "../../../")))

	testcommon.ParentCompilationCostDestCtx = uint64(len(testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../", "../../../")))
	testcommon.ChildCompilationCostDestCtx = uint64(len(testcommon.GetTestSCCode("exec-dest-ctx-child", "../../", "../../../")))
}

func TestSCMem(t *testing.T) {
	testString := "this is some random string of bytes"
	returnData := [][]byte{
		[]byte(testString),
		{35},
	}
	for _, c := range testString {
		returnData = append(returnData, []byte{byte(c)})
	}

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("misc", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(100000).
			WithFunction("iterate_over_byte_array").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(returnData...)
		})
}

func TestExecution_DeployNewAddressErr(t *testing.T) {
	errNewAddress := errors.New("new address error")

	input := testcommon.CreateTestContractCreateInputBuilder().
		WithGasProvided(1000).
		WithContractCode([]byte("contract")).
		Build()

	testcommon.BuildInstanceCreatorTest(t).
		WithInput(input).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(address []byte) (vmcommon.UserAccountHandler, error) {
				require.Equal(t, input.CallerAddr, address)
				return &contextmock.StubAccount{}, nil
			}
			stubBlockchainHook.NewAddressCalled = func(creatorAddress []byte, nonce uint64, vmType []byte) ([]byte, error) {
				require.Equal(t, input.CallerAddr, creatorAddress)
				require.Equal(t, uint64(0), nonce)
				require.Equal(t, testcommon.DefaultVMType, vmType)
				return nil, errNewAddress
			}
		}).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage(errNewAddress.Error())
		})
}

func TestExecution_DeployOutOfGas(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(8).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error())
		})
}

func TestExecution_DeployNotWASM(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(9).
			WithContractCode([]byte("not WASM")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_DeployWASM_WrongInit_Wasmer2(t *testing.T) {
	testExecutionDeployWASMWrongInit(t, wasmer2.ExecutorFactory())
}

func testExecutionDeployWASMWrongInit(t *testing.T, executorFactory executor.ExecutorAbstractFactory) {
	testcommon.BuildInstanceCreatorTest(t).
		WithExecutorFactory(executorFactory).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithContractCode(testcommon.GetTestSCCode("init-wrong", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_DeployWASM_WrongMethods(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithContractCode(testcommon.GetTestSCCode("signatures", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func enableEpochsForRawHooksToggle(fixEnabled bool) vmcommon.EnableEpochsHandler {
	base := worldmock.EnableEpochsHandlerStubAllFlags()
	if fixEnabled {
		return base
	}
	return &worldmock.EnableEpochsHandlerStub{
		IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
			if flag == vmhost.VMHardeningV1Flag {
				return false
			}
			return base.IsFlagEnabled(flag)
		},
	}
}

func TestExecution_DeployWASM_Successful(t *testing.T) {
	for _, fixEnabled := range []bool{false, true} {
		expectedGasRemaining := uint64(410)
		if fixEnabled {
			expectedGasRemaining = 409
		}
		input := testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithContractCode(testcommon.GetTestSCCode("init-correct", "../../")).
			WithCallValue(88).
			WithArguments([]byte{0}).
			Build()
		testcommon.BuildInstanceCreatorTest(t).
			WithEnableEpochsHandler(enableEpochsForRawHooksToggle(fixEnabled)).
			WithInput(input).
			WithAddress(newAddress).
			AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
				verify.Ok().
					ReturnData([]byte("init successful")).
					GasRemaining(expectedGasRemaining).
					Nonce([]byte("caller"), 24).
					Code(newAddress, input.ContractCode).
					BalanceDelta(newAddress, 88)
			})
	}
}

func TestExecution_DeployWASM_Popcnt(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments().
			WithContractCode(testcommon.GetTestSCCodeFromWat("init-simple-popcnt", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte{3})
		})
}

func TestExecution_DeployWASM_AtMaximumLocals(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(100000).
			WithCallValue(88).
			WithContractCode(makeBytecodeWithLocals(WASMLocalsLimit)).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok()
		})
}

func TestExecution_DeployWASM_MoreThanMaximumLocals(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithContractCode(makeBytecodeWithLocals(WASMLocalsLimit + 1)).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_DeployWASM_Init_Errors(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments([]byte{1}).
			WithContractCode(testcommon.GetTestSCCode("init-correct", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.UserError()
		})
}

func TestExecution_DeployWASM_Init_InfiniteLoop_Errors(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments([]byte{2}).
			WithContractCode(testcommon.GetTestSCCode("init-correct", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas()
		})
}

func TestExecution_ManyDeployments(t *testing.T) {
	if testing.Short() {
		t.Skip("not a short test")
	}

	ownerNonce := uint64(23)
	numDeployments := 1000

	tester := testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(100000).
			WithCallValue(88).
			WithCallerAddr([]byte("owner")).
			WithContractCode(testcommon.GetTestSCCode("init-simple", "../../")).
			Build()).
		WithAddress(newAddress).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(address []byte) (vmcommon.UserAccountHandler, error) {
				return &contextmock.StubAccount{Nonce: ownerNonce}, nil
			}
			stubBlockchainHook.NewAddressCalled = func(creatorAddress []byte, nonce uint64, vmType []byte) ([]byte, error) {
				ownerNonce++
				return []byte(string(newAddress) + " " + fmt.Sprint(ownerNonce)), nil
			}
		})

	for i := 0; i < numDeployments; i++ {
		tester.AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok()
		})
	}
}

func TestExecution_MultipleInstances_SameVMHooks(t *testing.T) {
	code := testcommon.GetTestSCCode("counter", "../../")

	input := testcommon.DefaultTestContractCallInput()
	input.GasProvided = 1000000
	input.Function = get

	defaultFactory := testexecutor.NewDefaultTestExecutorFactory(t)
	executorFactory := executorwrapper.SimpleWrappedExecutorFactory(defaultFactory)
	host1 := testcommon.NewTestHostBuilder(t).
		WithExecutorFactory(executorFactory).
		WithBlockchainHook(testcommon.BlockchainHookStubForCall(code, nil)).
		Build()
	defer func() {
		host1.Reset()
	}()
	_, _, _, _, runtimeContext1, _, _ := host1.GetContexts()
	runtimeContextMock := contextmock.NewRuntimeContextWrapper(&runtimeContext1)
	host1.SetRuntimeContext(runtimeContextMock)

	for i := 0; i < 5; i++ {
		vmOutput, err := host1.RunSmartContractCall(input)
		verify := testcommon.NewVMOutputVerifier(t, vmOutput, err)
		verify.Ok()
	}

	var vmHooksPtr = make(map[uintptr]bool)
	for _, instance := range executorFactory.LastCreatedExecutor.GetContractInstances(code) {
		vmHooksPtr[instance.GetVMHooksPtr()] = true
	}
	require.False(t, len(vmHooksPtr) > 1)
}

func TestExecution_MultipleVMs_OverlappingDifferentVMHooks(t *testing.T) {
	t.Skip()
	code := testcommon.GetTestSCCode("counter", "../../")

	input := testcommon.DefaultTestContractCallInput()
	input.GasProvided = 1000000
	input.Function = get

	executorFactory1 := executorwrapper.SimpleWrappedExecutorFactory(wasmer2.ExecutorFactory())
	host1 := testcommon.NewTestHostBuilder(t).
		WithExecutorFactory(executorFactory1).
		WithBlockchainHook(testcommon.BlockchainHookStubForCall(code, nil)).
		Build()
	defer func() {
		host1.Reset()
	}()
	_, _, _, _, runtimeContext1, _, _ := host1.GetContexts()
	runtimeContextMock := contextmock.NewRuntimeContextWrapper(&runtimeContext1)
	host1.SetRuntimeContext(runtimeContextMock)

	executorFactory2 := executorwrapper.SimpleWrappedExecutorFactory(wasmer2.ExecutorFactory())
	host2 := testcommon.NewTestHostBuilder(t).
		WithExecutorFactory(executorFactory2).
		WithBlockchainHook(testcommon.BlockchainHookStubForCall(code, nil)).
		Build()
	defer func() {
		host2.Reset()
	}()
	_, _, _, _, runtimeContext2, _, _ := host2.GetContexts()
	runtimeContextMock = contextmock.NewRuntimeContextWrapper(&runtimeContext2)
	host2.SetRuntimeContext(runtimeContextMock)

	runNContractsForHostAndVerify(t, host2, input, 5)
	runNContractsForHostAndVerify(t, host1, input, 5)
	runNContractsForHostAndVerify(t, host2, input, maxUint8AsInt+1)

	var host1VMHooksPtr = make(map[uintptr]bool)
	for _, instance := range executorFactory1.LastCreatedExecutor.GetContractInstances(code) {
		host1VMHooksPtr[instance.GetVMHooksPtr()] = true
	}
	for _, instance := range executorFactory2.LastCreatedExecutor.GetContractInstances(code) {
		_, found := host1VMHooksPtr[instance.GetVMHooksPtr()]
		require.False(t, found)
	}
}

func TestExecution_MultipleVMs_CleanInstanceWhileOthersAreRunning(t *testing.T) {
	code := testcommon.GetTestSCCode("counter", "../../")

	input := testcommon.DefaultTestContractCallInput()
	input.GasProvided = 1000000
	input.Function = get

	interHostsChan := make(chan string)
	host1Chan := make(chan string)

	host1 := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(testcommon.BlockchainHookStubForCall(code, nil)).
		Build()
	defer func() {
		host1.Reset()
	}()
	_, _, _, _, runtimeContext1, _, _ := host1.GetContexts()
	runtimeContextMock := contextmock.NewRuntimeContextWrapper(&runtimeContext1)
	runtimeContextMock.FunctionNameCheckedFunc = func() (string, error) {
		interHostsChan <- "waitForHost2"
		return runtimeContextMock.GetWrappedRuntimeContext().FunctionNameChecked()
	}
	host1.SetRuntimeContext(runtimeContextMock)

	host2 := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(testcommon.BlockchainHookStubForCall(code, nil)).
		Build()
	defer func() {
		host2.Reset()
	}()
	_, _, _, _, runtimeContext2, _, _ := host2.GetContexts()
	runtimeContextMock = contextmock.NewRuntimeContextWrapper(&runtimeContext2)
	runtimeContextMock.FunctionNameCheckedFunc = func() (string, error) {
		// wait to make sure host1 is running also
		<-interHostsChan
		// wait for host1 to finish
		<-interHostsChan
		return runtimeContextMock.GetWrappedRuntimeContext().FunctionNameChecked()
	}
	host2.SetRuntimeContext(runtimeContextMock)

	var vmOutput1 *vmcommon.VMOutput
	var err1 error
	go func() {
		vmOutput1, err1 = host1.RunSmartContractCall(input)
		interHostsChan <- "finish"
		host1Chan <- "finish"
	}()

	vmOutput2, err2 := host2.RunSmartContractCall(input)

	<-host1Chan

	verify1 := testcommon.NewVMOutputVerifier(t, vmOutput1, err1)
	verify1.Ok()

	verify2 := testcommon.NewVMOutputVerifier(t, vmOutput2, err2)
	verify2.Ok()
}

func TestExecution_Deploy_DisallowFloatingPoint(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments([]byte{2}).
			WithContractCode(testcommon.GetTestSCCode("num-with-fp", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_DeployWASM_GasValidation(t *testing.T) {
	for _, fixEnabled := range []bool{false, true} {
		var gasProvided uint64
		gasUsedByDeployment := uint64(590)
		if fixEnabled {
			gasUsedByDeployment = 591
		}

		inputBuilder := testcommon.CreateTestContractCreateInputBuilder().
			WithContractCode(testcommon.GetTestSCCode("init-correct", "../../")).
			WithCallValue(88).
			WithArguments([]byte{0})

		testCase := testcommon.BuildInstanceCreatorTest(t).
			WithEnableEpochsHandler(enableEpochsForRawHooksToggle(fixEnabled)).
			WithAddress(newAddress)

		gasProvided = math.MaxUint64
		inputBuilder.WithGasProvided(gasProvided)
		testCase.WithInput(inputBuilder.Build())
		_, _, err := testCase.RunTest(true)
		require.ErrorIs(t, err, vmhost.ErrInvalidGasProvided)

		gasProvided = math.MaxInt64 + 1
		inputBuilder.WithGasProvided(gasProvided)
		testCase.WithInput(inputBuilder.Build())
		_, _, err = testCase.RunTest(true)
		require.ErrorIs(t, err, vmhost.ErrInvalidGasProvided)

		gasProvided = math.MaxInt64
		input := inputBuilder.WithGasProvided(gasProvided).Build()
		testCase.WithInput(input)
		testCase.AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte("init successful")).
				GasRemaining(gasProvided-gasUsedByDeployment).
				Nonce([]byte("caller"), 24).
				Code(newAddress, input.ContractCode).
				BalanceDelta(newAddress, 88)
		})

		gasProvided = uint64(1000)
		input = inputBuilder.WithGasProvided(gasProvided).Build()
		testCase.WithInput(input)
		testCase.AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte("init successful")).
				GasRemaining(gasProvided-gasUsedByDeployment).
				Nonce([]byte("caller"), 24).
				Code(newAddress, input.ContractCode).
				BalanceDelta(newAddress, 88)
		})
	}
}

func TestExecution_SingleContract_GasValidation(t *testing.T) {
	testConfig := makeTestConfig()

	inputBuilder := testcommon.CreateTestContractCallInputBuilder().
		WithRecipientAddr(testcommon.ParentAddress).
		WithFunction("wasteGas")

	testCase := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasParentMock)).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		})

	testConfig.GasProvided = math.MaxUint64
	inputBuilder.WithGasProvided(testConfig.GasProvided)
	testCase.WithInput(inputBuilder.Build())
	_, _, err := testCase.RunTest(nil, true, testcommon.RunTest)
	require.ErrorIs(t, err, vmhost.ErrInvalidGasProvided)

	testConfig.GasProvided = math.MaxInt64 + 1
	inputBuilder.WithGasProvided(testConfig.GasProvided)
	testCase.WithInput(inputBuilder.Build())
	_, _, err = testCase.RunTest(nil, true, testcommon.RunTest)
	require.ErrorIs(t, err, vmhost.ErrInvalidGasProvided)

	testConfig.GasProvided = math.MaxInt64
	inputBuilder.WithGasProvided(testConfig.GasProvided)
	testCase.WithInput(inputBuilder.Build())
	_, _ = testCase.AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
		verify.Ok().
			GasUsed(testcommon.ParentAddress, testConfig.GasUsedByParent).
			GasRemaining(testConfig.GasProvided - testConfig.GasUsedByParent)
	})
}

func TestExecution_CallGetUserAccountErr(t *testing.T) {
	errGetAccount := errors.New("get code error")
	testcommon.BuildInstanceCallTest(t).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(address []byte) (vmcommon.UserAccountHandler, error) {
				return nil, errGetAccount
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractNotFound().
				ReturnMessage(vmhost.ErrContractNotFound.Error())
		})
}

func TestExecution_NotEnoughGasForGetCode(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(0).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error())
		})
}

func TestExecution_CallOutOfGas(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("counter", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(0).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error())
		})
}

func TestExecution_CallWasmerError(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode([]byte("not WASM"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(increment).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_ChangeWasmerOpcodeCosts(t *testing.T) {
	contractCode := testcommon.GetTestSCCode("misc", "../../")

	log := logger.GetOrCreate("vm/test")

	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(testcommon.BlockchainHookStubForCall(contractCode, big.NewInt(0))).
		Build()
	defer func() {
		host.Reset()
	}()
	gasSchedule := host.GetGasScheduleMap()

	input := testcommon.CreateTestContractCallInputBuilder().
		WithGasProvided(10000).
		WithFunction("iterate_over_byte_array").
		Build()

	vmOutput, err := host.RunSmartContractCall(input)
	verify := testcommon.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	gasRemainingBeforeChange := vmOutput.GasRemaining
	log.Trace("gas remaining before change", "gas", gasRemainingBeforeChange)

	gasSchedule["WASMOpcodeCost"]["BrIf"] += 20
	host.GasScheduleChange(gasSchedule)

	vmOutput, err = host.RunSmartContractCall(input)
	verify = testcommon.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	gasRemainingAfterChange := vmOutput.GasRemaining
	log.Trace("gas remaining after change", "gas", gasRemainingAfterChange)
	log.Trace("gas difference after change", "gas diff", gasRemainingBeforeChange-gasRemainingAfterChange)

	require.NotEqual(t, gasRemainingBeforeChange, gasRemainingAfterChange)
}

// TestExecution_ChangeWasmerOpcodeCosts_ClearsCachedCompiledCode makes sure that a gas
// schedule change drops the precompiled code cache as well as the warm instance cache.
// The opcode costs are injected into the code at compile time, so an instance built from a
// module that was compiled under the previous schedule would keep metering with the
// previous costs, silently ignoring the change.
func TestExecution_ChangeWasmerOpcodeCosts_ClearsCachedCompiledCode(t *testing.T) {
	world := worldmock.NewMockWorld()
	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	scAddress := testcommon.MakeTestSCAddress("misc")
	world.AcctMap.CreateSmartContractAccount(
		testcommon.ParentAddress,
		scAddress,
		testcommon.GetTestSCCode("misc", "../../"),
		world)

	input := testcommon.CreateTestContractCallInputBuilder().
		WithRecipientAddr(scAddress).
		WithGasProvided(10000).
		WithFunction("iterate_over_byte_array").
		Build()

	vmOutput, err := host.RunSmartContractCall(input)
	testcommon.NewVMOutputVerifier(t, vmOutput, err).Ok()
	gasRemainingBeforeChange := vmOutput.GasRemaining

	// the first call compiled the contract and the blockchain hook cached the module
	require.NotEmpty(t, world.CompiledCode)

	gasSchedule := host.GetGasScheduleMap()
	gasSchedule["WASMOpcodeCost"]["BrIf"] += 20
	host.GasScheduleChange(gasSchedule)

	require.Empty(t, world.CompiledCode)

	// the contract is recompiled with the new costs, instead of being restored from a
	// module metered with the old ones
	vmOutput, err = host.RunSmartContractCall(input)
	testcommon.NewVMOutputVerifier(t, vmOutput, err).Ok()
	require.NotEqual(t, gasRemainingBeforeChange, vmOutput.GasRemaining)
}

func TestExecution_ChangeWasmerAPICosts(t *testing.T) {
	contractCode := testcommon.GetTestSCCode("misc", "../../")

	log := logger.GetOrCreate("vm/test")

	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(testcommon.BlockchainHookStubForCall(contractCode, big.NewInt(0))).
		Build()
	defer func() {
		host.Reset()
	}()
	gasSchedule := host.GetGasScheduleMap()

	input := testcommon.CreateTestContractCallInputBuilder().
		WithGasProvided(10000).
		WithFunction("iterate_over_byte_array").
		Build()

	vmOutput, err := host.RunSmartContractCall(input)
	verify := testcommon.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	gasRemainingBeforeChange := vmOutput.GasRemaining
	log.Trace("gas remaining before change", "gas", gasRemainingBeforeChange)

	gasSchedule["BaseOpsAPICost"]["Finish"]++
	host.GasScheduleChange(gasSchedule)

	vmOutput, err = host.RunSmartContractCall(input)
	verify = testcommon.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	gasRemainingAfterChange := vmOutput.GasRemaining
	log.Trace("gas remaining after change", "gas", gasRemainingAfterChange)
	log.Trace("gas difference after change", "gas diff", gasRemainingBeforeChange-gasRemainingAfterChange)

	require.NotEqual(t, gasRemainingBeforeChange, gasRemainingAfterChange)
}

func TestExecution_CallSCMethod_Init(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("counter", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("init").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.UserError().
				ReturnMessage(vmhost.ErrInitFuncCalledInRun.Error())
		})
}

func TestExecution_CallSCMethod_Callback(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("counter", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("callBack").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.UserError().
				ReturnMessage(vmhost.ErrCallBackFuncCalledInRun.Error())
		})
}

func TestExecution_CallSCMethod_MissingFunction(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("counter", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("wrong").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.FunctionNotFound()
		})
}

func TestExecution_Call_Successful(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("counter", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(increment).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetStorageDataCalled = func(scAddress []byte, key []byte) ([]byte, uint32, error) {
				return big.NewInt(1001).Bytes(), 0, nil
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(counterKey).WithValue(big.NewInt(1002).Bytes()),
				)
		})
}

func TestExecution_CachingCompiledCode(t *testing.T) {
	world := worldmock.NewMockWorld()
	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	scAddress := testcommon.MakeTestSCAddress("counter")
	code := testcommon.GetTestSCCode("counter", "../../")
	world.AcctMap.CreateSmartContractAccount(testcommon.ParentAddress, scAddress, code, world)

	input := testcommon.CreateTestContractCallInputBuilder().
		WithRecipientAddr(scAddress).
		WithGasProvided(100000).
		WithFunction(increment).
		Build()

	vmOutput, err := host.RunSmartContractCall(input)
	require.Nil(t, err)
	require.Zero(t, vmOutput.ReturnCode)
	require.NotEqual(t, vmOutput.GasRemaining, 100000)

	for i := 0; i < 3; i++ {
		vmOutput, err = host.RunSmartContractCall(input)
		require.Nil(t, err)
		require.Zero(t, vmOutput.ReturnCode)
		require.NotEqual(t, vmOutput.GasRemaining, 100000)
	}
}

func TestExecution_ManagedBuffers(t *testing.T) {
	var functionNumber = 0
	var mBuffer = [...]string{"mBufferMethod", "mBufferNewTest", "mBufferNewFromBytesTest", "mBufferSetRandomTest",
		"mBufferGetLengthTest", "mBufferGetBytesTest", "mBufferAppendTest", "mBufferToBigIntUnsignedTest",
		"mBufferToBigIntSignedTest", "mBufferFromBigIntUnsignedTest", "mBufferFromBigIntSignedTest",
		"mBufferStorageStoreTest", "mBufferStorageLoadTest"}

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferMethod
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					managedBuffer,
					[]byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(mBufferKey).WithValue(managedBuffer),
				)
		})
	functionNumber++

	numberOfReps := 100
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferNewTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					[]byte{byte(numberOfReps - 1)})
		})
	functionNumber++

	lengthOfBuffer := 64
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferNewFromBytesTest
			WithArguments([]byte{byte(numberOfReps)}, []byte{byte(lengthOfBuffer)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					managedBuffer)
		})
	functionNumber++

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferSetRandomTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer)
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferGetLengthTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					[]byte{byte(numberOfReps)})
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferGetBytesTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, randomBuffer[:numberOfReps])
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferAppendTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			finalBuffer := make([]byte, 0)
			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
				finalBuffer = append(finalBuffer, randomBuffer...)
			}
			verify.Ok().
				ReturnData(finalBuffer)
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferToBigIntUnsignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, randomBuffer)
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferToBigIntSignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, twoscomplement.ToBytes(big.NewInt(0).SetBytes(randomBuffer))[1:])
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(1000000).
			WithFunction(mBuffer[functionNumber]). // mBufferFromBigIntUnsignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, randomBuffer)
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferFromBigIntSignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, twoscomplement.ToBytes(big.NewInt(0).SetBytes(randomBuffer))[1:])
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferStorageStoreTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			lastRandomBuffer := make([]byte, numberOfReps)
			lastRandomKey := make([]byte, 5)
			storage := make([]testcommon.StoreEntry, 0)
			for i := 0; i < numberOfReps; i++ {
				keyBuffer := make([]byte, 5)
				randomBuffer := make([]byte, numberOfReps)
				_, _ = randReader.Read(keyBuffer)
				_, _ = randReader.Read(randomBuffer)
				entry := testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(keyBuffer).WithValue(randomBuffer)
				storage = append(storage, entry)
				if i == numberOfReps-1 {
					lastRandomBuffer = randomBuffer
					lastRandomKey = keyBuffer
				}
			}
			verify.Ok().
				ReturnData(lastRandomBuffer, lastRandomKey).
				Storage(
					storage...,
				)
		})

	functionNumber++
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferStorageLoadTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			lastRandomBuffer := make([]byte, numberOfReps)
			lastRandomKey := make([]byte, 5)
			storage := make([]testcommon.StoreEntry, 0)
			for i := 0; i < numberOfReps; i++ {
				keyBuffer := make([]byte, 5)
				randomBuffer := make([]byte, numberOfReps)
				_, _ = randReader.Read(keyBuffer)
				_, _ = randReader.Read(randomBuffer)
				entry := testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(keyBuffer).WithValue(randomBuffer)
				storage = append(storage, entry)
				if i == numberOfReps-1 {
					lastRandomBuffer = randomBuffer
					lastRandomKey = keyBuffer
				}
			}
			verify.Ok().
				ReturnData(lastRandomBuffer, lastRandomKey).
				Storage(
					storage...,
				)
		})
}

func buildRandomizer(host vmhost.VMHost) io.Reader {
	// building the randomizer
	blockchainContext := host.Blockchain()
	previousRandomSeed := blockchainContext.LastRandomSeed()
	currentRandomSeed := blockchainContext.CurrentRandomSeed()
	txHash := host.Runtime().GetCurrentTxHash()

	blocksRandomSeed := append(previousRandomSeed, currentRandomSeed...)
	randomSeed := append(blocksRandomSeed, txHash...)
	randReader := vmMath.NewSeedRandReader(randomSeed)
	return randReader
}

func TestExecution_ManagedBuffers_SetByteSlice(t *testing.T) {
	runTestMBufferSetByteSliceDeploy(t, true, vmcommon.Ok)

	// Correct copying from "ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890" over "abcdefghijklmnopqrstuvwxyz"
	runTestMBufferSetByteSlice(t, true, 0, 4, vmcommon.Ok, []byte("ABCDefghijklmnopqrstuvwxyz"))
	runTestMBufferSetByteSlice(t, true, 0, 8, vmcommon.Ok, []byte("ABCDEFGHijklmnopqrstuvwxyz"))
	runTestMBufferSetByteSlice(t, true, 18, 8, vmcommon.Ok, []byte("abcdefghijklmnopqrABCDEFGH"))
	runTestMBufferSetByteSlice(t, true, 10, 12, vmcommon.Ok, []byte("abcdefghijABCDEFGHIJKLwxyz"))
	runTestMBufferSetByteSlice(t, true, 25, 1, vmcommon.Ok, []byte("abcdefghijklmnopqrstuvwxyA"))
	runTestMBufferSetByteSlice(t, true, 0, 26, vmcommon.Ok, []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZ"))

	// Bounds exceeded, source remains unchanged lowercase.
	runTestMBufferSetByteSlice(t, true, 18, 9, vmcommon.Ok, []byte("abcdefghijklmnopqrstuvwxyz"))
	runTestMBufferSetByteSlice(t, true, -1, 2, vmcommon.Ok, []byte("abcdefghijklmnopqrstuvwxyz"))
	runTestMBufferSetByteSlice(t, true, 25, 2, vmcommon.Ok, []byte("abcdefghijklmnopqrstuvwxyz"))
	runTestMBufferSetByteSlice(t, true, 0, 27, vmcommon.Ok, []byte("abcdefghijklmnopqrstuvwxyz"))
}

func runTestMBufferSetByteSliceDeploy(t *testing.T, enabled bool, retCode vmcommon.ReturnCode) {
	input := testcommon.CreateTestContractCreateInputBuilder().
		WithCallValue(1000).
		WithGasProvided(100_000).
		WithContractCode(testcommon.GetTestSCCode("managed-buffers", "../../")).
		Build()

	testcommon.BuildInstanceCreatorTest(t).
		WithInput(input).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			if !enabled {
				enableEpochsHandler, _ := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
				enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
					return false
				}
			}
		}).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ReturnCode(retCode)
		})

}

func runTestMBufferSetByteSlice(
	tb testing.TB,
	enabled bool,
	startPos int,
	copyLen int,
	retCode vmcommon.ReturnCode,
	expectedReturn []byte,
) {
	testcommon.BuildInstanceCallTest(tb).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("mBufferSetByteSliceTest").
			WithArguments([]byte{byte(startPos)}, []byte{byte(copyLen)}).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			if !enabled {
				enableEpochsHandler, _ := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
				enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
					return false
				}
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ReturnCode(retCode)
			if retCode == vmcommon.Ok {
				verify.ReturnData(expectedReturn)
			}
		})
}

func TestExecution_Call_GasConsumptionOnLocals(t *testing.T) {
	gasWithZeroLocals, gasSchedule := callCustomSCAndGetGasUsed(t, 0)
	costPerLocal := uint64(gasSchedule.WASMOpcodeCost.LocalAllocate)

	UnmeteredLocals := uint64(gasSchedule.WASMOpcodeCost.LocalsUnmetered)

	// Any number of local variables below `UnmeteredLocals` must be instantiated
	// without metering, i.e. gas-free.
	for _, locals := range []uint64{1, UnmeteredLocals / 2, UnmeteredLocals} {
		gasUsed, _ := callCustomSCAndGetGasUsed(t, locals)
		require.Equal(t, gasWithZeroLocals, gasUsed)
	}

	// Any number of local variables above `UnmeteredLocals` must be instantiated
	// with metering, i.e. will cost gas.
	for _, locals := range []uint64{UnmeteredLocals + 1, UnmeteredLocals * 2, UnmeteredLocals * 4} {
		gasUsed, _ := callCustomSCAndGetGasUsed(t, locals)
		meteredLocals := locals - UnmeteredLocals
		costOfLocals := costPerLocal * meteredLocals
		expectedGasUsed := gasWithZeroLocals + costOfLocals
		require.Equal(t, expectedGasUsed, gasUsed)
	}
}

func callCustomSCAndGetGasUsed(t *testing.T, locals uint64) (uint64, *config.GasCost) {
	var gasSchedule *config.GasCost
	var gasUsed uint64

	gasLimit := uint64(100000)
	code := makeBytecodeWithLocals(locals)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(code)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(gasLimit).
			WithFunction("answer").
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			gasSchedule = host.Metering().GasSchedule()
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			compilationCost := uint64(len(code)) * gasSchedule.BaseOperationCost.CompilePerByte
			gasUsed = gasLimit - verify.VmOutput.GasRemaining - compilationCost
			verify.Ok()
		})

	return gasUsed, gasSchedule
}

func TestExecution_ExecuteOnSameContext_Simple(t *testing.T) {
	parentGasUsed := uint64(521)
	childGasUsed := uint64(6870)
	executionCost := parentGasUsed + childGasUsed

	var returnData [][]byte

	returnData = append(returnData, []byte("child"))
	returnData = append(returnData, []byte{})
	for i := 1; i < 100; i++ {
		returnData = append(returnData, []byte{byte(i)})
	}
	returnData = append(returnData, []byte{})
	returnData = append(returnData, []byte("child"))
	returnData = append(returnData, []byte{})
	for i := 1; i < 100; i++ {
		returnData = append(returnData, []byte{byte(i)})
	}
	returnData = append(returnData, []byte{})
	returnData = append(returnData, []byte("parent"))

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-simple-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-simple-child", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentFunctionChildCall).
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedCost := executionCost
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedCost += 938
			}
			verify.Ok().
				// testcommon.ParentAddress
				BalanceDelta(testcommon.ParentAddress, 0).
				GasUsed(testcommon.ParentAddress, expectedCost).
				// testcommon.ChildAddress
				BalanceDelta(testcommon.ChildAddress, 0).
				GasUsed(testcommon.ChildAddress, 0).
				// other
				GasRemaining(testcommon.GasProvided - expectedCost).
				ReturnData(returnData...)
		})
}

func TestExecution_Call_Breakpoints(t *testing.T) {
	t.Parallel()

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("breakpoint", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("testFunc").
			WithArguments([]byte{15}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte{100})
		})
}

func TestExecution_Call_Breakpoints_UserError(t *testing.T) {
	t.Parallel()

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("breakpoint", "../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("testFunc").
			WithArguments([]byte{1}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.UserError().
				ReturnData().
				ReturnMessage("exit here")
		})
}

func TestExecution_ExecuteOnSameContext_Prepare(t *testing.T) {
	expectedExecutionCost := uint64(138)
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionPrepare").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasUsed(testcommon.ParentAddress, 3404).
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, -testcommon.ParentTransferValue).
				BalanceDelta(testcommon.ParentTransferReceiver, testcommon.ParentTransferValue).
				GasRemaining(testcommon.GasProvided-
					testcommon.ParentCompilationCostSameCtx-
					expectedExecutionCost).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ParentTransferReceiver, 1).
						WithData(testcommon.ParentTransferData).
						WithValue(big.NewInt(testcommon.ParentTransferValue)),
				)
		})
}

func TestExecution_ExecuteOnSameContext_Wrong(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionWrongCall").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage("account not found").
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnSameContext_OutOfGas(t *testing.T) {
	// Scenario:
	// Parent sets data into the storage, finishes data and creates a bigint
	// Parent calls executeOnSameContext, sending some value as well
	// Parent provides insufficient gas to executeOnSameContext (enoguh to start the SC though)
	// Child SC starts executing: sets data into the storage, finishes data and changes the bigint
	// Child starts an infinite loop, which must surely end with OutOfGas
	// Execution returns to parent, which finishes with the result of executeOnSameContext
	// Assertions: modifications made by the child are did not take effect
	// Assertions: the value sent by the parent to the child was returned to the parent
	// Assertions: the parent lost all the gas provided to executeOnSameContext

	// Call parentFunctionChildCall_OutOfGas() of the parent SC, which will call
	// the child SC using executeOnSameContext() with sufficient gas for
	// compilation and starting, but the child starts an infinite loop which will
	// end in OutOfGas.

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-child", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionChildCall_OutOfGas").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error()).
				HasRuntimeErrors(vmhost.ErrNotEnoughGas.Error()).
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnSameContext_Successful(t *testing.T) {
	executeAPICost := uint64(39)
	childExecutionCost := uint64(437 - 22)
	parentGasBeforeExecuteAPI := uint64(172 - 9)
	finalCost := uint64(134)

	parentAccountBalance := int64(1000)

	returnData := [][]byte{testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succ")}
	returnData = append(returnData, testcommon.ChildFinish, testcommon.ParentDataA)
	for _, c := range testcommon.ParentDataA {
		returnData = append(returnData, []byte{c})
	}
	returnData = append(returnData, testcommon.ParentDataB)
	for _, c := range testcommon.ParentDataB {
		returnData = append(returnData, []byte{c})
	}
	returnData = append(returnData, []byte("child ok"), []byte("succ"), []byte("succ"))

	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnSameContext().

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(parentAccountBalance),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-child", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentFunctionChildCall).
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGasUsed := uint64(7497)
			extraCopyGas := uint64(0)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				extraCopyGas = 82
				expectedParentGasUsed += extraCopyGas
			}
			verify.Ok().
				// testcommon.ParentAddress
				Balance(testcommon.ParentAddress, parentAccountBalance).
				BalanceDelta(testcommon.ParentAddress, -138).
				GasUsed(testcommon.ParentAddress, expectedParentGasUsed).
				// testcommon.ChildAddress
				BalanceDelta(testcommon.ChildAddress, 0).
				GasUsed(testcommon.ChildAddress, 0).
				// others
				BalanceDelta(testcommon.ChildTransferReceiver, 96).
				BalanceDelta(testcommon.ParentTransferReceiver, 42).
				GasRemaining(testcommon.GasProvided-
					testcommon.ParentCompilationCostSameCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					testcommon.ChildCompilationCostSameCtx-
					childExecutionCost-
					finalCost-
					extraCopyGas).
				ReturnData(returnData...).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ParentTransferReceiver, 1).
						WithData(testcommon.ParentTransferData).
						WithValue(big.NewInt(testcommon.ParentTransferValue)),
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ChildTransferReceiver, 2).
						WithData([]byte("qwerty")).
						WithValue(big.NewInt(96)),
				)
		})
}

func TestExecution_ExecuteOnSameContext_Successful_BigInts(t *testing.T) {
	// Call parentFunctionChildCall_BigInts() of the parent SC, which will call a
	// method of the child SC that takes some big Int references as arguments and
	// produce a new big Int out of the arguments.

	childExecutionCost := uint64(102)
	parentGasBeforeExecuteAPI := uint64(114)
	executeAPICost := uint64(13)
	finalCost := uint64(67)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-child", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionChildCall_BigInts").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			extraCopyGas := uint64(0)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				extraCopyGas = 33
			}
			verify.Ok().
				// testcommon.ParentAddress
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, 0).
				GasUsed(testcommon.ParentAddress, 3460+testcommon.ChildCompilationCostSameCtx+childExecutionCost+extraCopyGas).
				// testcommon.ChildAddress
				BalanceDelta(testcommon.ChildAddress, 0).
				GasUsed(testcommon.ChildAddress, 0).
				// others
				GasRemaining(testcommon.GasProvided-
					testcommon.ParentCompilationCostSameCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					testcommon.ChildCompilationCostSameCtx-
					childExecutionCost-
					finalCost-
					extraCopyGas).
				ReturnData([]byte("child ok"), []byte("succ"), []byte("succ"))
		})
}

func TestExecution_ExecuteOnSameContext_Recursive_Direct(t *testing.T) {
	// Scenario:
	// SC has a method "callRecursive" which takes a byte as argument (number of recursive calls)
	// callRecursive() saves to storage "keyNNN" → "valueNNN", where NNN is the argument
	// callRecursive() saves to storage a counter starting at 1, increased by every recursive call
	// callRecursive() creates a bigInt and increments it with every iteration
	// callRecursive() finishes "finishNNN" in each iteration
	// callRecursive() calls itself using executeOnSameContext(), with the argument decremented
	// callRecursive() handles argument == 0 as follows: saves to storage the
	//		value of the bigInt counter, then exits without recursive call
	// Assertions: the VMOutput must contain as many StorageUpdates as the argument requires
	// Assertions: the VMOutput must contain as many finished values as the argument requires
	// Assertions: there must be a StorageUpdate with the value of the bigInt counter

	recursiveCalls := 5
	var returnData [][]byte

	for i := recursiveCalls; i >= 0; i-- {
		finishString := fmt.Sprintf("Rfinish%03d", i)
		returnData = append(returnData, []byte(finishString))
	}
	for i := recursiveCalls - 1; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	var storeEntries []testcommon.StoreEntry

	for i := 0; i <= recursiveCalls; i++ {
		key := fmt.Sprintf("Rkey%03d.........................", i)
		value := fmt.Sprintf("Rvalue%03d", i)
		storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
	}

	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-recursive", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(callRecursive).
			WithGasProvided(testcommon.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedGasUsed := uint64(41149)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 41225
			}
			verify.Ok().
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, 0).
				GasUsed(testcommon.ParentAddress, expectedGasUsed).
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(1), host.ManagedTypes().GetBigIntOrCreate(16).Int64())
		})
}

func TestExecution_ExecuteOnSameContext_Recursive_Direct_ErrMaxInstances(t *testing.T) {
	recursiveCalls := byte(11)
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-recursive", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(callRecursive).
			WithGasProvided(testcommon.GasProvided).
			WithArguments([]byte{recursiveCalls}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage(vmhost.ErrExecutionFailed.Error()).
				HasRuntimeErrors(vmhost.ErrMaxInstancesReached.Error(), vmhost.ErrExecutionFailed.Error()).
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnSameContext_Recursive_Mutual_Methods(t *testing.T) {
	// Scenario:
	// SC has a method "callRecursiveMutualMethods" which takes a byte as
	//		argument (number of recursive calls)
	// callRecursiveMutualMethods() sets the finish value "start recursive mutual calls"
	// callRecursiveMutualMethods() calls recursiveMethodA() on the same context,
	//		passing the argument

	// recursiveMethodA() saves to storage "AkeyNNN" → "AvalueNNN", where NNN is the argument
	// recursiveMethodA() saves to storage a counter starting at 1, increased by every recursive call
	// recursiveMethodA() creates a bigInt and increments it with every iteration
	// recursiveMethodA() finishes "AfinishNNN" in each iteration
	// recursiveMethodA() calls recursiveMethodB() with the argument decremented
	// recursiveMethodB() is a copy of recursiveMethodA()
	// when argument == 0, either of them will save to storage the
	//		value of the bigInt counter, then exits without recursive call
	// callRecursiveMutualMethods() sets the finish value "end recursive mutual calls" and exits
	// Assertions: the VMOutput must contain as many StorageUpdates as the argument requires
	// Assertions: the VMOutput must contain as many finished values as the argument requires
	// Assertions: there must be a StorageUpdate with the value of the bigInt counter

	recursiveCalls := 5

	var returnData [][]byte
	var storeEntries []testcommon.StoreEntry

	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	returnData = append(returnData, []byte("start recursive mutual calls"))

	for i := 0; i <= recursiveCalls; i++ {
		var finishData string
		var key string
		var value string
		iteration := recursiveCalls - i
		if i%2 == 0 {
			finishData = fmt.Sprintf("Afinish%03d", iteration)
			key = fmt.Sprintf("Akey%03d.........................", iteration)
			value = fmt.Sprintf("Avalue%03d", iteration)
		} else {
			finishData = fmt.Sprintf("Bfinish%03d", iteration)
			key = fmt.Sprintf("Bkey%03d.........................", iteration)
			value = fmt.Sprintf("Bvalue%03d", iteration)
		}
		storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	returnData = append(returnData, []byte("end recursive mutual calls"))

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-recursive", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("callRecursiveMutualMethods").
			WithGasProvided(testcommon.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedGasUsed := uint64(45387)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 45495
			}
			verify.Ok().
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, (big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1))).Int64()).
				GasUsed(testcommon.ParentAddress, expectedGasUsed).
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(0), host.ManagedTypes().GetBigIntOrCreate(16).Int64())
		})
}

func TestExecution_ExecuteOnSameContext_Recursive_Mutual_SCs(t *testing.T) {
	// Scenario:
	// Parent has method parentCallChild()
	// Child has method childCallParent()
	// The two methods are identical, just named differently
	// The methods do the following:
	//		parent: save to storage "PkeyNNN" → "PvalueNNN"
	//		parent:	finish "PfinishNNN"
	//		child:	save to storage "CkeyNNN" → "CvalueNNN"
	//		child:	finish "CfinishNNN"
	//		both:		increment a shared bigInt counter
	//		both:		whoever exits must save the shared bigInt counter to storage

	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnDestContext().

	recursiveCalls := 4

	var returnData [][]byte
	var storeEntries []testcommon.StoreEntry

	for i := 0; i <= recursiveCalls; i++ {
		var finishData string
		var key string
		var value string
		iteration := recursiveCalls - i
		if i%2 == 0 {
			finishData = fmt.Sprintf("Pfinish%03d", iteration)
			key = fmt.Sprintf("Pkey%03d.........................", iteration)
			value = fmt.Sprintf("Pvalue%03d", iteration)
		} else {
			finishData = fmt.Sprintf("Cfinish%03d", iteration)
			key = fmt.Sprintf("Ckey%03d.........................", iteration)
			value = fmt.Sprintf("Cvalue%03d", iteration)
		}
		storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls - 1; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-recursive-child", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(testcommon.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedGasUsed := uint64(24570)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 24643
			}
			verify.Ok().
				// testcommon.ParentAddress
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, 0).
				GasUsed(testcommon.ParentAddress, expectedGasUsed).
				// testcommon.ChildAddress
				BalanceDelta(testcommon.ChildAddress, 0).
				GasUsed(testcommon.ChildAddress, 0).
				// other
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(1), host.ManagedTypes().GetBigIntOrCreate(88).Int64())
		})
}

func TestExecution_ExecuteOnSameContext_Recursive_Mutual_SCs_OutOfGas(t *testing.T) {
	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnDestContext().
	recursiveCalls := byte(5)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-same-ctx-recursive-child", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(10000).
			WithArguments([]byte{recursiveCalls}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error()).
				HasRuntimeErrors(vmhost.ErrNotEnoughGas.Error()).
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnDestContext_Prepare(t *testing.T) {
	// Execute the parent SC method "parentFunctionPrepare", which sets storage,
	// finish data and performs a transfer. This step validates the test to the
	// actual call to ExecuteOnSameContext().

	expectedExecutionCost := uint64(138)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionPrepare").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, -testcommon.ParentTransferValue).
				GasUsed(testcommon.ParentAddress, 4309).
				BalanceDelta(testcommon.ParentTransferReceiver, testcommon.ParentTransferValue).
				GasRemaining(testcommon.GasProvided-
					testcommon.ParentCompilationCostDestCtx-
					expectedExecutionCost).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ParentTransferReceiver, 1).
						WithData(testcommon.ParentTransferData).
						WithValue(big.NewInt(testcommon.ParentTransferValue)),
				)
		})
}

func TestExecution_ExecuteOnDestContext_Wrong(t *testing.T) {
	// Call parentFunctionWrongCall() of the parent SC, which will try to call a
	// non-existing SC.

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionWrongCall").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage("account not found").
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnDestContext_OutOfGas(t *testing.T) {
	// Scenario:
	// Parent sets data into the storage, finishes data and creates a bigint
	// Parent calls executeOnDestContext, sending some value as well
	// Parent provides insufficient gas to executeOnDestContext (enough to start the SC though)
	// Child SC starts executing: sets data into the storage, finishes data and changes the bigint
	// Child starts an infinite loop, which must surely end with OutOfGas
	// Execution returns to parent, which finishes with the result of executeOnDestContext
	// Assertions: modifications made by the child are did not take effect (no OutputAccount is created)
	// Assertions: the value sent by the parent to the child was returned to the parent
	// Assertions: the parent lost all the gas provided to executeOnDestContext

	// Call parentFunctionChildCall_OutOfGas() of the parent SC, which will call
	// the child SC using executeOnDestContext() with sufficient gas for
	// compilation and starting, but the child starts an infinite loop which will
	// end in OutOfGas.

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionChildCall_OutOfGas").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error()).
				HasRuntimeErrors(vmhost.ErrNotEnoughGas.Error()).
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnDestContext_NoFailExecution_WithReturnData(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						bufHandle := host.ManagedTypes().NewManagedBuffer()

						returnVal := vmhooks.ManagedExecuteOnDestContextWithErrorReturnWithHost(
							host,
							int64(testConfig.GasProvidedToChild),
							big.NewInt(0),
							"childFunction",
							[]byte(testcommon.ChildAddress),
							[][]byte{},
							bufHandle,
						)

						require.Equal(t, int32(0), returnVal)

						results, _, err := host.ManagedTypes().ReadManagedVecOfManagedBuffers(bufHandle)
						require.Nil(t, err)
						require.Equal(t, 1, len(results))
						require.Equal(t, []byte("child ok"), results[0])

						return parentInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("childFunction", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						host.Output().Finish([]byte("child ok"))

						return parentInstance
					})
				}),
		).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_ExecuteOnDestContext_NoFailExecution_WithError(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						returnVal := vmhooks.ManagedExecuteOnDestContextWithErrorReturnWithHost(
							host,
							int64(testConfig.GasProvidedToChild),
							big.NewInt(0),
							"childFunction",
							[]byte(testcommon.ChildAddress),
							[][]byte{},
							0,
						)

						require.Equal(t, int32(1), returnVal)

						return parentInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("childFunction", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						host.Runtime().FailExecution(errors.New("child failed"))

						return parentInstance
					})
				}),
		).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_TransferESTDNFTExecute_NoFailExecution_WithReturnData(t *testing.T) {
	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 100

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						returnVal := vmhooks.TransferESDTNFTExecuteWithTypedArgsWithFailure(
							host,
							[]byte(testcommon.ChildAddress),
							[]*vmcommon.ESDTTransfer{
								{
									ESDTValue:      big.NewInt(int64(testConfig.ESDTTokensToTransfer)),
									ESDTTokenName:  testcommon.ESDTTestTokenName,
									ESDTTokenType:  0,
									ESDTTokenNonce: 0,
								},
							},
							int64(testConfig.GasProvidedToChild),
							[]byte("childFunction"),
							[][]byte{},
							false,
						)

						require.Equal(t, int32(0), returnVal)

						return parentInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("childFunction", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						host.Output().Finish([]byte("child ok"))

						return parentInstance
					})
				}),
		).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			childAccount := world.AcctMap.GetAccount(testcommon.ParentAddress)
			_ = childAccount.SetTokenBalanceUint64(testcommon.ESDTTestTokenName, 0, testConfig.ESDTTokensToTransfer)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_TransferESTDNFTExecute_NoFailExecution_WithError(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						returnVal := vmhooks.TransferESDTNFTExecuteWithTypedArgsWithFailure(
							host,
							[]byte(testcommon.ChildAddress),
							[]*vmcommon.ESDTTransfer{},
							int64(testConfig.GasProvidedToChild),
							[]byte("childFunction"),
							[][]byte{},
							false,
						)

						require.Equal(t, int32(1), returnVal)

						return parentInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("childFunction", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						host.Runtime().FailExecution(errors.New("child failed"))

						return parentInstance
					})
				}),
		).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_TransferESDTNFTExecute_RollbackOnFailure(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						returnVal := vmhooks.TransferESDTNFTExecuteWithTypedArgsWithFailure(
							host,
							[]byte(testcommon.ChildAddress),
							[]*vmcommon.ESDTTransfer{},
							int64(testConfig.GasProvidedToChild),
							[]byte("childFunction"),
							[][]byte{},
							false,
						)

						require.Equal(t, int32(1), returnVal)

						return parentInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(testConfig.ChildBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("childFunction", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						host.Runtime().FailExecution(errors.New("child failed"))

						return parentInstance
					})
				}),
		).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_ExecuteOnDestContext_Successful(t *testing.T) {
	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnDestContext().

	parentGasBeforeExecuteAPI := uint64(168)
	executeAPICost := uint64(15328)
	childExecutionCost := uint64(93)
	finalCost := uint64(63)
	childTransferValue := int64(12)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentFunctionChildCall).
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGasUsed := uint64(19730)
			expectedChildExecCost := childExecutionCost
			extraParentCopyGas := uint64(0)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				extraParentCopyGas = 13
				expectedParentGasUsed += extraParentCopyGas
				expectedChildExecCost += 16
			}
			verify.Ok().
				// testcommon.ParentAddress
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, -141).
				GasUsed(testcommon.ParentAddress, expectedParentGasUsed).
				Balance(testcommon.ChildAddress, 1000).
				BalanceDelta(testcommon.ChildAddress, 99-childTransferValue).
				GasUsed(testcommon.ChildAddress, testcommon.ChildCompilationCostDestCtx+expectedChildExecCost).
				BalanceDelta(testcommon.ChildTransferReceiver, childTransferValue).
				GasRemaining(testcommon.GasProvided-
					testcommon.ParentCompilationCostDestCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					extraParentCopyGas-
					testcommon.ChildCompilationCostDestCtx-
					expectedChildExecCost-
					finalCost).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succ"), testcommon.ChildFinish, []byte("succ"), []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ChildTransferReceiver, 2).
						WithData([]byte("Second sentence.")).
						WithValue(big.NewInt(childTransferValue)),
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ParentTransferReceiver, 1).
						WithData(testcommon.ParentTransferData).
						WithValue(big.NewInt(testcommon.ParentTransferValue)),
				)
		})
}

func TestExecution_ExecuteOnDestContext_Successful_ChildReturns(t *testing.T) {
	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnDestContext().

	parentGasBeforeExecuteAPI := uint64(168)
	executeAPICost := uint64(42)
	childExecutionCost := uint64(93)
	parentGasAfterExecuteAPI := uint64(271)
	childTransferValue := int64(12)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionChildCall_ReturnedData").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGasUsed := uint64(4652)
			expectedChildExecCost := childExecutionCost
			expectedParentAfterCost := parentGasAfterExecuteAPI
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGasUsed += 24
				expectedParentAfterCost += 24
				expectedChildExecCost += 16
			}
			verify.Ok().
				// testcommon.ParentAddress
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, -141).
				GasUsed(testcommon.ParentAddress, expectedParentGasUsed).
				Balance(testcommon.ChildAddress, 1000).
				BalanceDelta(testcommon.ChildAddress, 99-childTransferValue).
				GasUsed(testcommon.ChildAddress, testcommon.ChildCompilationCostDestCtx+expectedChildExecCost).
				BalanceDelta(testcommon.ChildTransferReceiver, childTransferValue).
				GasRemaining(testcommon.GasProvided-
					testcommon.ParentCompilationCostDestCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					testcommon.ChildCompilationCostDestCtx-
					expectedChildExecCost-
					expectedParentAfterCost).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succ"), testcommon.ChildFinish, []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ChildTransferReceiver, 2).
						WithData([]byte("Second sentence.")).
						WithValue(big.NewInt(childTransferValue)),
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ParentTransferReceiver, 1).
						WithData(testcommon.ParentTransferData).
						WithValue(big.NewInt(testcommon.ParentTransferValue)),
				)
		})
}

func TestExecution_ExecuteOnDestContext_GasRemaining(t *testing.T) {
	// This test ensures that host.ExecuteOnDestContext() calls
	// metering.GasLeft() on the Wasmer instance of the child, and not of the
	// parent.

	parentCode := testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../")
	childCode := testcommon.GetTestSCCode("exec-dest-ctx-child", "../../")

	// Pretend that the execution of the parent SC was requested, with the
	// following ContractCallInput:
	input := testcommon.DefaultTestContractCallInput()
	input.RecipientAddr = testcommon.ParentAddress
	input.Function = "parentFunctionChildCall"
	input.GasProvided = testcommon.GasProvided

	// Initialize the VM with the parent SC and child SC, but without really
	// executing the parent. The initialization emulates the behavior of
	// host.doRunSmartContractCall(). Gas cost for compilation is skipped.
	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(testcommon.BlockchainHookStubForTwoSCs(parentCode, childCode, nil, nil)).
		Build()

	defer func() {
		host.Reset()
	}()
	host.InitState()

	_, _, metering, output, runtime, _, storage := host.GetContexts()
	runtime.InitStateFromContractCallInput(input)
	output.AddTxValueToAccount(input.RecipientAddr, input.CallValue)
	storage.SetAddress(runtime.GetContextAddress())
	_ = metering.DeductInitialGasForExecution([]byte{})

	contract, err := runtime.GetSCCode()
	require.Nil(t, err)

	vmInput := runtime.GetVMInput()
	err = runtime.StartWasmerInstance(contract, vmInput.GasProvided, false)
	require.Nil(t, err)

	// Use a lot of gas on the parent contract
	_ = metering.UseGasBounded(500000)
	require.Equal(t, input.GasProvided-500001, metering.GasLeft())

	// Create a second ContractCallInput, used to call the child SC using
	// host.ExecuteOnDestContext().
	childInput := testcommon.DefaultTestContractCallInput()
	childInput.CallerAddr = testcommon.ParentAddress
	childInput.CallValue = big.NewInt(99)
	childInput.Function = "childFunction"
	childInput.RecipientAddr = testcommon.ChildAddress
	childInput.AsyncArguments = &vmcommon.AsyncArguments{
		CallID:       []byte{},
		CallerCallID: []byte{},
	}
	childInput.Arguments = [][]byte{
		[]byte("some data"),
		[]byte("argument"),
		[]byte("another argument"),
	}
	childInput.GasProvided = 10000

	childOutput, _, err := host.ExecuteOnDestContext(childInput)
	verify := testcommon.NewVMOutputVerifier(t, childOutput, err)
	expectedGasRemaining := uint64(7758)
	if host.Runtime().FixRawHooksCopyGasLimits() {
		expectedGasRemaining = 7750
	}
	verify.Ok().
		GasRemaining(expectedGasRemaining)
}

func TestExecution_ExecuteOnDestContext_Successful_BigInts(t *testing.T) {
	// Call parentFunctionChildCall_BigInts() of the parent SC, which will call a
	// method of the child SC that takes some big Int references as arguments and
	// produce a new big Int out of the arguments.

	parentGasBeforeExecuteAPI := uint64(115)
	executeAPICost := uint64(13)
	childExecutionCost := uint64(101)
	finalCost := uint64(68)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("parentFunctionChildCall_BigInts").
			WithGasProvided(testcommon.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGasUsed := uint64(4366)
			extraParentCopyGas := uint64(0)
			expectedChildGasUsed := uint64(2259)
			expectedChildExecCost := childExecutionCost
			if host.Runtime().FixRawHooksCopyGasLimits() {
				extraParentCopyGas = 21
				expectedParentGasUsed += extraParentCopyGas
				expectedChildGasUsed += 12
				expectedChildExecCost += 12
			}
			verify.Ok().
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, -99).
				GasUsed(testcommon.ParentAddress, expectedParentGasUsed).
				BalanceDelta(testcommon.ChildAddress, 99).
				GasUsed(testcommon.ChildAddress, expectedChildGasUsed).
				GasRemaining(testcommon.GasProvided-
					testcommon.ParentCompilationCostDestCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					extraParentCopyGas-
					testcommon.ChildCompilationCostDestCtx-
					expectedChildExecCost-
					finalCost).
				ReturnData([]byte("child ok"), []byte("succ"), []byte("succ"))
		})
}

func TestExecution_ExecuteOnDestContext_Recursive_Direct(t *testing.T) {
	recursiveCalls := 6

	var returnData [][]byte
	var storeEntries []testcommon.StoreEntry

	for i := recursiveCalls; i >= 0; i-- {
		finishString := fmt.Sprintf("Rfinish%03d", i)
		returnData = append(returnData, []byte(finishString))
	}

	for i := recursiveCalls - 1; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	for i := 0; i <= recursiveCalls; i++ {
		key := fmt.Sprintf("Rkey%03d.........................", i)
		value := fmt.Sprintf("Rvalue%03d", i)
		storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
	}

	storeEntries = append(storeEntries,
		testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}),
		testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-recursive", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(callRecursive).
			WithGasProvided(testcommon.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedGasUsed := uint64(45468)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 45559
			}
			verify.Ok().
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				GasUsed(testcommon.ParentAddress, expectedGasUsed).
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(1), host.ManagedTypes().GetBigIntOrCreate(16).Int64())
		})
}

func TestExecution_ExecuteOnDestContext_Recursive_Mutual_Methods(t *testing.T) {
	recursiveCalls := 7

	var returnData [][]byte
	var storeEntries []testcommon.StoreEntry

	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	returnData = append(returnData, []byte("start recursive mutual calls"))

	for i := 0; i <= recursiveCalls; i++ {
		var finishData string
		var key string
		var value string
		iteration := recursiveCalls - i
		if i%2 == 0 {
			finishData = fmt.Sprintf("Afinish%03d", iteration)
			key = fmt.Sprintf("Akey%03d.........................", iteration)
			value = fmt.Sprintf("Avalue%03d", iteration)
		} else {
			finishData = fmt.Sprintf("Bfinish%03d", iteration)
			key = fmt.Sprintf("Bkey%03d.........................", iteration)
			value = fmt.Sprintf("Bvalue%03d", iteration)
		}
		storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	returnData = append(returnData, []byte("end recursive mutual calls"))

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-recursive", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("callRecursiveMutualMethods").
			WithGasProvided(testcommon.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedGasUsed := uint64(54023)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 54167
			}
			verify.Ok().
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				GasUsed(testcommon.ParentAddress, expectedGasUsed).
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(0), host.ManagedTypes().GetBigIntOrCreate(16).Int64())
		})
}

func TestExecution_ExecuteOnDestContext_Recursive_Mutual_SCs(t *testing.T) {
	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnDestContext().

	recursiveCalls := 6

	parentIterations := (recursiveCalls / 2) + (recursiveCalls % 2)
	childIterations := recursiveCalls - parentIterations
	balanceDelta := int64(5*parentIterations - 3*childIterations)

	var returnData [][]byte
	var storeEntries []testcommon.StoreEntry

	for i := 0; i <= recursiveCalls; i++ {
		var finishData string
		var key string
		var value string
		iteration := recursiveCalls - i
		if i%2 == 0 {
			finishData = fmt.Sprintf("Pfinish%03d", iteration)
			key = fmt.Sprintf("Pkey%03d.........................", iteration)
			value = fmt.Sprintf("Pvalue%03d", iteration)
			storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		} else {
			finishData = fmt.Sprintf("Cfinish%03d", iteration)
			key = fmt.Sprintf("Ckey%03d.........................", iteration)
			value = fmt.Sprintf("Cvalue%03d", iteration)
			storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		}
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls - 1; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	counterValue := (recursiveCalls + recursiveCalls%2) / 2

	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationCounterKey).WithValue([]byte{byte(counterValue + 1)}))
	storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.RecursiveIterationCounterKey).WithValue(big.NewInt(int64(counterValue)).Bytes()))

	if recursiveCalls%2 == 0 {
		storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))
	} else {
		storeEntries = append(storeEntries, testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))
	}

	testCase := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-recursive-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(testcommon.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build())

	for i := 0; i < 1; i++ {
		testCase.AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGas := uint64(22703)
			expectedChildGas := uint64(20874)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 22758
				expectedChildGas = 20927
			}
			verify.Ok().
				// testcommon.ParentAddress
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, -balanceDelta).
				GasUsed(testcommon.ParentAddress, expectedParentGas).
				// testcommon.ChildAddress
				Balance(testcommon.ChildAddress, 1000).
				BalanceDelta(testcommon.ChildAddress, balanceDelta).
				GasUsed(testcommon.ChildAddress, expectedChildGas).
				// others
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(1), host.ManagedTypes().GetBigIntOrCreate(88).Int64())
		})
	}

	_ = testCase.GetVMHost().Close()
}

func TestExecution_ExecuteOnDestContext_Recursive_Mutual_SCs_OutOfGas(t *testing.T) {
	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnDestContext().

	recursiveCalls := byte(5)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("exec-dest-ctx-recursive-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(10000).
			WithArguments([]byte{recursiveCalls}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error()).
				HasRuntimeErrors(vmhost.ErrNotEnoughGas.Error()).
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnSameContext_MultipleChildren(t *testing.T) {
	world := worldmock.NewMockWorld()
	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	alphaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/alpha", "alpha", "../../")
	alpha := testcommon.AddTestSmartContractToWorld(world, "alphaSC", alphaCode)
	alpha.Balance = big.NewInt(100)

	betaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/beta", "beta", "../../")
	gammaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/gamma", "gamma", "../../")
	deltaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/delta", "delta", "../../")

	_ = testcommon.AddTestSmartContractToWorld(world, "betaSC", betaCode)
	_ = testcommon.AddTestSmartContractToWorld(world, "gammaSC", gammaCode)
	_ = testcommon.AddTestSmartContractToWorld(world, "deltaSC", deltaCode)

	expectedReturnData := [][]byte{
		[]byte("arg1"),
		[]byte("succ"),
		[]byte("arg2"),
		[]byte("succ"),
		[]byte("arg3"),
		[]byte("succ"),
	}

	// Alpha uses executeOnSameContext() to call beta, gamma and delta one after
	// the other, in the same transaction.
	input := testcommon.DefaultTestContractCallInput()
	input.Function = "callChildrenDirectly_SameCtx"
	input.GasProvided = 1000000
	input.RecipientAddr = alpha.Address

	vmOutput, err := host.RunSmartContractCall(input)

	verify := testcommon.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok().
		ReturnData(expectedReturnData...)
}

func TestExecution_ExecuteOnDestContext_MultipleChildren(t *testing.T) {
	world := worldmock.NewMockWorld()
	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	alphaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/alpha", "alpha", "../../")
	alpha := testcommon.AddTestSmartContractToWorld(world, "alphaSC", alphaCode)
	alpha.Balance = big.NewInt(100)

	betaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/beta", "beta", "../../")
	gammaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/gamma", "gamma", "../../")
	deltaCode := testcommon.GetTestSCCodeModule("exec-sync-ctx-multiple/delta", "delta", "../../")

	_ = testcommon.AddTestSmartContractToWorld(world, "betaSC", betaCode)
	_ = testcommon.AddTestSmartContractToWorld(world, "gammaSC", gammaCode)
	_ = testcommon.AddTestSmartContractToWorld(world, "deltaSC", deltaCode)

	expectedReturnData := [][]byte{
		[]byte("arg1"),
		[]byte("succ"),
		[]byte("arg2"),
		[]byte("succ"),
		[]byte("arg3"),
		[]byte("succ"),
	}

	// Alpha uses executeOnDestContext() to call beta, gamma and delta one after
	// the other, in the same transaction.
	input := testcommon.DefaultTestContractCallInput()
	input.Function = "callChildrenDirectly_DestCtx"
	input.GasProvided = 1000000
	input.RecipientAddr = alpha.Address

	vmOutput, err := host.RunSmartContractCall(input)

	verify := testcommon.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok().
		ReturnData(expectedReturnData...)
}

func TestExecution_ExecuteOnDestContextByCaller_SimpleTransfer(t *testing.T) {
	// The child contract is designed to send some tokens back to its caller, as
	// many as requested. The parent calls the child using
	// executeOnDestContextByCaller(), which means that the child will not see
	// the parent as its caller, but the original caller of the transaction
	// instead. Thus, the original caller (the user address) will receive 42
	// tokens, and not the parent, even if the parent is the one making the call
	// to the child.

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModule("exec-dest-ctx-by-caller/parent", "parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCodeModule("exec-dest-ctx-by-caller/child", "child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("call_child").
			WithGasProvided(2000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ReturnCode(vmcommon.ContractInvalid)
		})
}

func TestExecution_AsyncCall_GasLimitConsumed_NoGasLeftForAsyncSave(t *testing.T) {
	parentCode := testcommon.GetTestSCCode("async-call-parent", "../../")
	childCode := testcommon.GetTestSCCode("async-call-child", "../../")

	for _, fixEnabled := range []bool{false, true} {
		gasProvided := uint64(103945)
		if fixEnabled {
			gasProvided = 103963
		}

		testcommon.BuildInstanceCallTest(t).
			WithEnableEpochsHandler(enableEpochsForRawHooksToggle(fixEnabled)).
			WithContracts(
				testcommon.CreateInstanceContract(testcommon.ParentAddress).
					WithCode(parentCode).
					WithBalance(1000),
				testcommon.CreateInstanceContract(testcommon.ChildAddress).
					WithCode(childCode).
					WithBalance(1000),
			).
			WithInput(testcommon.CreateTestContractCallInputBuilder().
				WithRecipientAddr(testcommon.ParentAddress).
				WithFunction(parentPerformAsyncCall).
				WithGasProvided(gasProvided).
				WithArguments([]byte{0}).
				Build()).
			WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
				stubBlockchainHook.GetUserAccountCalled = func(scAddress []byte) (vmcommon.UserAccountHandler, error) {
					if bytes.Equal(scAddress, testcommon.ParentAddress) {
						return &contextmock.StubAccount{
							Address: testcommon.ParentAddress,
							Balance: big.NewInt(1000),
						}, nil
					}
					return nil, testcommon.ErrAccountNotFound
				}
				stubBlockchainHook.GetCodeCalled = func(account vmcommon.UserAccountHandler) []byte {
					if bytes.Equal(testcommon.ParentAddress, account.AddressBytes()) {
						return parentCode
					}
					return nil
				}
				stubBlockchainHook.GetShardOfAddressCalled = func(address []byte) uint32 {
					if bytes.Equal(address, testcommon.ParentAddress) {
						return 0
					}
					return 1
				}
			}).
			AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
				verify.Ok() // no async save is done for legacy
			})
	}
}

func TestExecution_AsyncCall_GasLimitConsumed_Ok(t *testing.T) {
	parentCode := testcommon.GetTestSCCode("async-call-parent", "../../")
	childCode := testcommon.GetTestSCCode("async-call-child", "../../")

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(parentCode).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(childCode).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(1000000).
			WithArguments([]byte{0}).
			WithCurrentTxHash(make([]byte, vmhost.AddressSize)).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(scAddress []byte) (vmcommon.UserAccountHandler, error) {
				if bytes.Equal(scAddress, testcommon.ParentAddress) {
					return &contextmock.StubAccount{
						Address: testcommon.ParentAddress,
						Balance: big.NewInt(1000),
					}, nil
				}
				return nil, testcommon.ErrAccountNotFound
			}
			stubBlockchainHook.GetCodeCalled = func(account vmcommon.UserAccountHandler) []byte {
				if bytes.Equal(testcommon.ParentAddress, account.AddressBytes()) {
					return parentCode
				}
				return nil
			}
			stubBlockchainHook.GetShardOfAddressCalled = func(address []byte) uint32 {
				if bytes.Equal(address, testcommon.ParentAddress) {
					return 0
				}
				return 1
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				GasRemaining(0)
		})
}

func TestExecution_ManagedTransferAndExecuteWithReturnError(t *testing.T) {
	parentCode := testcommon.GetTestSCCode("transfer-with-return-error", "../../")
	childCode := testcommon.GetTestSCCode("transfer-with-return-error", "../../")

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(parentCode).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(childCode).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("test_execute_on_dest_context_with_error_return").
			WithArguments(testcommon.ChildAddress).
			WithGasProvided(10000000000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ReturnCode(vmcommon.Ok)
		})
}

func TestExecution_AsyncCall(t *testing.T) {
	// Scenario
	// Parent SC calls Child SC
	// Before asyncCall, Parent sets storage, makes a value transfer to ThirdParty and finishes some data
	// Parent performs asyncCall to Child with a sufficient amount of ERD, with arguments:
	//	* the address of ThirdParty
	//	* number of ERD the Child should send to ThirdParty
	//  * a string, to be set as the data on the transfer to ThirdParty
	// Child stores the received arguments to storage
	// Child performs two transfers:
	//	* to ThirdParty, sending the amount of ERD specified as argument in asyncCall
	//	* to the Vault, a fixed address known by the Child, sending exactly 4 ERD with the data provided by Parent
	// Child finishes with "thirdparty" if the transfer to ThirdParty was successful
	// Child finishes with "vault" if the transfer to Vault was successful
	// Parent callBack() verifies its arguments and expects both "thirdparty" and "vault"
	// Assertions: OutputAccounts for
	//		* Parent: negative balance delta (payment for child + thirdparty + vault => 2), storage
	//		* Child: zero balance delta, storage
	//		* ThirdParty: positive balance delta
	//		* Vault

	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using asyncCall().

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("async-call-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(116000).
			WithArguments([]byte{0}).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {

		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGas := uint64(4159)
			expectedChildGas := uint64(1297)
			expectedRemaining := uint64(110544)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 4177
				expectedChildGas = 1305
				expectedRemaining = 116000 - expectedParentGas - expectedChildGas
			}
			verify.Ok().
				GasUsed(testcommon.ParentAddress, expectedParentGas).
				GasUsed(testcommon.ChildAddress, expectedChildGas).
				GasRemaining(expectedRemaining).
				Balance(testcommon.ParentAddress, 1000).
				Balance(testcommon.ChildAddress, 1000).
				BalanceDelta(testcommon.ThirdPartyAddress, 6).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte{0}, []byte("thirdparty"), []byte("vault"), []byte{0}, []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(4)),
				)
		})
}

func TestExecution_AsyncCall_ChildFails(t *testing.T) {
	// Scenario
	// Identical to TestExecution_AsyncCall(), except that the child is
	// instructed to call signalError().
	// Because "vault" was not received by the callBack(), the Parent sends 4 ERD
	// to the Vault directly.

	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using asyncCall().
	txHash := []byte("txhash..........................")
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("async-call-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(1000000).
			WithArguments([]byte{1}).
			WithCurrentTxHash(txHash).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 3000
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGas := uint64(997159)
			expectedRemaining := uint64(2841)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 997170
				expectedRemaining = 1000000 - expectedParentGas
			}
			verify.Ok().
				GasUsed(testcommon.ParentAddress, expectedParentGas).
				GasUsed(testcommon.ChildAddress, 0).
				GasRemaining(expectedRemaining).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
				)
		})
}

func TestExecution_AsyncCall_Promises(t *testing.T) {
	// same scenario as in TestExecution_AsyncCall
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("async-promises-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(116000).
			WithArguments([]byte{0}, big.NewInt(2000).Bytes(), big.NewInt(1000).Bytes()).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGas := uint64(5375)
			expectedChildGas := uint64(1297)
			expectedRemaining := uint64(109328)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 5459
				expectedChildGas = 1305
				expectedRemaining = 116000 - expectedParentGas - expectedChildGas
			}
			verify.Ok().
				GasUsed(testcommon.ParentAddress, expectedParentGas).
				GasUsed(testcommon.ChildAddress, expectedChildGas).
				GasRemaining(expectedRemaining).
				Balance(testcommon.ParentAddress, 1000).
				Balance(testcommon.ChildAddress, 1000).
				BalanceDelta(testcommon.ThirdPartyAddress, 6).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte{0}, []byte("thirdparty"), []byte("vault"), []byte{0}, []byte("succ")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(4)),
				)
		})
}

func TestExecution_AsyncCall_Promises_ChildFails(t *testing.T) {
	// same scenario as in TestExecution_AsyncCall_ChildFails
	txHash := []byte("txhash..........................")
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("async-promises-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(1000000).
			WithArguments([]byte{1}, big.NewInt(2000).Bytes(), big.NewInt(1000).Bytes()).
			WithCurrentTxHash(txHash).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 3000
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGas := uint64(7252)
			expectedRemaining := uint64(992748)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 7330
				expectedRemaining = 1000000 - expectedParentGas
			}
			verify.Ok().
				GasUsed(testcommon.ParentAddress, expectedParentGas).
				GasUsed(testcommon.ChildAddress, 0).
				GasRemaining(expectedRemaining).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte("succCallbackErr")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
				)
		})
}

func TestExecution_AsyncCall_CallBackFails(t *testing.T) {
	// Scenario
	// Identical to TestExecution_AsyncCall(), except that the callback is
	// instructed to call signalError().

	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using asyncCall().

	txHash := []byte("txhash..........................")
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("async-call-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(200000).
			WithArguments([]byte{0, 3}).
			WithCurrentTxHash(txHash).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGas := uint64(198656)
			expectedChildGas := uint64(1297)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 198648
				expectedChildGas = 1305
			}
			verify.
				Ok().
				// TODO matei-p enable this for R2
				//UserError().

				//ReturnMessage("callBack error").
				GasUsed(testcommon.ParentAddress, expectedParentGas).
				GasUsed(testcommon.ChildAddress, expectedChildGas).
				// TODO Why is there a minuscule amount of gas remaining after the callback
				// fails? This is supposed to be 0.
				GasRemaining(47).
				BalanceDelta(testcommon.ThirdPartyAddress, 6).
				BalanceDelta(testcommon.ChildAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				// 'user error' is no longer present because of the commented lines in finishAsyncLocalExecution() / ascynLocal.go
				// (return code and return message are no longet set from callbackVMOutput, in order to keep local/cross-shard responses consistent)
				// ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault"), []byte("user error")).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(4)),
				)
		})
}

func TestExecution_AsyncCall_Promises_CallBackFails(t *testing.T) {
	// same scenario as in TestExecution_AsyncCall_CallBackFails
	txHash := []byte("txhash..........................")
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("async-promises-parent", "../../")).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ChildAddress).
				WithCode(testcommon.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(200000).
			WithArguments([]byte{0, 3}, big.NewInt(2000).Bytes(), big.NewInt(1000).Bytes()).
			WithCurrentTxHash(txHash).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedParentGas := uint64(106813)
			expectedChildGas := uint64(1297)
			expectedRemaining := uint64(91890)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 106873
				expectedChildGas = 1305
				expectedRemaining = 200000 - expectedParentGas - expectedChildGas
			}
			verify.
				Ok().
				// TODO matei-p enable this for R2
				//UserError().
				//ReturnMessage("callBack error").
				GasUsed(testcommon.ParentAddress, expectedParentGas).
				GasUsed(testcommon.ChildAddress, expectedChildGas).
				GasRemaining(expectedRemaining).
				BalanceDelta(testcommon.ThirdPartyAddress, 6).
				BalanceDelta(testcommon.ChildAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				// 'user error' is no longer present because of the commented lines in finishAsyncLocalExecution() / ascynLocal.go
				// (return code and return message are no longet set from callbackVMOutput, in order to keep local/cross-shard responses consistent)
				// ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault"), []byte("user error")).
				ReturnData(testcommon.ParentFinishA, testcommon.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyA).WithValue(testcommon.ParentDataA),
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey(testcommon.ParentKeyB).WithValue(testcommon.ParentDataB),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey(testcommon.ChildKey).WithValue(testcommon.ChildData),
				).
				Transfers(
					testcommon.CreateTransferEntry(testcommon.ParentAddress, testcommon.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					testcommon.CreateTransferEntry(testcommon.ChildAddress, testcommon.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(4)),
				)
		})
}

func TestExecution_CreateNewContract_Success(t *testing.T) {
	childCode := testcommon.GetTestSCCode("init-correct", "../../")
	childAddress := testcommon.MakeTestSCAddressWithDefaultVM("newAddress")
	l := len(childCode)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("deployer", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("deployChildContract").
			WithGasProvided(1_000_000).
			WithArguments([]byte{'A'}, []byte{0}).
			WithCurrentTxHash([]byte("txhash")).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetStorageDataCalled = func(address []byte, key []byte) ([]byte, uint32, error) {
				if bytes.Equal(address, testcommon.ParentAddress) {
					if bytes.Equal(key, []byte{'A'}) {
						return childCode, 0, nil
					}
					return nil, 0, nil
				}
				return nil, 0, vmhost.ErrInvalidAccount
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			expectedGasUsed := uint64(16395)
			expectedChildGas := uint64(590)
			expectedGasRemaining := uint64(983015)
			if host.Runtime().FixCorrectSmallIntAndGasLimits() {
				expectedGasUsed = 22047
				expectedGasRemaining = 977363
			}
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed += 515
				expectedChildGas = 591
				expectedGasRemaining = 1_000_000 - expectedGasUsed - expectedChildGas
			}
			verify.Ok().
				Balance(testcommon.ParentAddress, 1000).
				GasUsed(testcommon.ParentAddress, expectedGasUsed).
				GasRemaining(expectedGasRemaining).
				BalanceDelta(childAddress, 42).
				Code(childAddress, childCode).
				CodeMetadata(childAddress, []byte{1, 0}).
				CodeDeployerAddress(childAddress, testcommon.ParentAddress).
				GasUsed(childAddress, expectedChildGas).
				ReturnData([]byte{byte(l / 256), byte(l % 256)}, []byte("init successful"), []byte("succ")).
				Storage().
				Logs(vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    testcommon.ParentAddress,
					Topics:     [][]byte{{42}, childAddress},
					Data:       vmcommon.FormatLogDataForCall("DeploySmartContract", "init", [][]byte{{0}}),
				})
		})
}

func TestExecution_DeployNewContractFromExistingCode_Success(t *testing.T) {
	sourceAddress := testcommon.MakeTestSCAddress("sourceAddress")
	sourceCode := testcommon.GetTestSCCode("init-correct", "../../")
	generatedNewAddress := testcommon.MakeTestSCAddressWithDefaultVM("newAddress")

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(sourceAddress).
				WithCode(sourceCode).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("deployer-fromanother-contract", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("deployCodeFromAnotherContract").
			WithArguments(sourceAddress).
			WithGasProvided(1_000_000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				Code(generatedNewAddress, sourceCode).
				CodeMetadata(generatedNewAddress, testcommon.DefaultCodeMetadata).
				ReturnData(
					// returned by the new deployed contract from the existing source code
					[]byte("init successful"),
					// returned by the deployer contract
					[]byte("succ"),
				).
				Logs(vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    testcommon.ParentAddress,
					Topics:     [][]byte{{42}, generatedNewAddress},
					Data:       vmcommon.FormatLogDataForCall("DeployFromSource", "init", [][]byte{}),
				})
		})
}

func TestExecution_UpgradeContractFromExistingCode_Success(t *testing.T) {
	initialAddress := testcommon.MakeTestSCAddress("destAddress")
	initialCode := testcommon.GetTestSCCode("init-simple", "../../")
	sourceAddress := testcommon.MakeTestSCAddress("sourceAddress")
	sourceCode := testcommon.GetTestSCCode("init-correct", "../../")

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(sourceAddress).
				WithOwner(testcommon.UserAddress).
				WithCode(sourceCode).
				WithBalance(1000),
			testcommon.CreateInstanceContract(initialAddress).
				WithOwner(testcommon.ParentAddress).
				WithCode(initialCode).
				WithBalance(1000),
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithOwner(testcommon.UserAddress).
				WithCode(testcommon.GetTestSCCode("upgrader-fromanother-contract", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.UserAddress).
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("upgradeCodeFromAnotherContract").
			WithArguments(initialAddress, sourceAddress).
			WithGasProvided(1_000_000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					// returned by the replaced contract code
					[]byte("init successful"),
				)
		})
}

func TestExecution_CreateNewContract_Fail(t *testing.T) {
	childCode := testcommon.GetTestSCCode("init-correct", "../../")

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("deployer", "../../")).
				WithBalance(1000),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithFunction("deployChildContract").
			WithGasProvided(1_000_000).
			WithArguments([]byte{'A'}, []byte{1}).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetStorageDataCalled = func(address []byte, key []byte) ([]byte, uint32, error) {
				if bytes.Equal(address, testcommon.ParentAddress) {
					if bytes.Equal(key, []byte{'A'}) {
						return childCode, 0, nil
					}
					return nil, 0, nil
				}
				return nil, 0, vmhost.ErrInvalidAccount
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage("error signalled by smartcontract")
		})
}

func TestExecution_CreateNewContract_IsSmartContract(t *testing.T) {
	childCode := testcommon.GetTestSCCode("deployer-child", "../../")

	newAddrPrefix := "newAddr_"
	ownerNonce := uint64(23)
	parentAddress := testcommon.MakeTestSCAddress(fmt.Sprintf("%s_%d", newAddrPrefix, 24))
	childAddress := testcommon.MakeTestSCAddress(fmt.Sprintf("%s_%d", newAddrPrefix, 25))

	var createdNewAddr [][]byte

	input := testcommon.CreateTestContractCreateInputBuilder().
		WithCallValue(1000).
		WithGasProvided(100_000).
		WithContractCode(testcommon.GetTestSCCode("deployer-parent", "../../")).
		WithArguments(parentAddress, childCode).
		Build()

	testcommon.BuildInstanceCreatorTest(t).
		WithInput(input).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(address []byte) (vmcommon.UserAccountHandler, error) {
				strAddress := string(address)
				if strAddress == string(childAddress) {
					return nil, errors.New("not found")
				}
				return &contextmock.StubAccount{
					Nonce: 24,
				}, nil
			}
			stubBlockchainHook.NewAddressCalled = func(creatorAddress []byte, nonce uint64, vmType []byte) ([]byte, error) {
				ownerNonce++
				createdNewAddr = append(createdNewAddr, testcommon.MakeTestSCAddress(fmt.Sprintf("%s_%d", newAddrPrefix, ownerNonce)))
				return createdNewAddr[len(createdNewAddr)-1], nil
			}
			stubBlockchainHook.IsSmartContractCalled = func(address []byte) bool {
				outputAccounts := host.Output().GetOutputAccounts()
				_, isSmartContract := outputAccounts[string(address)]
				return isSmartContract
			}
		}).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte("succ")). /* returned from child contract init */
				Logs(vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    createdNewAddr[0],
					Topics:     [][]byte{{42}, createdNewAddr[1]},
					Data:       vmcommon.FormatLogDataForCall("DeploySmartContract", "init", [][]byte{createdNewAddr[0]}),
				})
		})
}

func TestExecution_Mocked_Wasmer_Instances(t *testing.T) {
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						host.Output().Finish([]byte("parent returns this"))
						_ = host.Metering().UseGasBounded(500)
						_, err := host.Storage().SetStorage([]byte("parent"), []byte("parent storage"))
						require.Nil(t, err)
						childInput := testcommon.DefaultTestContractCallInput()
						childInput.AsyncArguments = &vmcommon.AsyncArguments{
							CallID:       []byte{},
							CallerCallID: []byte{},
						}
						childInput.CallerAddr = testcommon.ParentAddress
						childInput.RecipientAddr = testcommon.ChildAddress
						childInput.CallValue = big.NewInt(4)
						childInput.Function = "doSomething"
						childInput.GasProvided = 1000
						_, _, err = host.ExecuteOnDestContext(childInput)
						require.Nil(t, err)
						return parentInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(0).
				WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
					childInstance.AddMockMethod("doSomething", func() *contextmock.InstanceMock {
						host := childInstance.Host
						host.Output().Finish([]byte("child returns this"))
						_ = host.Metering().UseGasBounded(100)
						_, err := host.Storage().SetStorage([]byte("child"), []byte("child storage"))
						require.Nil(t, err)
						return childInstance
					})
				}),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(1000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				// testcommon.ParentAddress
				Balance(testcommon.ParentAddress, 1000).
				BalanceDelta(testcommon.ParentAddress, -4).
				GasUsed(testcommon.ParentAddress, 547).
				BalanceDelta(testcommon.ChildAddress, 4).
				GasUsed(testcommon.ChildAddress, 146).
				GasRemaining(307).
				ReturnData([]byte("parent returns this"), []byte("child returns this")).
				Storage(
					testcommon.CreateStoreEntry(testcommon.ParentAddress).WithKey([]byte("parent")).WithValue([]byte("parent storage")),
					testcommon.CreateStoreEntry(testcommon.ChildAddress).WithKey([]byte("child")).WithValue([]byte("child storage")),
				)
		})
	assert.Nil(t, err)
}

func TestExecution_Mocked_Warm_Instances_Same_Contract_Same_Address(t *testing.T) {
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						instance := contextmock.GetMockInstance(host)

						vmhooks.FailExecution(host, vmhost.ErrNotEnoughGas)

						childInput := testcommon.DefaultTestContractCallInput()
						childInput.CallerAddr = testcommon.ParentAddress
						childInput.RecipientAddr = testcommon.ParentAddress
						childInput.CallValue = big.NewInt(4)
						childInput.Function = "doSomething"
						childInput.GasProvided = 1000
						_, _, err := host.ExecuteOnDestContext(childInput)
						require.NotNil(t, err)

						return instance
					})
					parentInstance.AddMockMethod("doSomething", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						instance := contextmock.GetMockInstance(host)
						host.Runtime().SignalUserError("my user error")
						return instance
					})
				}),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(2000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas()
		})
	assert.Nil(t, err)
}

func TestExecution_Mocked_Warm_Instances_Same_Contract_Different_Address(t *testing.T) {
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(1000).
				WithCodeHash(UniqueCodeHash).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						instance := contextmock.GetMockInstance(host)

						vmhooks.FailExecution(host, vmhost.ErrNotEnoughGas)

						childInput := testcommon.DefaultTestContractCallInput()
						childInput.CallerAddr = testcommon.ParentAddress
						childInput.RecipientAddr = testcommon.ChildAddress
						childInput.CallValue = big.NewInt(4)
						childInput.Function = "doSomething"
						childInput.GasProvided = 1000
						_, _, err := host.ExecuteOnDestContext(childInput)
						require.NotNil(t, err)

						return instance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(1000).
				WithCodeHash(UniqueCodeHash).
				WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
					childInstance.AddMockMethod("doSomething", func() *contextmock.InstanceMock {
						host := childInstance.Host
						instance := contextmock.GetMockInstance(host)
						host.Runtime().SignalUserError("my user error")
						return instance
					})
				}),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(2000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.OutOfGas()
		})
	require.Nil(t, err)
}

func TestExecution_Mocked_ClearReturnData(t *testing.T) {
	zero := "zero"
	one := "one"
	two := "two"
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						instance := contextmock.GetMockInstance(host)
						childInput := testcommon.DefaultTestContractCallInput()
						childInput.CallerAddr = testcommon.ParentAddress
						childInput.RecipientAddr = testcommon.ChildAddress
						childInput.Function = "doSomething"
						childInput.GasProvided = 1000
						returnValue := contracts.ExecuteOnDestContextInMockContracts(host, childInput)
						assert.Equal(t, int32(0), returnValue)

						instance.BreakpointValue = 0
						returnData := vmhooks.GetReturnDataWithHostAndTypedArgs(host, 0)
						assert.Equal(t, vmhost.BreakpointNone, instance.BreakpointValue)
						assert.Equal(t, zero, string(returnData))

						instance.BreakpointValue = 0
						returnData = vmhooks.GetReturnDataWithHostAndTypedArgs(host, 1)
						assert.Equal(t, vmhost.BreakpointNone, instance.BreakpointValue)
						assert.Equal(t, one, string(returnData))

						instance.BreakpointValue = 0
						returnData = vmhooks.GetReturnDataWithHostAndTypedArgs(host, 2)
						assert.Equal(t, vmhost.BreakpointNone, instance.BreakpointValue)
						assert.Equal(t, two, string(returnData))

						instance.BreakpointValue = 0
						vmhooks.DeleteFromReturnDataWithHost(host, 0)
						returnData = vmhooks.GetReturnDataWithHostAndTypedArgs(host, 0)
						assert.Equal(t, vmhost.BreakpointNone, instance.BreakpointValue)
						assert.Equal(t, one, string(returnData))

						instance.BreakpointValue = 0
						returnData = vmhooks.GetReturnDataWithHostAndTypedArgs(host, 1)
						assert.Equal(t, vmhost.BreakpointNone, instance.BreakpointValue)
						assert.Equal(t, two, string(returnData))

						instance.BreakpointValue = 0
						vmhooks.DeleteFromReturnDataWithHost(host, 0)
						vmhooks.DeleteFromReturnDataWithHost(host, 0)
						remainingReturnData := host.Output().ReturnData()
						assert.Equal(t, remainingReturnData, [][]byte{})
						assert.Equal(t, vmhost.BreakpointNone, instance.BreakpointValue)

						// Negative and out-of-bounds indices should safely do nothing
						require.NotPanics(t, func() {
							vmhooks.DeleteFromReturnDataWithHost(host, -1)
							vmhooks.DeleteFromReturnDataWithHost(host, 100)
						})
						assert.Equal(t, [][]byte{}, host.Output().ReturnData())

						instance.BreakpointValue = 0
						vmhooks.CleanReturnDataWithHost(host)
						returnData = vmhooks.GetReturnDataWithHostAndTypedArgs(host, 0)
						assert.Equal(t, vmhost.BreakpointExecutionFailed, instance.BreakpointValue)
						assert.Nil(t, returnData)

						instance.BreakpointValue = 0
						returnData = vmhooks.GetReturnDataWithHostAndTypedArgs(host, -1)
						assert.Equal(t, vmhost.BreakpointOutOfGas, instance.BreakpointValue)
						assert.Nil(t, returnData)

						return instance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(0).
				WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
					childInstance.AddMockMethod("doSomething", func() *contextmock.InstanceMock {
						host := childInstance.Host
						instance := contextmock.GetMockInstance(host)
						host.Output().Finish([]byte(zero))
						host.Output().Finish([]byte(one))
						host.Output().Finish([]byte(two))
						return instance
					})
				}),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(1000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			// No assertions here, because they were performed during the instance call
		})
	require.Nil(t, err)
}

var codeOpcodes = testcommon.GetTestSCCode("opcodes", "../../")

func TestExecution_Opcodes_MemoryGrow(t *testing.T) {
	maxGrows := uint32(math.MaxUint32)
	maxDelta := uint32(10)
	argDelta := int64(10)
	runMemGrowTest(t, maxGrows, maxDelta, argDelta, 10, vmcommon.Ok)
}

func TestExecution_Opcodes_MemoryGrow_Limit(t *testing.T) {
	maxGrows := uint32(10)
	maxDelta := uint32(10)
	runMemGrowTest(t, maxGrows, maxDelta, int64(maxDelta), int64(maxGrows-1), vmcommon.Ok)
	runMemGrowTest(t, maxGrows, maxDelta, int64(maxDelta), int64(maxGrows), vmcommon.Ok)
	runMemGrowTest(t, maxGrows, maxDelta, int64(maxDelta), int64(maxGrows+1), vmcommon.ExecutionFailed)
}

func TestExecution_Opcodes_MemoryGrowDelta(t *testing.T) {
	maxGrows := uint32(10)
	maxDelta := uint32(10)
	runMemGrowTest(t, maxGrows, maxDelta, int64(maxDelta-1), 1, vmcommon.Ok)
	runMemGrowTest(t, maxGrows, maxDelta, int64(maxDelta), 1, vmcommon.Ok)
	runMemGrowTest(t, maxGrows, maxDelta, int64(maxDelta+1), 1, vmcommon.ExecutionFailed)
}

func BenchmarkOpcodeMemoryGrow(b *testing.B) {
	maxGrows := uint32(math.MaxUint32)
	maxDelta := uint32(10)
	argDelta := int64(10)
	runMemGrowTest(b, maxGrows, maxDelta, argDelta, int64(b.N), vmcommon.Ok)
}

func runMemGrowTest(
	tb testing.TB,
	maxMemGrow uint32,
	maxMemGrowDelta uint32,
	argMemGrowDelta int64,
	reps int64,
	expectedRetCode vmcommon.ReturnCode,
) {
	repsBigInt := big.NewInt(reps)
	repsBytes := vmhost.PadBytesLeft(repsBigInt.Bytes(), 8)

	deltaBigInt := big.NewInt(argMemGrowDelta)
	deltaBytes := vmhost.PadBytesLeft(deltaBigInt.Bytes(), 8)

	testcommon.BuildInstanceCallTest(tb).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(codeOpcodes)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(80000).
			WithFunction("memGrowDelta").
			WithArguments(repsBytes, deltaBytes).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			// the limits are part of the executor's instance config, which a gas schedule change
			// rebuilds; changing the host's parsed gas schedule alone would not reach the executor
			gasSchedule := copyGasScheduleMap(host.GetGasScheduleMap())
			gasSchedule["WASMOpcodeCost"]["MaxMemoryGrow"] = uint64(maxMemGrow)
			gasSchedule["WASMOpcodeCost"]["MaxMemoryGrowDelta"] = uint64(maxMemGrowDelta)
			host.GasScheduleChange(gasSchedule)
		}).
		AndAssertResults(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ReturnCode(expectedRetCode)
			if expectedRetCode == vmcommon.ExecutionFailed {
				vmOutput := verify.VmOutput
				require.Len(tb, vmOutput.Logs, 1)
				require.Contains(tb, string(vmOutput.Logs[0].GetFirstDataItem()), vmhost.ErrMemoryLimit.Error())
			}
		})
}

func copyGasScheduleMap(gasSchedule config.GasScheduleMap) config.GasScheduleMap {
	result := make(config.GasScheduleMap, len(gasSchedule))
	for section, costs := range gasSchedule {
		result[section] = make(map[string]uint64, len(costs))
		for name, cost := range costs {
			result[section][name] = cost
		}
	}
	return result
}

func TestExecution_Opcodes_MemGrowWrongIndex(t *testing.T) {
	code := testcommon.GetTestSCCode("memgrow-wrong", "../../")
	reps := int64(1)
	repsBigInt := big.NewInt(reps)
	repsBytes := vmhost.PadBytesLeft(repsBigInt.Bytes(), 8)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(code)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(80000).
			WithFunction("memGrowWrongIndex").
			WithArguments(repsBytes).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_Opcodes_MemorySize(t *testing.T) {
	reps := big.NewInt(10000)
	repsBytes := vmhost.PadBytesLeft(reps.Bytes(), 8)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(codeOpcodes)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(1000000).
			WithFunction("memSize").
			WithArguments(repsBytes).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok()
		})
}

func TestExecutionRuntimeCodeSizeUpgradeContract(t *testing.T) {
	oldCode := testcommon.GetTestSCCode("answer", "../../")
	newCode := testcommon.GetTestSCCode("counter", "../../")

	expectedCodeSize := uint64(len(newCode))

	testCase := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithOwner(testcommon.UserAddress).
				WithCode(oldCode)).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.UserAddress).
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(1_000_000).
			WithFunction("answer").
			Build())

	testCase.
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok()
			require.Equal(t,
				uint64(len(oldCode)),
				host.Runtime().GetSCCodeSize())
		})

	testCase.
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithCallerAddr(testcommon.UserAddress).
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(1_000_000).
			WithFunction(vmhost.UpgradeFunctionName).
			WithArguments(newCode, testcommon.DefaultCodeMetadata).
			Build())

	testCase.AndAssertResultsWithoutReset(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
		verify.Ok()
		require.Equal(t,
			expectedCodeSize,
			host.Runtime().GetSCCodeSize())
	})
}

func TestExecution_WarmInstance_ExecutionStatus(t *testing.T) {
	testCase := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCode("breakpoint", "../../")))

	makeInput := func(behaviour byte) *vmcommon.ContractCallInput {
		return testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("testFunc").
			WithArguments([]byte{behaviour}).
			Build()
	}

	vmInputOk := makeInput(0)
	vmInputUserError := makeInput(1)
	vmInputExecutionFailed := makeInput(2)

	testCase.WithInput(vmInputOk).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{100}).ReturnMessage("")
		})

	testCase.WithInput(vmInputUserError).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.UserError().ReturnData().ReturnMessage("exit here")
		})

	testCase.WithInput(vmInputOk).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{100}).ReturnMessage("")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputOk).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{100}).ReturnMessage("")
		})
}

func TestExecution_Mocked_OnSameFollowedByOnDest(t *testing.T) {
	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						host.Output().Finish([]byte("parent returns this"))
						_ = host.Metering().UseGasBounded(500)
						vmhooks.ExecuteOnSameContextWithTypedArgs(host, 1000, big.NewInt(4), []byte("doSomething"), testcommon.ChildAddress, make([][]byte, 2))
						return parentInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.ChildAddress).
				WithBalance(100).
				WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
					childInstance.AddMockMethod("doSomething", func() *contextmock.InstanceMock {
						host := childInstance.Host
						host.Output().Finish([]byte("child returns this"))
						_ = host.Metering().UseGasBounded(100)
						vmhooks.ExecuteOnDestContextWithTypedArgs(host, 100, big.NewInt(2), []byte("doSomethingNephew"), testcommon.NephewAddress, make([][]byte, 2), true)
						return childInstance
					})
				}),
			testcommon.CreateMockContract(testcommon.NephewAddress).
				WithBalance(0).
				WithMethods(func(nephewInstance *contextmock.InstanceMock, config interface{}) {
					nephewInstance.AddMockMethod("doSomethingNephew", func() *contextmock.InstanceMock {
						host := nephewInstance.Host
						host.Output().Finish([]byte("newphew returns this"))
						caller := host.Runtime().GetVMInput().CallerAddr
						if bytes.Equal(caller, testcommon.ParentAddress) {
							host.Output().Finish([]byte("OK"))
						}
						return nephewInstance
					})
				}),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(1000).
			WithFunction("callChild").
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			accountHandler, _ := world.GetUserAccount(testcommon.ParentAddress)
			(accountHandler.(*worldmock.Account)).Storage["child"] = testcommon.ChildData
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte("parent returns this"), []byte("child returns this"), []byte("newphew returns this"), []byte("OK"))
		})
	require.Nil(t, err)
}

// makeBytecodeWithLocals rewrites the bytecode of "answer" to change the
// number of i64 locals it instantiates
func makeBytecodeWithLocals(numLocals uint64) []byte {
	originalCode := testcommon.GetTestSCCode("answer-locals", "../../")

	firstSlice := originalCode[:0x66]
	secondSlice := originalCode[0x67:]

	encodedNumLocals := vmhost.U64ToLEB128(numLocals)
	extraBytes := len(encodedNumLocals) - 1

	result := make([]byte, 0)
	result = append(result, firstSlice...)
	result = append(result, encodedNumLocals...)
	result = append(result, secondSlice...)

	result[0x5F] = byte(int(result[0x5F]) + extraBytes)
	result[0x64] = byte(int(result[0x64]) + extraBytes)

	return result
}

// modifyERC20BytecodeWithCustomTransferEvent rewrites the bytecode of the ERC20
// contract to change the first bytes of its transferEvent bytes
func modifyERC20BytecodeWithCustomTransferEvent(erc20Bytecode []byte, replaceBytes []byte) {
	transferEventBytecodeOffset := 0x144B

	for i, b := range replaceBytes {
		erc20Bytecode[transferEventBytecodeOffset+i] = b
	}
}

func runNContractsForHostAndVerify(tb testing.TB, host vmhost.VMHost, input *vmcommon.ContractCallInput, n int) {
	for i := 0; i < n; i++ {
		vmOutput, err := host.RunSmartContractCall(input)
		verify := testcommon.NewVMOutputVerifier(tb, vmOutput, err)
		verify.Ok()
	}
}
