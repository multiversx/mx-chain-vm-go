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
	test "github.com/multiversx/mx-chain-vm-go/testcommon"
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
var newAddress = test.MakeTestSCAddress("new smartcontract")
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
	test.ParentCompilationCostSameCtx = uint64(len(test.GetTestSCCode("exec-same-ctx-parent", "../../", "../../../")))
	test.ChildCompilationCostSameCtx = uint64(len(test.GetTestSCCode("exec-same-ctx-child", "../../", "../../../")))

	test.ParentCompilationCostDestCtx = uint64(len(test.GetTestSCCode("exec-dest-ctx-parent", "../../", "../../../")))
	test.ChildCompilationCostDestCtx = uint64(len(test.GetTestSCCode("exec-dest-ctx-child", "../../", "../../../")))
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("misc", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(100000).
			WithFunction("iterate_over_byte_array").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData(returnData...)
		})
}

func TestExecution_DeployNewAddressErr(t *testing.T) {
	errNewAddress := errors.New("new address error")

	input := test.CreateTestContractCreateInputBuilder().
		WithGasProvided(1000).
		WithContractCode([]byte("contract")).
		Build()

	test.BuildInstanceCreatorTest(t).
		WithInput(input).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(address []byte) (vmcommon.UserAccountHandler, error) {
				require.Equal(t, input.CallerAddr, address)
				return &contextmock.StubAccount{}, nil
			}
			stubBlockchainHook.NewAddressCalled = func(creatorAddress []byte, nonce uint64, vmType []byte) ([]byte, error) {
				require.Equal(t, input.CallerAddr, creatorAddress)
				require.Equal(t, uint64(0), nonce)
				require.Equal(t, test.DefaultVMType, vmType)
				return nil, errNewAddress
			}
		}).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage(errNewAddress.Error())
		})
}

func TestExecution_DeployOutOfGas(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(8).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error())
		})
}

func TestExecution_DeployNotWASM(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(9).
			WithContractCode([]byte("not WASM")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_DeployWASM_WrongInit_Wasmer2(t *testing.T) {
	testExecutionDeployWASMWrongInit(t, wasmer2.ExecutorFactory())
}

func testExecutionDeployWASMWrongInit(t *testing.T, executorFactory executor.ExecutorAbstractFactory) {
	test.BuildInstanceCreatorTest(t).
		WithExecutorFactory(executorFactory).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithContractCode(test.GetTestSCCode("init-wrong", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_DeployWASM_WrongMethods(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithContractCode(test.GetTestSCCode("signatures", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
		input := test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithContractCode(test.GetTestSCCode("init-correct", "../../")).
			WithCallValue(88).
			WithArguments([]byte{0}).
			Build()
		test.BuildInstanceCreatorTest(t).
			WithEnableEpochsHandler(enableEpochsForRawHooksToggle(fixEnabled)).
			WithInput(input).
			WithAddress(newAddress).
			AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments().
			WithContractCode(test.GetTestSCCodeFromWat("init-simple-popcnt", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte{3})
		})
}

func TestExecution_DeployWASM_AtMaximumLocals(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(100000).
			WithCallValue(88).
			WithContractCode(makeBytecodeWithLocals(WASMLocalsLimit)).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok()
		})
}

func TestExecution_DeployWASM_MoreThanMaximumLocals(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithContractCode(makeBytecodeWithLocals(WASMLocalsLimit + 1)).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_DeployWASM_Init_Errors(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments([]byte{1}).
			WithContractCode(test.GetTestSCCode("init-correct", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.UserError()
		})
}

func TestExecution_DeployWASM_Init_InfiniteLoop_Errors(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments([]byte{2}).
			WithContractCode(test.GetTestSCCode("init-correct", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.OutOfGas()
		})
}

func TestExecution_ManyDeployments(t *testing.T) {
	if testing.Short() {
		t.Skip("not a short test")
	}

	ownerNonce := uint64(23)
	numDeployments := 1000

	tester := test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(100000).
			WithCallValue(88).
			WithCallerAddr([]byte("owner")).
			WithContractCode(test.GetTestSCCode("init-simple", "../../")).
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
		tester.AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok()
		})
	}
}

func TestExecution_MultipleInstances_SameVMHooks(t *testing.T) {
	code := test.GetTestSCCode("counter", "../../")

	input := test.DefaultTestContractCallInput()
	input.GasProvided = 1000000
	input.Function = get

	defaultFactory := testexecutor.NewDefaultTestExecutorFactory(t)
	executorFactory := executorwrapper.SimpleWrappedExecutorFactory(defaultFactory)
	host1 := test.NewTestHostBuilder(t).
		WithExecutorFactory(executorFactory).
		WithBlockchainHook(test.BlockchainHookStubForCall(code, nil)).
		Build()
	defer func() {
		host1.Reset()
	}()
	_, _, _, _, runtimeContext1, _, _ := host1.GetContexts()
	runtimeContextMock := contextmock.NewRuntimeContextWrapper(&runtimeContext1)
	host1.SetRuntimeContext(runtimeContextMock)

	for i := 0; i < 5; i++ {
		vmOutput, err := host1.RunSmartContractCall(input)
		verify := test.NewVMOutputVerifier(t, vmOutput, err)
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
	code := test.GetTestSCCode("counter", "../../")

	input := test.DefaultTestContractCallInput()
	input.GasProvided = 1000000
	input.Function = get

	executorFactory1 := executorwrapper.SimpleWrappedExecutorFactory(wasmer2.ExecutorFactory())
	host1 := test.NewTestHostBuilder(t).
		WithExecutorFactory(executorFactory1).
		WithBlockchainHook(test.BlockchainHookStubForCall(code, nil)).
		Build()
	defer func() {
		host1.Reset()
	}()
	_, _, _, _, runtimeContext1, _, _ := host1.GetContexts()
	runtimeContextMock := contextmock.NewRuntimeContextWrapper(&runtimeContext1)
	host1.SetRuntimeContext(runtimeContextMock)

	executorFactory2 := executorwrapper.SimpleWrappedExecutorFactory(wasmer2.ExecutorFactory())
	host2 := test.NewTestHostBuilder(t).
		WithExecutorFactory(executorFactory2).
		WithBlockchainHook(test.BlockchainHookStubForCall(code, nil)).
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
	code := test.GetTestSCCode("counter", "../../")

	input := test.DefaultTestContractCallInput()
	input.GasProvided = 1000000
	input.Function = get

	interHostsChan := make(chan string)
	host1Chan := make(chan string)

	host1 := test.NewTestHostBuilder(t).
		WithBlockchainHook(test.BlockchainHookStubForCall(code, nil)).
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

	host2 := test.NewTestHostBuilder(t).
		WithBlockchainHook(test.BlockchainHookStubForCall(code, nil)).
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

	verify1 := test.NewVMOutputVerifier(t, vmOutput1, err1)
	verify1.Ok()

	verify2 := test.NewVMOutputVerifier(t, vmOutput2, err2)
	verify2.Ok()
}

func TestExecution_Deploy_DisallowFloatingPoint(t *testing.T) {
	test.BuildInstanceCreatorTest(t).
		WithInput(test.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithCallValue(88).
			WithArguments([]byte{2}).
			WithContractCode(test.GetTestSCCode("num-with-fp", "../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

		inputBuilder := test.CreateTestContractCreateInputBuilder().
			WithContractCode(test.GetTestSCCode("init-correct", "../../")).
			WithCallValue(88).
			WithArguments([]byte{0})

		testCase := test.BuildInstanceCreatorTest(t).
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
		testCase.AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
		testCase.AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	inputBuilder := test.CreateTestContractCallInputBuilder().
		WithRecipientAddr(test.ParentAddress).
		WithFunction("wasteGas")

	testCase := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(contracts.WasteGasParentMock)).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			setZeroCodeCosts(host)
		})

	testConfig.GasProvided = math.MaxUint64
	inputBuilder.WithGasProvided(testConfig.GasProvided)
	testCase.WithInput(inputBuilder.Build())
	_, _, err := testCase.RunTest(nil, true, test.RunTest)
	require.ErrorIs(t, err, vmhost.ErrInvalidGasProvided)

	testConfig.GasProvided = math.MaxInt64 + 1
	inputBuilder.WithGasProvided(testConfig.GasProvided)
	testCase.WithInput(inputBuilder.Build())
	_, _, err = testCase.RunTest(nil, true, test.RunTest)
	require.ErrorIs(t, err, vmhost.ErrInvalidGasProvided)

	testConfig.GasProvided = math.MaxInt64
	inputBuilder.WithGasProvided(testConfig.GasProvided)
	testCase.WithInput(inputBuilder.Build())
	_, _ = testCase.AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
		verify.Ok().
			GasUsed(test.ParentAddress, testConfig.GasUsedByParent).
			GasRemaining(testConfig.GasProvided - testConfig.GasUsedByParent)
	})
}

func TestExecution_CallGetUserAccountErr(t *testing.T) {
	errGetAccount := errors.New("get code error")
	test.BuildInstanceCallTest(t).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(address []byte) (vmcommon.UserAccountHandler, error) {
				return nil, errGetAccount
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ContractNotFound().
				ReturnMessage(vmhost.ErrContractNotFound.Error())
		})
}

