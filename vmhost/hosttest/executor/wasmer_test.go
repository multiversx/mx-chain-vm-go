package executortest

import (
	"math/big"
	"testing"

	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	"github.com/multiversx/mx-chain-vm-go/executor"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/wasmer2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWASMGlobals_NoGlobals(t *testing.T) {
	value := int64(42)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/noglobals", "noglobals", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("getnumber").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData(
				big.NewInt(value).Bytes(),
			)
		})
}

func TestWASMGlobals_SingleMutable(t *testing.T) {
	value := int64(66561)

	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/single-mutable", "single-mutable", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("getglobal").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData(
				big.NewInt(value).Bytes(),
			)
		})
}

func TestWASMGlobals_ImportedGlobal(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/imported-global", "imported-global", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("get_imported_global").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestWASMGlobals_MultipleMutables_WithReset(t *testing.T) {
	testCase := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/multiple-mutable", "multiple-mutable", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("increment_globals").
			Build())

	assertFunc := func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
		verify.Ok().ReturnData(
			[]byte{},
			[]byte{2},
			[]byte{3},
			[]byte{5},
			[]byte{7})
	}

	testCase.AndAssertResultsWithoutReset(assertFunc)
	testCase.AndAssertResultsWithoutReset(assertFunc)
}

func TestWASMGlobals_SingleImmutable(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/single-immutable", "single-immutable", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("getglobal").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestWasmMemories_DeployWithoutMemory(t *testing.T) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(1000).
			WithContractCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/memoryless", "memoryless", "../../../")).
			Build()).
		WithAddress(newAddress).
		AndAssertResults(func(blockchainHook *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestWASMMemories_NoPages(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-no-pages", "mem-no-pages", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{42})
		})
}

func TestWASMMemories_NoMaxPages(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-no-max-pages", "mem-no-max-pages", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{42})
		})
}

func TestWASMMemories_SinglePage(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-single-page", "mem-single-page", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{42})
		})
}

func TestWASMMemories_MultiplePages(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-multiple-pages", "mem-multiple-pages", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{42})
		})
}

func TestWASMMemories_MultipleMaxPages(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-multiple-max-pages", "mem-multiple-max-pages", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.Ok().ReturnData([]byte{42})
		})
}

func TestWASMMemories_ExceededPages(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-exceeded-pages", "mem-exceeded-pages", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestWASMMemories_ExceededMaxPages(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-exceeded-max-pages", "mem-exceeded-max-pages", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestWASMMemories_MinPagesGreaterThanMaxPages(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-min-pages-greater-than-max-pages", "mem-min-pages-greater-than-max-pages", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestWASMMemories_MultipleMemories(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/multiple-memories", "multiple-memories", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func TestWASMMemories_ResetContent(t *testing.T) {
	testCase := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-content", "mem-content", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build())

	keyword := "ok"
	keywordOffset := 1024

	assertFunc := func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
		verify.Ok().ReturnData([]byte(keyword))
		instance := extractSingleTrackedInstanceFromHost(verify.T, host)
		require.NotNil(verify.T, instance)
		memory := instance.MemDump()
		require.Len(verify.T, memory, int(1*vmhost.WASMPageSize))
		require.Equal(verify.T, keyword, string(memory[keywordOffset:keywordOffset+len(keyword)]))
	}

	testCase.AndAssertResultsWithoutReset(assertFunc)
	testCase.AndAssertResultsWithoutReset(assertFunc)
}

func TestWASMMemories_ResetDataInitializers(t *testing.T) {
	testCase := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-data-initializer", "mem-data-initializer", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build())

	keyword := "ok"
	keywordOffset := 1024

	assertFunc := func(host vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
		verify.Ok().ReturnData([]byte(keyword))

		instance := extractSingleTrackedInstanceFromHost(verify.T, host)
		require.NotNil(verify.T, instance)

		memory := instance.MemDump()
		require.Len(verify.T, memory, int(1*vmhost.WASMPageSize))
		require.Equal(verify.T, keyword, string(memory[keywordOffset:keywordOffset+len(keyword)]))
	}

	testCase.AndAssertResultsWithoutReset(assertFunc)
	testCase.AndAssertResultsWithoutReset(assertFunc)
}

func TestWASMMemories_WithGrow(t *testing.T) {
	testCase := testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/mem-grow", "mem-grow", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("main").
			Build())

	assertFunc := func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
		verify.Ok().ReturnData(
			big.NewInt(6).Bytes(),
		)
	}

	for i := 0; i < 10; i++ {
		testCase.AndAssertResultsWithoutReset(assertFunc)
	}
}

func TestWASMCreateAndCall(t *testing.T) {
	deployInput := testcommon.CreateTestContractCreateInputBuilder().
		WithGasProvided(100000).
		WithContractCode(testcommon.GetTestSCCode("counter", "../../../")).
		WithCallerAddr(testcommon.UserAddress).
		Build()

	world := worldmock.NewMockWorld()
	host := testcommon.NewTestHostBuilder(t).
		WithBlockchainHook(world).
		WithBuiltinFunctions().
		Build()
	world.NewAddressMocks = append(world.NewAddressMocks, &worldmock.NewAddressMock{
		CreatorAddress: testcommon.UserAddress,
		CreatorNonce:   0,
		NewAddress:     testcommon.ParentAddress,
	})
	world.AcctMap.CreateAccount(testcommon.UserAddress, world)
	vmOutput, err := host.RunSmartContractCreate(deployInput)
	verify := testcommon.NewVMOutputVerifier(t, vmOutput, err)
	verify.Ok()
	err = world.UpdateAccounts(vmOutput.OutputAccounts, nil)
	assert.Nil(t, err)

	input := testcommon.CreateTestContractCallInputBuilder().
		WithGasProvided(100000).
		WithFunction("increment").
		WithCallerAddr(testcommon.UserAddress).
		WithRecipientAddr(testcommon.ParentAddress).
		Build()

	for i := 0; i < 10; i++ {
		vmOutput, err = host.RunSmartContractCall(input)
		verify = testcommon.NewVMOutputVerifier(t, vmOutput, err)
		verify.Ok()
	}
}

func TestWASMMiddleware_GlobalsUnreachable(t *testing.T) {
	testcommon.BuildInstanceCallTest(t).
		WithContracts(
			testcommon.CreateInstanceContract(testcommon.ParentAddress).
				WithCode(testcommon.GetTestSCCodeModuleFromWat("wasmbacking/middleware-globals", "middleware-globals", "../../../"))).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithGasProvided(100000).
			WithFunction("getglobal").
			Build()).
		WithExecutorFactory(wasmer2.ExecutorFactory()).
		AndAssertResults(func(_ vmhost.VMHost, _ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			verify.ContractInvalid()
		})
}

func extractSingleTrackedInstanceFromHost(tb testing.TB, host vmhost.VMHost) executor.Instance {
	trackedInstances := host.Runtime().GetInstanceTracker().TrackedInstances()
	require.Len(tb, trackedInstances, 1)

	for _, inst := range trackedInstances {
		return inst
	}

	return nil
}
