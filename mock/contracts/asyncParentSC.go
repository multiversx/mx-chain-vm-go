package contracts

import (
	"bytes"
	"errors"
	"math/big"

	"github.com/multiversx/mx-chain-vm-common-go/txDataBuilder"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
)

// test variables
var (
	AsyncChildFunction = "transferToThirdParty"
	AsyncChildData     = " there"
	ExpectedClosure    = []byte{4, 5, 6}
)

// PerformAsyncCallParentMock is an exposed mock contract method
func PerformAsyncCallParentMock(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("performAsyncCall", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		err := host.Metering().UseGasBounded(testConfig.GasUsedByParent)
		if err != nil {
			host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointOutOfGas)
			return instance
		}

		_, _ = host.Storage().SetStorage(testcommon.ParentKeyA, testcommon.ParentDataA)
		_, _ = host.Storage().SetStorage(testcommon.ParentKeyB, testcommon.ParentDataB)
		_, _ = host.Storage().SetStorage(testcommon.OriginalCallerParent, host.Runtime().GetOriginalCallerAddress())
		host.Output().Finish(testcommon.ParentFinishA)
		host.Output().Finish(testcommon.ParentFinishB)

		scAddress := host.Runtime().GetContextAddress()
		transferValue := big.NewInt(testConfig.TransferToThirdParty)
		err = host.Output().Transfer(testConfig.GetThirdPartyAddress(), scAddress, 0, 0, transferValue, nil, []byte("hello"), 0)
		if err != nil {
			host.Runtime().SignalUserError(err.Error())
			return instance
		}

		_, err = host.Async().GetCallbackClosure()
		if err != vmhost.ErrAsyncNoCallbackForClosure {
			host.Runtime().SignalUserError("should not be a closure")
			return instance
		}

		err = RegisterAsyncCallToChild(host, testConfig, host.Runtime().Arguments())
		if err != nil {
			host.Runtime().SignalUserError(err.Error())
			return instance
		}

		return instance

	})
}

// RegisterAsyncCallToChild is resued also in some tests before async context serialization
func RegisterAsyncCallToChild(host vmhost.VMHost, config interface{}, arguments [][]byte) error {
	testConfig := config.(*testcommon.TestConfig)
	callData := txDataBuilder.NewBuilder()
	callData.Func(AsyncChildFunction)
	callData.Int64(testConfig.TransferToThirdParty)
	callData.Str(AsyncChildData)
	callData.Bytes(arguments[0])

	value := big.NewInt(testConfig.TransferFromParentToChild).Bytes()
	async := host.Async()
	if !testConfig.IsLegacyAsync {
		err := host.Async().RegisterAsyncCall("testGroup", &vmhost.AsyncCall{
			Status:          vmhost.AsyncCallPending,
			Destination:     testConfig.GetChildAddress(),
			Data:            callData.ToBytes(),
			ValueBytes:      value,
			SuccessCallback: testConfig.SuccessCallback,
			ErrorCallback:   testConfig.ErrorCallback,
			GasLimit:        testConfig.GasProvidedToChild,
			GasLocked:       testConfig.GasToLock,
			CallbackClosure: ExpectedClosure,
		})
		if err != nil {
			return err
		}
		return nil
	} else {
		return async.RegisterLegacyAsyncCall(testConfig.GetChildAddress(), callData.ToBytes(), value)
	}
}

// SimpleCallbackMock is an exposed mock contract method
func SimpleCallbackMock(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("callBack", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		arguments := host.Runtime().Arguments()

		for _, esdtTransfer := range host.Runtime().GetVMInput().ESDTTransfers {
			host.Output().Finish(esdtTransfer.ESDTTokenName)
			host.Output().Finish(esdtTransfer.ESDTValue.Bytes())
		}

		err := host.Metering().UseGasBounded(testConfig.GasUsedByCallback)
		if err != nil {
			host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointOutOfGas)
			return instance
		}

		if len(arguments) == 1 {
			return instance
		}

		if string(arguments[1]) == "fail" {
			host.Runtime().SignalUserError("callback failed intentionally")
			return instance
		}

		if string(arguments[1]) == "new_async" {
			destination := arguments[2]
			function := arguments[3]
			err = host.Async().RegisterAsyncCall("testGroup", &vmhost.AsyncCall{
				Status:          vmhost.AsyncCallPending,
				Destination:     destination,
				Data:            function,
				ValueBytes:      big.NewInt(0).Bytes(),
				SuccessCallback: "callBack",
				ErrorCallback:   "callBack",
				GasLimit:        testConfig.GasProvidedToChild,
				GasLocked:       150,
			})
			if err != nil {
				host.Runtime().FailExecution(err)
			}
		}

		return instance
	})
}