func TestExecution_NotEnoughGasForGetCode(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(0).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error())
		})
}

func TestExecution_CallOutOfGas(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("counter", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(0).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error())
		})
}

func TestExecution_CallWasmerError(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode([]byte("not WASM"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(increment).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_ChangeWasmerOpcodeCosts(t *testing.T) {
	contractCode := test.GetTestSCCode("misc", "../../")

	log := logger.GetOrCreate("vm/test")

	host := test.NewTestHostBuilder(t).
		WithBlockchainHook(test.BlockchainHookStubForCall(contractCode, big.NewInt(0))).
		Build()
	defer func() {
		host.Reset()
	}()
	gasSchedule := host.GetGasScheduleMap()

	input := test.CreateTestContractCallInputBuilder().
		WithGasProvided(10000).
		WithFunction("iterate_over_byte_array").
		Build()

	vmOutput, err := host.RunSmartContractCall(input)
	verify := test.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	gasRemainingBeforeChange := vmOutput.GasRemaining
	log.Trace("gas remaining before change", "gas", gasRemainingBeforeChange)

	gasSchedule["WASMOpcodeCost"]["BrIf"] += 20
	host.GasScheduleChange(gasSchedule)

	vmOutput, err = host.RunSmartContractCall(input)
	verify = test.NewVMOutputVerifier(t, vmOutput, err)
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
	host := test.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	scAddress := test.MakeTestSCAddress("misc")
	world.AcctMap.CreateSmartContractAccount(
		test.ParentAddress,
		scAddress,
		test.GetTestSCCode("misc", "../../"),
		world)

	input := test.CreateTestContractCallInputBuilder().
		WithRecipientAddr(scAddress).
		WithGasProvided(10000).
		WithFunction("iterate_over_byte_array").
		Build()

	vmOutput, err := host.RunSmartContractCall(input)
	test.NewVMOutputVerifier(t, vmOutput, err).Ok()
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
	test.NewVMOutputVerifier(t, vmOutput, err).Ok()
	require.NotEqual(t, gasRemainingBeforeChange, vmOutput.GasRemaining)
}

func TestExecution_ChangeWasmerAPICosts(t *testing.T) {
	contractCode := test.GetTestSCCode("misc", "../../")

	log := logger.GetOrCreate("vm/test")

	host := test.NewTestHostBuilder(t).
		WithBlockchainHook(test.BlockchainHookStubForCall(contractCode, big.NewInt(0))).
		Build()
	defer func() {
		host.Reset()
	}()
	gasSchedule := host.GetGasScheduleMap()

	input := test.CreateTestContractCallInputBuilder().
		WithGasProvided(10000).
		WithFunction("iterate_over_byte_array").
		Build()

	vmOutput, err := host.RunSmartContractCall(input)
	verify := test.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	gasRemainingBeforeChange := vmOutput.GasRemaining
	log.Trace("gas remaining before change", "gas", gasRemainingBeforeChange)

	gasSchedule["BaseOpsAPICost"]["Finish"]++
	host.GasScheduleChange(gasSchedule)

	vmOutput, err = host.RunSmartContractCall(input)
	verify = test.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	gasRemainingAfterChange := vmOutput.GasRemaining
	log.Trace("gas remaining after change", "gas", gasRemainingAfterChange)
	log.Trace("gas difference after change", "gas diff", gasRemainingBeforeChange-gasRemainingAfterChange)

	require.NotEqual(t, gasRemainingBeforeChange, gasRemainingAfterChange)
}

func TestExecution_CallSCMethod_Init(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("counter", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("init").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.UserError().
				ReturnMessage(vmhost.ErrInitFuncCalledInRun.Error())
		})
}

func TestExecution_CallSCMethod_Callback(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("counter", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("callBack").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.UserError().
				ReturnMessage(vmhost.ErrCallBackFuncCalledInRun.Error())
		})
}

func TestExecution_CallSCMethod_MissingFunction(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("counter", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("wrong").
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.FunctionNotFound()
		})
}

func TestExecution_Call_Successful(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("counter", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(increment).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetStorageDataCalled = func(scAddress []byte, key []byte) ([]byte, uint32, error) {
				return big.NewInt(1001).Bytes(), 0, nil
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(counterKey).WithValue(big.NewInt(1002).Bytes()),
				)
		})
}

func TestExecution_CachingCompiledCode(t *testing.T) {
	world := worldmock.NewMockWorld()
	host := test.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	scAddress := test.MakeTestSCAddress("counter")
	code := test.GetTestSCCode("counter", "../../")
	world.AcctMap.CreateSmartContractAccount(test.ParentAddress, scAddress, code, world)

	input := test.CreateTestContractCallInputBuilder().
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferMethod
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					managedBuffer,
					[]byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(mBufferKey).WithValue(managedBuffer),
				)
		})
	functionNumber++

	numberOfReps := 100
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferNewTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					[]byte{byte(numberOfReps - 1)})
		})
	functionNumber++

	lengthOfBuffer := 64
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferNewFromBytesTest
			WithArguments([]byte{byte(numberOfReps)}, []byte{byte(lengthOfBuffer)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					managedBuffer)
		})
	functionNumber++

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferSetRandomTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer)
		})

	functionNumber++
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferGetLengthTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					[]byte{byte(numberOfReps)})
		})

	functionNumber++
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferGetBytesTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, randomBuffer[:numberOfReps])
		})

	functionNumber++
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferAppendTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferToBigIntUnsignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, randomBuffer)
		})

	functionNumber++
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferToBigIntSignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, twoscomplement.ToBytes(big.NewInt(0).SetBytes(randomBuffer))[1:])
		})

	functionNumber++
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(1000000).
			WithFunction(mBuffer[functionNumber]). // mBufferFromBigIntUnsignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, randomBuffer)
		})

	functionNumber++
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferFromBigIntSignedTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			randomBuffer := make([]byte, numberOfReps)
			for i := 0; i < numberOfReps; i++ {
				_, _ = randReader.Read(randomBuffer)
			}
			verify.Ok().
				ReturnData(randomBuffer, twoscomplement.ToBytes(big.NewInt(0).SetBytes(randomBuffer))[1:])
		})

	functionNumber++
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferStorageStoreTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			lastRandomBuffer := make([]byte, numberOfReps)
			lastRandomKey := make([]byte, 5)
			storage := make([]test.StoreEntry, 0)
			for i := 0; i < numberOfReps; i++ {
				keyBuffer := make([]byte, 5)
				randomBuffer := make([]byte, numberOfReps)
				_, _ = randReader.Read(keyBuffer)
				_, _ = randReader.Read(randomBuffer)
				entry := test.CreateStoreEntry(test.ParentAddress).WithKey(keyBuffer).WithValue(randomBuffer)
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
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction(mBuffer[functionNumber]). // mBufferStorageLoadTest
			WithArguments([]byte{byte(numberOfReps)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			randReader := buildRandomizer(host)

			lastRandomBuffer := make([]byte, numberOfReps)
			lastRandomKey := make([]byte, 5)
			storage := make([]test.StoreEntry, 0)
			for i := 0; i < numberOfReps; i++ {
				keyBuffer := make([]byte, 5)
				randomBuffer := make([]byte, numberOfReps)
				_, _ = randReader.Read(keyBuffer)
				_, _ = randReader.Read(randomBuffer)
				entry := test.CreateStoreEntry(test.ParentAddress).WithKey(keyBuffer).WithValue(randomBuffer)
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
	input := test.CreateTestContractCreateInputBuilder().
		WithCallValue(1000).
		WithGasProvided(100_000).
		WithContractCode(test.GetTestSCCode("managed-buffers", "../../")).
		Build()

	test.BuildInstanceCreatorTest(t).
		WithInput(input).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			if !enabled {
				enableEpochsHandler, _ := host.EnableEpochsHandler().(*worldmock.EnableEpochsHandlerStub)
				enableEpochsHandler.IsFlagEnabledCalled = func(flag core.EnableEpochFlag) bool {
					return false
				}
			}
		}).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
	test.BuildInstanceCallTest(tb).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("managed-buffers", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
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
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(code)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(gasLimit).
			WithFunction("answer").
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			gasSchedule = host.Metering().GasSchedule()
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-simple-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-simple-child", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentFunctionChildCall).
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedCost := executionCost
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedCost += 938
			}
			verify.Ok().
				// test.ParentAddress
				BalanceDelta(test.ParentAddress, 0).
				GasUsed(test.ParentAddress, expectedCost).
				// test.ChildAddress
				BalanceDelta(test.ChildAddress, 0).
				GasUsed(test.ChildAddress, 0).
				// other
				GasRemaining(test.GasProvided - expectedCost).
				ReturnData(returnData...)
		})
}

