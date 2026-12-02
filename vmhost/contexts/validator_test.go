package contexts

import (
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/builtInFunctions"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/mock"
	"github.com/stretchr/testify/require"
)

func testImportNames() vmcommon.FunctionNames {
	importNames := make(vmcommon.FunctionNames)
	var empty struct{}
	importNames["getArgument"] = empty
	importNames["asyncCall"] = empty
	return importNames
}

func TestFunctionsGuard_isValidFunctionName(t *testing.T) {
	builtInFuncContainer := builtInFunctions.NewBuiltInFunctionContainer()
	_ = builtInFuncContainer.Add("protocolFunctionFoo", &mock.BuiltInFunctionStub{})
	_ = builtInFuncContainer.Add("protocolFunctionBar", &mock.BuiltInFunctionStub{})

	validator := newWASMValidator(testImportNames(), builtInFuncContainer, worldmock.EnableEpochsHandlerStubAllFlags())

	require.Nil(t, validator.verifyValidFunctionName("foo"))
	require.Nil(t, validator.verifyValidFunctionName("_"))
	require.Nil(t, validator.verifyValidFunctionName("a"))
	require.Nil(t, validator.verifyValidFunctionName("i"))

	require.NotNil(t, validator.verifyValidFunctionName(""))
	require.NotNil(t, validator.verifyValidFunctionName("3"))
	require.NotNil(t, validator.verifyValidFunctionName("π"))
	require.NotNil(t, validator.verifyValidFunctionName("2foo"))
	require.NotNil(t, validator.verifyValidFunctionName("-"))
	require.NotNil(t, validator.verifyValidFunctionName("â"))
	require.NotNil(t, validator.verifyValidFunctionName("ș"))
	require.NotNil(t, validator.verifyValidFunctionName("Ä"))

	require.NotNil(t, validator.verifyValidFunctionName("protocolFunctionFoo"))
	require.NotNil(t, validator.verifyValidFunctionName("protocolFunctionBar"))

	require.Nil(t, validator.verifyValidFunctionName(strings.Repeat("_", 255)))
	require.NotNil(t, validator.verifyValidFunctionName(strings.Repeat("_", 256)))

	require.NotNil(t, validator.verifyValidFunctionName("getArgument"))
	require.NotNil(t, validator.verifyValidFunctionName("asyncCall"))
	require.Nil(t, validator.verifyValidFunctionName("getArgument55"))
}

func TestFunctionsProtected(t *testing.T) {
	host := InitializeVMAndWasmer()

	validator := newWASMValidator(testImportNames(), builtInFunctions.NewBuiltInFunctionContainer(), worldmock.EnableEpochsHandlerStubAllFlags())

	world := worldmock.NewMockWorld()
	imb := contextmock.NewExecutorMock(world)
	instance := imb.CreateAndStoreInstanceMock(t, host, []byte{}, []byte{}, []byte{}, []byte{}, 0, 0, false)

	instance.AddMockMethod("transferValueOnly", func() *contextmock.InstanceMock {
		testHost := instance.Host
		testInstance := contextmock.GetMockInstance(testHost)
		return testInstance
	})

	err := validator.verifyProtectedFunctions(instance)
	require.NotNil(t, err)
}

type instanceWithCustomFunctionNames struct {
	*contextmock.InstanceMock
	customFunctionNames []string
}

func (inst *instanceWithCustomFunctionNames) GetFunctionNames() []string {
	return inst.customFunctionNames
}

func TestValidator_VerifyFunctions_NilGetFunctionNames_Fails(t *testing.T) {
	validator := newWASMValidator(testImportNames(), builtInFunctions.NewBuiltInFunctionContainer(), worldmock.EnableEpochsHandlerStubAllFlags())

	mockInst := &instanceWithCustomFunctionNames{
		InstanceMock:        contextmock.NewInstanceMock(nil),
		customFunctionNames: nil,
	}

	err := validator.verifyFunctions(mockInst)
	require.ErrorIs(t, err, vmhost.ErrContractInvalid)

	errProtected := validator.verifyProtectedFunctions(mockInst)
	require.ErrorIs(t, errProtected, vmhost.ErrContractInvalid)
}

// A contract that exports no functions is invalid (it always was).
func TestValidator_VerifyFunctions_NoFunctionNames_Fails(t *testing.T) {
	validator := newWASMValidator(testImportNames(), builtInFunctions.NewBuiltInFunctionContainer(), worldmock.EnableEpochsHandlerStubAllFlags())

	mockInst := &instanceWithCustomFunctionNames{
		InstanceMock:        contextmock.NewInstanceMock(nil),
		customFunctionNames: []string{},
	}

	err := validator.verifyFunctions(mockInst)
	require.ErrorIs(t, err, vmhost.ErrContractInvalid)
}