// CallBackParentMock is an exposed mock contract method
func CallBackParentMock(instanceMock *contextmock.InstanceMock, config interface{}) {
	callbackFunc := func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		arguments := host.Runtime().Arguments()

		_, _ = host.Storage().SetStorage(testcommon.OriginalCallerCallback, host.Runtime().GetOriginalCallerAddress())

		if !testConfig.IsLegacyAsync {
			managed := host.ManagedTypes()
			closureHandle := managed.NewManagedBuffer()
			vmhooks.GetCallbackClosureWithHost(host, closureHandle)
			closure, err := managed.GetBytes(closureHandle)
			if err != nil {
				host.Runtime().SignalUserError("can't get closure")
				return instance
			}
			if err != nil || !bytes.Equal(closure, ExpectedClosure) {
				host.Runtime().SignalUserError("can't get closure")
				return instance
			}
		}

		err := host.Metering().UseGasBounded(testConfig.GasUsedByCallback)
		if err != nil {
			host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointOutOfGas)
			return instance
		}

		if len(arguments) < 2 {
			host.Runtime().SignalUserError("wrong num of arguments")
			return instance
		}

		loadedData, _, _, err := host.Storage().GetStorage(testcommon.ParentKeyB)
		if err != nil {
			host.Runtime().FailExecution(err)
			return instance
		}

		status := bytes.Compare(loadedData, testcommon.ParentDataB)
		if status != 0 {
			status = 1
		}

		if len(arguments) >= 4 {
			err := handleParentBehaviorArgument(host, big.NewInt(0).SetBytes(arguments[1]))
			if err != nil {
				return instance
			}
		}
		err = handleTransferToVault(host, arguments)
		if err != nil {
			host.Runtime().SignalUserError(err.Error())
			return instance
		}

		finishResult(host, status)

		_, _ = host.Storage().SetStorage(testcommon.CallbackKey, testcommon.CallbackData)

		return instance
	}

	instanceMock.AddMockMethod("callBack", callbackFunc)
	instanceMock.AddMockMethod("myCallBack", callbackFunc)
}

// CallbackWithOnSameContext is an exposed mock contract method
func CallbackWithOnSameContext(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("callBack", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		retVal := vmhooks.ExecuteOnSameContextWithTypedArgs(
			host,
			int64(host.Metering().GasLeft()),
			big.NewInt(0),
			[]byte("executedOnSameContextByCallback"),
			testcommon.ChildAddress, // owned by UserAddress2 (the CallserAddr of this callback)
			[][]byte{},
		)

		if retVal != 0 {
			host.Runtime().SignalUserError("execution by caller failed")
			return instance
		}

		return instance
	})
}

func handleParentBehaviorArgument(host vmhost.VMHost, behavior *big.Int) error {
	if behavior.Cmp(big.NewInt(3)) == 0 {
		host.Runtime().SignalUserError("callBack error")
		return errors.New("behavior / parent error")
	}
	if behavior.Cmp(big.NewInt(4)) == 0 {
		for {
			host.Output().Finish([]byte("loop"))
		}
	}

	behaviorBytes := behavior.Bytes()
	if len(behaviorBytes) == 0 {
		behaviorBytes = []byte{0}
	}
	host.Output().Finish(behaviorBytes)

	return nil
}

func mustTransferToVault(arguments [][]byte) bool {
	vault := "vault"
	numArgs := len(arguments)
	if numArgs == 3 {
		if string(arguments[2]) == vault {
			return false
		}
	}

	if numArgs == 4 {
		if string(arguments[3]) == vault {
			return false
		}
	}

	return true
}

func handleTransferToVault(host vmhost.VMHost, arguments [][]byte) error {
	err := error(nil)
	if mustTransferToVault(arguments) {
		valueToTransfer := big.NewInt(4)
		err = host.Output().Transfer(testcommon.VaultAddress, host.Runtime().GetContextAddress(), 0, 0, valueToTransfer, nil, arguments[1], 0)
	}

	return err
}

func finishResult(host vmhost.VMHost, result int) {
	outputContext := host.Output()
	if result == 0 {
		outputContext.Finish([]byte("succ"))
	}
	if result == 1 {
		outputContext.Finish([]byte("fail"))
	}
	if result != 0 && result != 1 {
		outputContext.Finish([]byte("unkn"))
	}
}