func TestExecution_Call_Breakpoints(t *testing.T) {
	t.Parallel()

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("breakpoint", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("testFunc").
			WithArguments([]byte{15}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte{100})
		})
}

func TestExecution_Call_Breakpoints_UserError(t *testing.T) {
	t.Parallel()

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("breakpoint", "../../"))).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("testFunc").
			WithArguments([]byte{1}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.UserError().
				ReturnData().
				ReturnMessage("exit here")
		})
}

func TestExecution_ExecuteOnSameContext_Prepare(t *testing.T) {
	expectedExecutionCost := uint64(138)
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionPrepare").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				GasUsed(test.ParentAddress, 3404).
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, -test.ParentTransferValue).
				BalanceDelta(test.ParentTransferReceiver, test.ParentTransferValue).
				GasRemaining(test.GasProvided-
					test.ParentCompilationCostSameCtx-
					expectedExecutionCost).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
				).
				Transfers(
					test.CreateTransferEntry(test.ParentAddress, test.ParentTransferReceiver, 1).
						WithData(test.ParentTransferData).
						WithValue(big.NewInt(test.ParentTransferValue)),
				)
		})
}

func TestExecution_ExecuteOnSameContext_Wrong(t *testing.T) {
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionWrongCall").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-child", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionChildCall_OutOfGas").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	returnData := [][]byte{test.ParentFinishA, test.ParentFinishB, []byte("succ")}
	returnData = append(returnData, test.ChildFinish, test.ParentDataA)
	for _, c := range test.ParentDataA {
		returnData = append(returnData, []byte{c})
	}
	returnData = append(returnData, test.ParentDataB)
	for _, c := range test.ParentDataB {
		returnData = append(returnData, []byte{c})
	}
	returnData = append(returnData, []byte("child ok"), []byte("succ"), []byte("succ"))

	// Call parentFunctionChildCall() of the parent SC, which will call the child
	// SC and pass some arguments using executeOnSameContext().

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(parentAccountBalance),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-child", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentFunctionChildCall).
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGasUsed := uint64(7497)
			extraCopyGas := uint64(0)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				extraCopyGas = 82
				expectedParentGasUsed += extraCopyGas
			}
			verify.Ok().
				// test.ParentAddress
				Balance(test.ParentAddress, parentAccountBalance).
				BalanceDelta(test.ParentAddress, -138).
				GasUsed(test.ParentAddress, expectedParentGasUsed).
				// test.ChildAddress
				BalanceDelta(test.ChildAddress, 0).
				GasUsed(test.ChildAddress, 0).
				// others
				BalanceDelta(test.ChildTransferReceiver, 96).
				BalanceDelta(test.ParentTransferReceiver, 42).
				GasRemaining(test.GasProvided-
					test.ParentCompilationCostSameCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					test.ChildCompilationCostSameCtx-
					childExecutionCost-
					finalCost-
					extraCopyGas).
				ReturnData(returnData...).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ChildKey).WithValue(test.ChildData),
				).
				Transfers(
					test.CreateTransferEntry(test.ParentAddress, test.ParentTransferReceiver, 1).
						WithData(test.ParentTransferData).
						WithValue(big.NewInt(test.ParentTransferValue)),
					test.CreateTransferEntry(test.ParentAddress, test.ChildTransferReceiver, 2).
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-child", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionChildCall_BigInts").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			extraCopyGas := uint64(0)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				extraCopyGas = 33
			}
			verify.Ok().
				// test.ParentAddress
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, 0).
				GasUsed(test.ParentAddress, 3460+test.ChildCompilationCostSameCtx+childExecutionCost+extraCopyGas).
				// test.ChildAddress
				BalanceDelta(test.ChildAddress, 0).
				GasUsed(test.ChildAddress, 0).
				// others
				GasRemaining(test.GasProvided-
					test.ParentCompilationCostSameCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					test.ChildCompilationCostSameCtx-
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

	var storeEntries []test.StoreEntry

	for i := 0; i <= recursiveCalls; i++ {
		key := fmt.Sprintf("Rkey%03d.........................", i)
		value := fmt.Sprintf("Rvalue%03d", i)
		storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
	}

	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-recursive", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(callRecursive).
			WithGasProvided(test.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedGasUsed := uint64(41149)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 41225
			}
			verify.Ok().
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, 0).
				GasUsed(test.ParentAddress, expectedGasUsed).
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(1), host.ManagedTypes().GetBigIntOrCreate(16).Int64())
		})
}

func TestExecution_ExecuteOnSameContext_Recursive_Direct_ErrMaxInstances(t *testing.T) {
	recursiveCalls := byte(11)
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-recursive", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(callRecursive).
			WithGasProvided(test.GasProvided).
			WithArguments([]byte{recursiveCalls}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
	var storeEntries []test.StoreEntry

	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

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
		storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	returnData = append(returnData, []byte("end recursive mutual calls"))

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-recursive", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("callRecursiveMutualMethods").
			WithGasProvided(test.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedGasUsed := uint64(45387)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 45495
			}
			verify.Ok().
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, (big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1))).Int64()).
				GasUsed(test.ParentAddress, expectedGasUsed).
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
	var storeEntries []test.StoreEntry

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
		storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls - 1; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-recursive-child", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(test.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedGasUsed := uint64(24570)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 24643
			}
			verify.Ok().
				// test.ParentAddress
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, 0).
				GasUsed(test.ParentAddress, expectedGasUsed).
				// test.ChildAddress
				BalanceDelta(test.ChildAddress, 0).
				GasUsed(test.ChildAddress, 0).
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-same-ctx-recursive-child", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(10000).
			WithArguments([]byte{recursiveCalls}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionPrepare").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, -test.ParentTransferValue).
				GasUsed(test.ParentAddress, 4309).
				BalanceDelta(test.ParentTransferReceiver, test.ParentTransferValue).
				GasRemaining(test.GasProvided-
					test.ParentCompilationCostDestCtx-
					expectedExecutionCost).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
				).
				Transfers(
					test.CreateTransferEntry(test.ParentAddress, test.ParentTransferReceiver, 1).
						WithData(test.ParentTransferData).
						WithValue(big.NewInt(test.ParentTransferValue)),
				)
		})
}