// The format of the names is checked by the executor (see vmhost/hosttest/executor/function_names_test.go),
// before the validator sees them. What is left here is the reserved names.
func TestValidator_VerifyFunctions_ReservedNames(t *testing.T) {
	builtInFuncContainer := builtInFunctions.NewBuiltInFunctionContainer()
	_ = builtInFuncContainer.Add("protocolFunctionFoo", &mock.BuiltInFunctionStub{})
	validator := newWASMValidator(testImportNames(), builtInFuncContainer, worldmock.EnableEpochsHandlerStubAllFlags())

	verify := func(names ...string) error {
		return validator.verifyFunctions(&instanceWithCustomFunctionNames{
			InstanceMock:        contextmock.NewInstanceMock(nil),
			customFunctionNames: names,
		})
	}

	require.Nil(t, verify("init", "callBack", "foo"))
	require.ErrorIs(t, verify("init", "getArgument"), vmhost.ErrInvalidFunctionName)
	require.ErrorIs(t, verify("protocolFunctionFoo"), vmhost.ErrInvalidFunctionName)
	require.ErrorIs(t, verify("foo", vmhost.UpgradeFunctionName), vmhost.ErrInvalidFunctionName)
	require.ErrorIs(t, verify(vmhost.DeleteFunctionName), vmhost.ErrInvalidFunctionName)

	// protected names are a separate check
	errProtected := validator.verifyProtectedFunctions(&instanceWithCustomFunctionNames{
		InstanceMock:        contextmock.NewInstanceMock(nil),
		customFunctionNames: []string{"a", "transferValueOnly"},
	})
	require.ErrorIs(t, errProtected, vmhost.ErrContractInvalid)
}

func TestValidator_VerifyProtectedFunctions_SCDeployAndSCUpgrade(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		funcName         string
		expectErrFlagOff bool
		expectErrFlagOn  bool
	}{
		{name: "SCDeploy", funcName: core.SCDeployIdentifier, expectErrFlagOff: false, expectErrFlagOn: true},
		{name: "SCUpgrade", funcName: core.SCUpgradeIdentifier, expectErrFlagOff: false, expectErrFlagOn: true},
		{name: "internalVMErrors", funcName: core.InternalVMErrorsOperation, expectErrFlagOff: true, expectErrFlagOn: true},
		{name: "transferValueOnly", funcName: vmhost.TransferValueOnlyString, expectErrFlagOff: true, expectErrFlagOn: true},
		{name: "writeLog", funcName: core.WriteLogIdentifier, expectErrFlagOff: true, expectErrFlagOn: true},
		{name: "signalError", funcName: core.SignalErrorOperation, expectErrFlagOff: true, expectErrFlagOn: true},
		{name: "completedTxEvent", funcName: core.CompletedTxEventIdentifier, expectErrFlagOff: true, expectErrFlagOn: true},
		{name: "normalEndpoint", funcName: "myEndpoint", expectErrFlagOff: false, expectErrFlagOn: false},
	}

	for _, flagEnabled := range []bool{false, true} {
		flagEnabled := flagEnabled
		t.Run("flag="+strconv.FormatBool(flagEnabled), func(t *testing.T) {
			t.Parallel()

			epochsHandler := &worldmock.EnableEpochsHandlerStub{
				IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
					return flag == vmhost.VMHardeningV1Flag && flagEnabled
				},
			}
			validator := newWASMValidator(testImportNames(), builtInFunctions.NewBuiltInFunctionContainer(), epochsHandler)

			for _, tc := range testCases {
				tc := tc
				t.Run(tc.name, func(t *testing.T) {
					mockInst := &instanceWithCustomFunctionNames{
						InstanceMock:        contextmock.NewInstanceMock(nil),
						customFunctionNames: []string{tc.funcName},
					}
					err := validator.verifyProtectedFunctions(mockInst)
					expectErr := tc.expectErrFlagOff
					if flagEnabled {
						expectErr = tc.expectErrFlagOn
					}
					if expectErr {
						require.ErrorIs(t, err, vmhost.ErrContractInvalid)
					} else {
						require.NoError(t, err)
					}
				})
			}
		})
	}
}

func BenchmarkLockUnlockOSThread(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		runtime.LockOSThread()
		runtime.UnlockOSThread()
	}
}