func TestExecution_ExecuteOnDestContext_Wrong(t *testing.T) {
	// Call parentFunctionWrongCall() of the parent SC, which will try to call a
	// non-existing SC.

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionWrongCall").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionChildCall_OutOfGas").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error()).
				HasRuntimeErrors(vmhost.ErrNotEnoughGas.Error()).
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnDestContext_NoFailExecution_WithReturnData(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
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
							[]byte(test.ChildAddress),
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
			test.CreateMockContract(test.ChildAddress).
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_ExecuteOnDestContext_NoFailExecution_WithError(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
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
							[]byte(test.ChildAddress),
							[][]byte{},
							0,
						)

						require.Equal(t, int32(1), returnVal)

						return parentInstance
					})
				}),
			test.CreateMockContract(test.ChildAddress).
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_TransferESTDNFTExecute_NoFailExecution_WithReturnData(t *testing.T) {
	testConfig := makeTestConfig()
	testConfig.ESDTTokensToTransfer = 100

	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						returnVal := vmhooks.TransferESDTNFTExecuteWithTypedArgsWithFailure(
							host,
							[]byte(test.ChildAddress),
							[]*vmcommon.ESDTTransfer{
								{
									ESDTValue:      big.NewInt(int64(testConfig.ESDTTokensToTransfer)),
									ESDTTokenName:  test.ESDTTestTokenName,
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
			test.CreateMockContract(test.ChildAddress).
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
			childAccount := world.AcctMap.GetAccount(test.ParentAddress)
			_ = childAccount.SetTokenBalanceUint64(test.ESDTTestTokenName, 0, testConfig.ESDTTokensToTransfer)
			createMockBuiltinFunctions(t, host, world)
			setZeroCodeCosts(host)
		}).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_TransferESTDNFTExecute_NoFailExecution_WithError(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						returnVal := vmhooks.TransferESDTNFTExecuteWithTypedArgsWithFailure(
							host,
							[]byte(test.ChildAddress),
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
			test.CreateMockContract(test.ChildAddress).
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.
				Ok()
		})
	assert.Nil(t, err)
}

func TestExecution_TransferESDTNFTExecute_RollbackOnFailure(t *testing.T) {
	testConfig := makeTestConfig()

	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(testConfig.ParentBalance).
				WithConfig(testConfig).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host

						returnVal := vmhooks.TransferESDTNFTExecuteWithTypedArgsWithFailure(
							host,
							[]byte(test.ChildAddress),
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
			test.CreateMockContract(test.ChildAddress).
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(testConfig.GasProvided).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentFunctionChildCall).
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGasUsed := uint64(19730)
			expectedChildExecCost := childExecutionCost
			extraParentCopyGas := uint64(0)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				extraParentCopyGas = 13
				expectedParentGasUsed += extraParentCopyGas
				expectedChildExecCost += 16
			}
			verify.Ok().
				// test.ParentAddress
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, -141).
				GasUsed(test.ParentAddress, expectedParentGasUsed).
				Balance(test.ChildAddress, 1000).
				BalanceDelta(test.ChildAddress, 99-childTransferValue).
				GasUsed(test.ChildAddress, test.ChildCompilationCostDestCtx+expectedChildExecCost).
				BalanceDelta(test.ChildTransferReceiver, childTransferValue).
				GasRemaining(test.GasProvided-
					test.ParentCompilationCostDestCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					extraParentCopyGas-
					test.ChildCompilationCostDestCtx-
					expectedChildExecCost-
					finalCost).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte("succ"), test.ChildFinish, []byte("succ"), []byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
					test.CreateStoreEntry(test.ChildAddress).WithKey(test.ChildKey).WithValue(test.ChildData),
				).
				Transfers(
					test.CreateTransferEntry(test.ChildAddress, test.ChildTransferReceiver, 2).
						WithData([]byte("Second sentence.")).
						WithValue(big.NewInt(childTransferValue)),
					test.CreateTransferEntry(test.ParentAddress, test.ParentTransferReceiver, 1).
						WithData(test.ParentTransferData).
						WithValue(big.NewInt(test.ParentTransferValue)),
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionChildCall_ReturnedData").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGasUsed := uint64(4652)
			expectedChildExecCost := childExecutionCost
			expectedParentAfterCost := parentGasAfterExecuteAPI
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGasUsed += 24
				expectedParentAfterCost += 24
				expectedChildExecCost += 16
			}
			verify.Ok().
				// test.ParentAddress
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, -141).
				GasUsed(test.ParentAddress, expectedParentGasUsed).
				Balance(test.ChildAddress, 1000).
				BalanceDelta(test.ChildAddress, 99-childTransferValue).
				GasUsed(test.ChildAddress, test.ChildCompilationCostDestCtx+expectedChildExecCost).
				BalanceDelta(test.ChildTransferReceiver, childTransferValue).
				GasRemaining(test.GasProvided-
					test.ParentCompilationCostDestCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					test.ChildCompilationCostDestCtx-
					expectedChildExecCost-
					expectedParentAfterCost).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte("succ"), test.ChildFinish, []byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
					test.CreateStoreEntry(test.ChildAddress).WithKey(test.ChildKey).WithValue(test.ChildData),
				).
				Transfers(
					test.CreateTransferEntry(test.ChildAddress, test.ChildTransferReceiver, 2).
						WithData([]byte("Second sentence.")).
						WithValue(big.NewInt(childTransferValue)),
					test.CreateTransferEntry(test.ParentAddress, test.ParentTransferReceiver, 1).
						WithData(test.ParentTransferData).
						WithValue(big.NewInt(test.ParentTransferValue)),
				)
		})
}

func TestExecution_ExecuteOnDestContext_GasRemaining(t *testing.T) {
	// This test ensures that host.ExecuteOnDestContext() calls
	// metering.GasLeft() on the Wasmer instance of the child, and not of the
	// parent.

	parentCode := test.GetTestSCCode("exec-dest-ctx-parent", "../../")
	childCode := test.GetTestSCCode("exec-dest-ctx-child", "../../")

	// Pretend that the execution of the parent SC was requested, with the
	// following ContractCallInput:
	input := test.DefaultTestContractCallInput()
	input.RecipientAddr = test.ParentAddress
	input.Function = "parentFunctionChildCall"
	input.GasProvided = test.GasProvided

	// Initialize the VM with the parent SC and child SC, but without really
	// executing the parent. The initialization emulates the behavior of
	// host.doRunSmartContractCall(). Gas cost for compilation is skipped.
	host := test.NewTestHostBuilder(t).
		WithBlockchainHook(test.BlockchainHookStubForTwoSCs(parentCode, childCode, nil, nil)).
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
	childInput := test.DefaultTestContractCallInput()
	childInput.CallerAddr = test.ParentAddress
	childInput.CallValue = big.NewInt(99)
	childInput.Function = "childFunction"
	childInput.RecipientAddr = test.ChildAddress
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
	verify := test.NewVMOutputVerifier(t, childOutput, err)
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("parentFunctionChildCall_BigInts").
			WithGasProvided(test.GasProvided).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, -99).
				GasUsed(test.ParentAddress, expectedParentGasUsed).
				BalanceDelta(test.ChildAddress, 99).
				GasUsed(test.ChildAddress, expectedChildGasUsed).
				GasRemaining(test.GasProvided-
					test.ParentCompilationCostDestCtx-
					parentGasBeforeExecuteAPI-
					executeAPICost-
					extraParentCopyGas-
					test.ChildCompilationCostDestCtx-
					expectedChildExecCost-
					finalCost).
				ReturnData([]byte("child ok"), []byte("succ"), []byte("succ"))
		})
}

func TestExecution_ExecuteOnDestContext_Recursive_Direct(t *testing.T) {
	recursiveCalls := 6

	var returnData [][]byte
	var storeEntries []test.StoreEntry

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
		storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
	}

	storeEntries = append(storeEntries,
		test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}),
		test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-recursive", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(callRecursive).
			WithGasProvided(test.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedGasUsed := uint64(45468)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 45559
			}
			verify.Ok().
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				GasUsed(test.ParentAddress, expectedGasUsed).
				ReturnData(returnData...).
				Storage(storeEntries...)

			require.Equal(t, int64(1), host.ManagedTypes().GetBigIntOrCreate(16).Int64())
		})
}

func TestExecution_ExecuteOnDestContext_Recursive_Mutual_Methods(t *testing.T) {
	recursiveCalls := 7

	var returnData [][]byte
	var storeEntries []test.StoreEntry

	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationCounterKey).WithValue([]byte{byte(recursiveCalls + 1)}))
	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))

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
		storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	returnData = append(returnData, []byte("end recursive mutual calls"))

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-recursive", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("callRecursiveMutualMethods").
			WithGasProvided(test.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedGasUsed := uint64(54023)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedGasUsed = 54167
			}
			verify.Ok().
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				GasUsed(test.ParentAddress, expectedGasUsed).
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
	var storeEntries []test.StoreEntry

	for i := 0; i <= recursiveCalls; i++ {
		var finishData string
		var key string
		var value string
		iteration := recursiveCalls - i
		if i%2 == 0 {
			finishData = fmt.Sprintf("Pfinish%03d", iteration)
			key = fmt.Sprintf("Pkey%03d.........................", iteration)
			value = fmt.Sprintf("Pvalue%03d", iteration)
			storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		} else {
			finishData = fmt.Sprintf("Cfinish%03d", iteration)
			key = fmt.Sprintf("Ckey%03d.........................", iteration)
			value = fmt.Sprintf("Cvalue%03d", iteration)
			storeEntries = append(storeEntries, test.CreateStoreEntry(test.ChildAddress).WithKey([]byte(key)).WithValue([]byte(value)))
		}
		returnData = append(returnData, []byte(finishData))
	}

	for i := recursiveCalls - 1; i >= 0; i-- {
		returnData = append(returnData, []byte("succ"))
	}

	counterValue := (recursiveCalls + recursiveCalls%2) / 2

	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationCounterKey).WithValue([]byte{byte(counterValue + 1)}))
	storeEntries = append(storeEntries, test.CreateStoreEntry(test.ChildAddress).WithKey(test.RecursiveIterationCounterKey).WithValue(big.NewInt(int64(counterValue)).Bytes()))

	if recursiveCalls%2 == 0 {
		storeEntries = append(storeEntries, test.CreateStoreEntry(test.ParentAddress).WithKey(test.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))
	} else {
		storeEntries = append(storeEntries, test.CreateStoreEntry(test.ChildAddress).WithKey(test.RecursiveIterationBigCounterKey).WithValue(big.NewInt(int64(1)).Bytes()))
	}

	testCase := test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-recursive-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(test.GasProvided).
			WithArguments([]byte{byte(recursiveCalls)}).
			Build())

	for i := 0; i < 1; i++ {
		testCase.AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGas := uint64(22703)
			expectedChildGas := uint64(20874)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 22758
				expectedChildGas = 20927
			}
			verify.Ok().
				// test.ParentAddress
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, -balanceDelta).
				GasUsed(test.ParentAddress, expectedParentGas).
				// test.ChildAddress
				Balance(test.ChildAddress, 1000).
				BalanceDelta(test.ChildAddress, balanceDelta).
				GasUsed(test.ChildAddress, expectedChildGas).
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-recursive-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("exec-dest-ctx-recursive-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentCallsChild).
			WithGasProvided(10000).
			WithArguments([]byte{recursiveCalls}).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.OutOfGas().
				ReturnMessage(vmhost.ErrNotEnoughGas.Error()).
				HasRuntimeErrors(vmhost.ErrNotEnoughGas.Error()).
				GasRemaining(0)
		})
}

func TestExecution_ExecuteOnSameContext_MultipleChildren(t *testing.T) {
	world := worldmock.NewMockWorld()
	host := test.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	alphaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/alpha", "alpha", "../../")
	alpha := test.AddTestSmartContractToWorld(world, "alphaSC", alphaCode)
	alpha.Balance = big.NewInt(100)

	betaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/beta", "beta", "../../")
	gammaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/gamma", "gamma", "../../")
	deltaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/delta", "delta", "../../")

	_ = test.AddTestSmartContractToWorld(world, "betaSC", betaCode)
	_ = test.AddTestSmartContractToWorld(world, "gammaSC", gammaCode)
	_ = test.AddTestSmartContractToWorld(world, "deltaSC", deltaCode)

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
	input := test.DefaultTestContractCallInput()
	input.Function = "callChildrenDirectly_SameCtx"
	input.GasProvided = 1000000
	input.RecipientAddr = alpha.Address

	vmOutput, err := host.RunSmartContractCall(input)

	verify := test.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok().
		ReturnData(expectedReturnData...)
}

func TestExecution_ExecuteOnDestContext_MultipleChildren(t *testing.T) {
	world := worldmock.NewMockWorld()
	host := test.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	defer func() {
		host.Reset()
	}()

	alphaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/alpha", "alpha", "../../")
	alpha := test.AddTestSmartContractToWorld(world, "alphaSC", alphaCode)
	alpha.Balance = big.NewInt(100)

	betaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/beta", "beta", "../../")
	gammaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/gamma", "gamma", "../../")
	deltaCode := test.GetTestSCCodeModule("exec-sync-ctx-multiple/delta", "delta", "../../")

	_ = test.AddTestSmartContractToWorld(world, "betaSC", betaCode)
	_ = test.AddTestSmartContractToWorld(world, "gammaSC", gammaCode)
	_ = test.AddTestSmartContractToWorld(world, "deltaSC", deltaCode)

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
	input := test.DefaultTestContractCallInput()
	input.Function = "callChildrenDirectly_DestCtx"
	input.GasProvided = 1000000
	input.RecipientAddr = alpha.Address

	vmOutput, err := host.RunSmartContractCall(input)

	verify := test.NewVMOutputVerifier(t, vmOutput, err)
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCodeModule("exec-dest-ctx-by-caller/parent", "parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCodeModule("exec-dest-ctx-by-caller/child", "child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("call_child").
			WithGasProvided(2000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ReturnCode(vmcommon.ContractInvalid)
		})
}

func TestExecution_AsyncCall_GasLimitConsumed_NoGasLeftForAsyncSave(t *testing.T) {
	parentCode := test.GetTestSCCode("async-call-parent", "../../")
	childCode := test.GetTestSCCode("async-call-child", "../../")

	for _, fixEnabled := range []bool{false, true} {
		gasProvided := uint64(103945)
		if fixEnabled {
			gasProvided = 103963
		}

		test.BuildInstanceCallTest(t).
			WithEnableEpochsHandler(enableEpochsForRawHooksToggle(fixEnabled)).
			WithContracts(
				test.CreateInstanceContract(test.ParentAddress).
					WithCode(parentCode).
					WithBalance(1000),
				test.CreateInstanceContract(test.ChildAddress).
					WithCode(childCode).
					WithBalance(1000),
			).
			WithInput(test.CreateTestContractCallInputBuilder().
				WithRecipientAddr(test.ParentAddress).
				WithFunction(parentPerformAsyncCall).
				WithGasProvided(gasProvided).
				WithArguments([]byte{0}).
				Build()).
			WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
				stubBlockchainHook.GetUserAccountCalled = func(scAddress []byte) (vmcommon.UserAccountHandler, error) {
					if bytes.Equal(scAddress, test.ParentAddress) {
						return &contextmock.StubAccount{
							Address: test.ParentAddress,
							Balance: big.NewInt(1000),
						}, nil
					}
					return nil, test.ErrAccountNotFound
				}
				stubBlockchainHook.GetCodeCalled = func(account vmcommon.UserAccountHandler) []byte {
					if bytes.Equal(test.ParentAddress, account.AddressBytes()) {
						return parentCode
					}
					return nil
				}
				stubBlockchainHook.GetShardOfAddressCalled = func(address []byte) uint32 {
					if bytes.Equal(address, test.ParentAddress) {
						return 0
					}
					return 1
				}
			}).
			AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
				verify.Ok() // no async save is done for legacy
			})
	}
}

func TestExecution_AsyncCall_GasLimitConsumed_Ok(t *testing.T) {
	parentCode := test.GetTestSCCode("async-call-parent", "../../")
	childCode := test.GetTestSCCode("async-call-child", "../../")

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(parentCode).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(childCode).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(1000000).
			WithArguments([]byte{0}).
			WithCurrentTxHash(make([]byte, vmhost.AddressSize)).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetUserAccountCalled = func(scAddress []byte) (vmcommon.UserAccountHandler, error) {
				if bytes.Equal(scAddress, test.ParentAddress) {
					return &contextmock.StubAccount{
						Address: test.ParentAddress,
						Balance: big.NewInt(1000),
					}, nil
				}
				return nil, test.ErrAccountNotFound
			}
			stubBlockchainHook.GetCodeCalled = func(account vmcommon.UserAccountHandler) []byte {
				if bytes.Equal(test.ParentAddress, account.AddressBytes()) {
					return parentCode
				}
				return nil
			}
			stubBlockchainHook.GetShardOfAddressCalled = func(address []byte) uint32 {
				if bytes.Equal(address, test.ParentAddress) {
					return 0
				}
				return 1
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				GasRemaining(0)
		})
}

func TestExecution_ManagedTransferAndExecuteWithReturnError(t *testing.T) {
	parentCode := test.GetTestSCCode("transfer-with-return-error", "../../")
	childCode := test.GetTestSCCode("transfer-with-return-error", "../../")

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(parentCode).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(childCode).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("test_execute_on_dest_context_with_error_return").
			WithArguments(test.ChildAddress).
			WithGasProvided(10000000000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("async-call-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(116000).
			WithArguments([]byte{0}).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {

		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGas := uint64(4159)
			expectedChildGas := uint64(1297)
			expectedRemaining := uint64(110544)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 4177
				expectedChildGas = 1305
				expectedRemaining = 116000 - expectedParentGas - expectedChildGas
			}
			verify.Ok().
				GasUsed(test.ParentAddress, expectedParentGas).
				GasUsed(test.ChildAddress, expectedChildGas).
				GasRemaining(expectedRemaining).
				Balance(test.ParentAddress, 1000).
				Balance(test.ChildAddress, 1000).
				BalanceDelta(test.ThirdPartyAddress, 6).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte{0}, []byte("thirdparty"), []byte("vault"), []byte{0}, []byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
					test.CreateStoreEntry(test.ChildAddress).WithKey(test.ChildKey).WithValue(test.ChildData),
				).
				Transfers(
					test.CreateTransferEntry(test.ParentAddress, test.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.VaultAddress, 3).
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
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("async-call-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(1000000).
			WithArguments([]byte{1}).
			WithCurrentTxHash(txHash).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 3000
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGas := uint64(997159)
			expectedRemaining := uint64(2841)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 997170
				expectedRemaining = 1000000 - expectedParentGas
			}
			verify.Ok().
				GasUsed(test.ParentAddress, expectedParentGas).
				GasUsed(test.ChildAddress, 0).
				GasRemaining(expectedRemaining).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
				)
		})
}

func TestExecution_AsyncCall_Promises(t *testing.T) {
	// same scenario as in TestExecution_AsyncCall
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("async-promises-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(116000).
			WithArguments([]byte{0}, big.NewInt(2000).Bytes(), big.NewInt(1000).Bytes()).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGas := uint64(5375)
			expectedChildGas := uint64(1297)
			expectedRemaining := uint64(109328)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 5459
				expectedChildGas = 1305
				expectedRemaining = 116000 - expectedParentGas - expectedChildGas
			}
			verify.Ok().
				GasUsed(test.ParentAddress, expectedParentGas).
				GasUsed(test.ChildAddress, expectedChildGas).
				GasRemaining(expectedRemaining).
				Balance(test.ParentAddress, 1000).
				Balance(test.ChildAddress, 1000).
				BalanceDelta(test.ThirdPartyAddress, 6).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte{0}, []byte("thirdparty"), []byte("vault"), []byte{0}, []byte("succ")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
					test.CreateStoreEntry(test.ChildAddress).WithKey(test.ChildKey).WithValue(test.ChildData),
				).
				Transfers(
					test.CreateTransferEntry(test.ParentAddress, test.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(4)),
				)
		})
}

func TestExecution_AsyncCall_Promises_ChildFails(t *testing.T) {
	// same scenario as in TestExecution_AsyncCall_ChildFails
	txHash := []byte("txhash..........................")
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("async-promises-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(1000000).
			WithArguments([]byte{1}, big.NewInt(2000).Bytes(), big.NewInt(1000).Bytes()).
			WithCurrentTxHash(txHash).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			host.Metering().GasSchedule().BaseOpsAPICost.AsyncCallbackGasLock = 3000
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			expectedParentGas := uint64(7252)
			expectedRemaining := uint64(992748)
			if host.Runtime().FixRawHooksCopyGasLimits() {
				expectedParentGas = 7330
				expectedRemaining = 1000000 - expectedParentGas
			}
			verify.Ok().
				GasUsed(test.ParentAddress, expectedParentGas).
				GasUsed(test.ChildAddress, 0).
				GasRemaining(expectedRemaining).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte("succCallbackErr")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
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
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("async-call-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(200000).
			WithArguments([]byte{0, 3}).
			WithCurrentTxHash(txHash).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
				GasUsed(test.ParentAddress, expectedParentGas).
				GasUsed(test.ChildAddress, expectedChildGas).
				// TODO Why is there a minuscule amount of gas remaining after the callback
				// fails? This is supposed to be 0.
				GasRemaining(47).
				BalanceDelta(test.ThirdPartyAddress, 6).
				BalanceDelta(test.ChildAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				// 'user error' is no longer present because of the commented lines in finishAsyncLocalExecution() / ascynLocal.go
				// (return code and return message are no longet set from callbackVMOutput, in order to keep local/cross-shard responses consistent)
				// ReturnData(test.ParentFinishA, test.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault"), []byte("user error")).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
					test.CreateStoreEntry(test.ChildAddress).WithKey(test.ChildKey).WithValue(test.ChildData),
				).
				Transfers(
					test.CreateTransferEntry(test.ParentAddress, test.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(4)),
				)
		})
}

func TestExecution_AsyncCall_Promises_CallBackFails(t *testing.T) {
	// same scenario as in TestExecution_AsyncCall_CallBackFails
	txHash := []byte("txhash..........................")
	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("async-promises-parent", "../../")).
				WithBalance(1000),
			test.CreateInstanceContract(test.ChildAddress).
				WithCode(test.GetTestSCCode("async-call-child", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction(parentPerformAsyncCall).
			WithGasProvided(200000).
			WithArguments([]byte{0, 3}, big.NewInt(2000).Bytes(), big.NewInt(1000).Bytes()).
			WithCurrentTxHash(txHash).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
				GasUsed(test.ParentAddress, expectedParentGas).
				GasUsed(test.ChildAddress, expectedChildGas).
				GasRemaining(expectedRemaining).
				BalanceDelta(test.ThirdPartyAddress, 6).
				BalanceDelta(test.ChildAddress, big.NewInt(0).Sub(big.NewInt(1), big.NewInt(1)).Int64()).
				// 'user error' is no longer present because of the commented lines in finishAsyncLocalExecution() / ascynLocal.go
				// (return code and return message are no longet set from callbackVMOutput, in order to keep local/cross-shard responses consistent)
				// ReturnData(test.ParentFinishA, test.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault"), []byte("user error")).
				ReturnData(test.ParentFinishA, test.ParentFinishB, []byte{3}, []byte("thirdparty"), []byte("vault")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyA).WithValue(test.ParentDataA),
					test.CreateStoreEntry(test.ParentAddress).WithKey(test.ParentKeyB).WithValue(test.ParentDataB),
					test.CreateStoreEntry(test.ChildAddress).WithKey(test.ChildKey).WithValue(test.ChildData),
				).
				Transfers(
					test.CreateTransferEntry(test.ParentAddress, test.ThirdPartyAddress, 1).
						WithData([]byte("hello")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.ThirdPartyAddress, 2).
						WithData([]byte(" there")).
						WithValue(big.NewInt(3)),
					test.CreateTransferEntry(test.ChildAddress, test.VaultAddress, 3).
						WithData([]byte{}).
						WithValue(big.NewInt(4)),
				)
		})
}

func TestExecution_CreateNewContract_Success(t *testing.T) {
	childCode := test.GetTestSCCode("init-correct", "../../")
	childAddress := test.MakeTestSCAddressWithDefaultVM("newAddress")
	l := len(childCode)

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("deployer", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("deployChildContract").
			WithGasProvided(1_000_000).
			WithArguments([]byte{'A'}, []byte{0}).
			WithCurrentTxHash([]byte("txhash")).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetStorageDataCalled = func(address []byte, key []byte) ([]byte, uint32, error) {
				if bytes.Equal(address, test.ParentAddress) {
					if bytes.Equal(key, []byte{'A'}) {
						return childCode, 0, nil
					}
					return nil, 0, nil
				}
				return nil, 0, vmhost.ErrInvalidAccount
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
				Balance(test.ParentAddress, 1000).
				GasUsed(test.ParentAddress, expectedGasUsed).
				GasRemaining(expectedGasRemaining).
				BalanceDelta(childAddress, 42).
				Code(childAddress, childCode).
				CodeMetadata(childAddress, []byte{1, 0}).
				CodeDeployerAddress(childAddress, test.ParentAddress).
				GasUsed(childAddress, expectedChildGas).
				ReturnData([]byte{byte(l / 256), byte(l % 256)}, []byte("init successful"), []byte("succ")).
				Storage().
				Logs(vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    test.ParentAddress,
					Topics:     [][]byte{{42}, childAddress},
					Data:       vmcommon.FormatLogDataForCall("DeploySmartContract", "init", [][]byte{{0}}),
				})
		})
}

func TestExecution_DeployNewContractFromExistingCode_Success(t *testing.T) {
	sourceAddress := test.MakeTestSCAddress("sourceAddress")
	sourceCode := test.GetTestSCCode("init-correct", "../../")
	generatedNewAddress := test.MakeTestSCAddressWithDefaultVM("newAddress")

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(sourceAddress).
				WithCode(sourceCode).
				WithBalance(1000),
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("deployer-fromanother-contract", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("deployCodeFromAnotherContract").
			WithArguments(sourceAddress).
			WithGasProvided(1_000_000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				Code(generatedNewAddress, sourceCode).
				CodeMetadata(generatedNewAddress, test.DefaultCodeMetadata).
				ReturnData(
					// returned by the new deployed contract from the existing source code
					[]byte("init successful"),
					// returned by the deployer contract
					[]byte("succ"),
				).
				Logs(vmcommon.LogEntry{
					Identifier: []byte("transferValueOnly"),
					Address:    test.ParentAddress,
					Topics:     [][]byte{{42}, generatedNewAddress},
					Data:       vmcommon.FormatLogDataForCall("DeployFromSource", "init", [][]byte{}),
				})
		})
}

func TestExecution_UpgradeContractFromExistingCode_Success(t *testing.T) {
	initialAddress := test.MakeTestSCAddress("destAddress")
	initialCode := test.GetTestSCCode("init-simple", "../../")
	sourceAddress := test.MakeTestSCAddress("sourceAddress")
	sourceCode := test.GetTestSCCode("init-correct", "../../")

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(sourceAddress).
				WithOwner(test.UserAddress).
				WithCode(sourceCode).
				WithBalance(1000),
			test.CreateInstanceContract(initialAddress).
				WithOwner(test.ParentAddress).
				WithCode(initialCode).
				WithBalance(1000),
			test.CreateInstanceContract(test.ParentAddress).
				WithOwner(test.UserAddress).
				WithCode(test.GetTestSCCode("upgrader-fromanother-contract", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithCallerAddr(test.UserAddress).
			WithRecipientAddr(test.ParentAddress).
			WithFunction("upgradeCodeFromAnotherContract").
			WithArguments(initialAddress, sourceAddress).
			WithGasProvided(1_000_000).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData(
					// returned by the replaced contract code
					[]byte("init successful"),
				)
		})
}

func TestExecution_CreateNewContract_Fail(t *testing.T) {
	childCode := test.GetTestSCCode("init-correct", "../../")

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("deployer", "../../")).
				WithBalance(1000),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithFunction("deployChildContract").
			WithGasProvided(1_000_000).
			WithArguments([]byte{'A'}, []byte{1}).
			Build()).
		WithSetup(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub) {
			stubBlockchainHook.GetStorageDataCalled = func(address []byte, key []byte) ([]byte, uint32, error) {
				if bytes.Equal(address, test.ParentAddress) {
					if bytes.Equal(key, []byte{'A'}) {
						return childCode, 0, nil
					}
					return nil, 0, nil
				}
				return nil, 0, vmhost.ErrInvalidAccount
			}
		}).
		AndAssertResults(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ExecutionFailed().
				ReturnMessage("error signalled by smartcontract")
		})
}

func TestExecution_CreateNewContract_IsSmartContract(t *testing.T) {
	childCode := test.GetTestSCCode("deployer-child", "../../")

	newAddrPrefix := "newAddr_"
	ownerNonce := uint64(23)
	parentAddress := test.MakeTestSCAddress(fmt.Sprintf("%s_%d", newAddrPrefix, 24))
	childAddress := test.MakeTestSCAddress(fmt.Sprintf("%s_%d", newAddrPrefix, 25))

	var createdNewAddr [][]byte

	input := test.CreateTestContractCreateInputBuilder().
		WithCallValue(1000).
		WithGasProvided(100_000).
		WithContractCode(test.GetTestSCCode("deployer-parent", "../../")).
		WithArguments(parentAddress, childCode).
		Build()

	test.BuildInstanceCreatorTest(t).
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
				createdNewAddr = append(createdNewAddr, test.MakeTestSCAddress(fmt.Sprintf("%s_%d", newAddrPrefix, ownerNonce)))
				return createdNewAddr[len(createdNewAddr)-1], nil
			}
			stubBlockchainHook.IsSmartContractCalled = func(address []byte) bool {
				outputAccounts := host.Output().GetOutputAccounts()
				_, isSmartContract := outputAccounts[string(address)]
				return isSmartContract
			}
		}).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						host.Output().Finish([]byte("parent returns this"))
						_ = host.Metering().UseGasBounded(500)
						_, err := host.Storage().SetStorage([]byte("parent"), []byte("parent storage"))
						require.Nil(t, err)
						childInput := test.DefaultTestContractCallInput()
						childInput.AsyncArguments = &vmcommon.AsyncArguments{
							CallID:       []byte{},
							CallerCallID: []byte{},
						}
						childInput.CallerAddr = test.ParentAddress
						childInput.RecipientAddr = test.ChildAddress
						childInput.CallValue = big.NewInt(4)
						childInput.Function = "doSomething"
						childInput.GasProvided = 1000
						_, _, err = host.ExecuteOnDestContext(childInput)
						require.Nil(t, err)
						return parentInstance
					})
				}),
			test.CreateMockContract(test.ChildAddress).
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(1000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.Ok().
				// test.ParentAddress
				Balance(test.ParentAddress, 1000).
				BalanceDelta(test.ParentAddress, -4).
				GasUsed(test.ParentAddress, 547).
				BalanceDelta(test.ChildAddress, 4).
				GasUsed(test.ChildAddress, 146).
				GasRemaining(307).
				ReturnData([]byte("parent returns this"), []byte("child returns this")).
				Storage(
					test.CreateStoreEntry(test.ParentAddress).WithKey([]byte("parent")).WithValue([]byte("parent storage")),
					test.CreateStoreEntry(test.ChildAddress).WithKey([]byte("child")).WithValue([]byte("child storage")),
				)
		})
	assert.Nil(t, err)
}

func TestExecution_Mocked_Warm_Instances_Same_Contract_Same_Address(t *testing.T) {
	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						instance := contextmock.GetMockInstance(host)

						vmhooks.FailExecution(host, vmhost.ErrNotEnoughGas)

						childInput := test.DefaultTestContractCallInput()
						childInput.CallerAddr = test.ParentAddress
						childInput.RecipientAddr = test.ParentAddress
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(2000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.OutOfGas()
		})
	assert.Nil(t, err)
}

func TestExecution_Mocked_Warm_Instances_Same_Contract_Different_Address(t *testing.T) {
	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(1000).
				WithCodeHash(UniqueCodeHash).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						instance := contextmock.GetMockInstance(host)

						vmhooks.FailExecution(host, vmhost.ErrNotEnoughGas)

						childInput := test.DefaultTestContractCallInput()
						childInput.CallerAddr = test.ParentAddress
						childInput.RecipientAddr = test.ChildAddress
						childInput.CallValue = big.NewInt(4)
						childInput.Function = "doSomething"
						childInput.GasProvided = 1000
						_, _, err := host.ExecuteOnDestContext(childInput)
						require.NotNil(t, err)

						return instance
					})
				}),
			test.CreateMockContract(test.ChildAddress).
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(2000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.OutOfGas()
		})
	require.Nil(t, err)
}

func TestExecution_Mocked_ClearReturnData(t *testing.T) {
	zero := "zero"
	one := "one"
	two := "two"
	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						instance := contextmock.GetMockInstance(host)
						childInput := test.DefaultTestContractCallInput()
						childInput.CallerAddr = test.ParentAddress
						childInput.RecipientAddr = test.ChildAddress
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
			test.CreateMockContract(test.ChildAddress).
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
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(1000).
			WithFunction("callChild").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			// No assertions here, because they were performed during the instance call
		})
	require.Nil(t, err)
}

var codeOpcodes = test.GetTestSCCode("opcodes", "../../")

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

	test.BuildInstanceCallTest(tb).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(codeOpcodes)).
		WithInput(test.CreateTestContractCallInputBuilder().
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
		AndAssertResults(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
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
	code := test.GetTestSCCode("memgrow-wrong", "../../")
	reps := int64(1)
	repsBigInt := big.NewInt(reps)
	repsBytes := vmhost.PadBytesLeft(repsBigInt.Bytes(), 8)

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(code)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(80000).
			WithFunction("memGrowWrongIndex").
			WithArguments(repsBytes).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestExecution_Opcodes_MemorySize(t *testing.T) {
	reps := big.NewInt(10000)
	repsBytes := vmhost.PadBytesLeft(reps.Bytes(), 8)

	test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(codeOpcodes)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithGasProvided(1000000).
			WithFunction("memSize").
			WithArguments(repsBytes).
			Build()).
		AndAssertResults(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok()
		})
}

func TestExecutionRuntimeCodeSizeUpgradeContract(t *testing.T) {
	oldCode := test.GetTestSCCode("answer", "../../")
	newCode := test.GetTestSCCode("counter", "../../")

	expectedCodeSize := uint64(len(newCode))

	testCase := test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithOwner(test.UserAddress).
				WithCode(oldCode)).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithCallerAddr(test.UserAddress).
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(1_000_000).
			WithFunction("answer").
			Build())

	testCase.
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok()
			require.Equal(t,
				uint64(len(oldCode)),
				host.Runtime().GetSCCodeSize())
		})

	testCase.
		WithInput(test.CreateTestContractCallInputBuilder().
			WithCallerAddr(test.UserAddress).
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(1_000_000).
			WithFunction(vmhost.UpgradeFunctionName).
			WithArguments(newCode, test.DefaultCodeMetadata).
			Build())

	testCase.AndAssertResultsWithoutReset(func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
		verify.Ok()
		require.Equal(t,
			expectedCodeSize,
			host.Runtime().GetSCCodeSize())
	})
}

func TestExecution_WarmInstance_ExecutionStatus(t *testing.T) {
	testCase := test.BuildInstanceCallTest(t).
		WithContracts(
			test.CreateInstanceContract(test.ParentAddress).
				WithCode(test.GetTestSCCode("breakpoint", "../../")))

	makeInput := func(behaviour byte) *vmcommon.ContractCallInput {
		return test.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("testFunc").
			WithArguments([]byte{behaviour}).
			Build()
	}

	vmInputOk := makeInput(0)
	vmInputUserError := makeInput(1)
	vmInputExecutionFailed := makeInput(2)

	testCase.WithInput(vmInputOk).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{100}).ReturnMessage("")
		})

	testCase.WithInput(vmInputUserError).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.UserError().ReturnData().ReturnMessage("exit here")
		})

	testCase.WithInput(vmInputOk).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{100}).ReturnMessage("")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputExecutionFailed).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.ExecutionFailed().ReturnData().ReturnMessage("execution failed")
		})

	testCase.WithInput(vmInputOk).
		AndAssertResultsWithoutReset(func(host vmhost.VMHost, stubBlockchainHook *contextmock.BlockchainHookStub, verify *test.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{100}).ReturnMessage("")
		})
}

func TestExecution_Mocked_OnSameFollowedByOnDest(t *testing.T) {
	_, err := test.BuildMockInstanceCallTest(t).
		WithContracts(
			test.CreateMockContract(test.ParentAddress).
				WithBalance(1000).
				WithMethods(func(parentInstance *contextmock.InstanceMock, config interface{}) {
					parentInstance.AddMockMethod("callChild", func() *contextmock.InstanceMock {
						host := parentInstance.Host
						host.Output().Finish([]byte("parent returns this"))
						_ = host.Metering().UseGasBounded(500)
						vmhooks.ExecuteOnSameContextWithTypedArgs(host, 1000, big.NewInt(4), []byte("doSomething"), test.ChildAddress, make([][]byte, 2))
						return parentInstance
					})
				}),
			test.CreateMockContract(test.ChildAddress).
				WithBalance(100).
				WithMethods(func(childInstance *contextmock.InstanceMock, config interface{}) {
					childInstance.AddMockMethod("doSomething", func() *contextmock.InstanceMock {
						host := childInstance.Host
						host.Output().Finish([]byte("child returns this"))
						_ = host.Metering().UseGasBounded(100)
						vmhooks.ExecuteOnDestContextWithTypedArgs(host, 100, big.NewInt(2), []byte("doSomethingNephew"), test.NephewAddress, make([][]byte, 2), true)
						return childInstance
					})
				}),
			test.CreateMockContract(test.NephewAddress).
				WithBalance(0).
				WithMethods(func(nephewInstance *contextmock.InstanceMock, config interface{}) {
					nephewInstance.AddMockMethod("doSomethingNephew", func() *contextmock.InstanceMock {
						host := nephewInstance.Host
						host.Output().Finish([]byte("newphew returns this"))
						caller := host.Runtime().GetVMInput().CallerAddr
						if bytes.Equal(caller, test.ParentAddress) {
							host.Output().Finish([]byte("OK"))
						}
						return nephewInstance
					})
				}),
		).
		WithInput(test.CreateTestContractCallInputBuilder().
			WithRecipientAddr(test.ParentAddress).
			WithGasProvided(1000).
			WithFunction("callChild").
			Build()).
		WithSetup(func(host vmhost.VMHost, world *worldmock.MockWorld) {
			accountHandler, _ := world.GetUserAccount(test.ParentAddress)
			(accountHandler.(*worldmock.Account)).Storage["child"] = test.ChildData
		}).
		AndAssertResults(func(world *worldmock.MockWorld, verify *test.VMOutputVerifier) {
			verify.Ok().
				ReturnData([]byte("parent returns this"), []byte("child returns this"), []byte("newphew returns this"), []byte("OK"))
		})
	require.Nil(t, err)
}

// makeBytecodeWithLocals rewrites the bytecode of "answer" to change the
// number of i64 locals it instantiates
func makeBytecodeWithLocals(numLocals uint64) []byte {
	originalCode := test.GetTestSCCode("answer-locals", "../../")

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
		verify := test.NewVMOutputVerifier(tb, vmOutput, err)
		verify.Ok()
	}
}
