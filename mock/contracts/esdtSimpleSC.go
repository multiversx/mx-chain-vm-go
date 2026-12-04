package contracts

import (
	"fmt"
	"math/big"

	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/txDataBuilder"
	"github.com/multiversx/mx-chain-vm-go/executor"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
)

// ExecESDTTransferAndCallChild is an exposed mock contract method
func ExecESDTTransferAndCallChild(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("execESDTTransferAndCall", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		err := host.Metering().UseGasBounded(testConfig.GasUsedByParent)
		if err != nil {
			host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointOutOfGas)
			return instance
		}

		arguments := host.Runtime().Arguments()
		if len(arguments) < 3 {
			host.Runtime().SignalUserError("need 3 arguments")
			return instance
		}

		input := testcommon.DefaultTestContractCallInput()
		input.CallerAddr = host.Runtime().GetContextAddress()
		input.GasProvided = testConfig.GasProvidedToChild
		input.Arguments = [][]byte{
			testcommon.ESDTTestTokenName,
			big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(),
		}
		input.Arguments = append(input.Arguments, arguments[2:]...)
		input.RecipientAddr = arguments[0]
		input.Function = string(arguments[1])

		returnValue := ExecuteOnDestContextInMockContracts(host, input)
		if returnValue != 0 {
			host.Runtime().FailExecution(fmt.Errorf("return value %d", returnValue))
		}

		return instance
	})
}

// ExecESDTTransferWithAPICall is an exposed mock contract method
func ExecESDTTransferWithAPICall(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("execESDTTransferWithAPICall", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		err := host.Metering().UseGasBounded(testConfig.GasUsedByParent)
		if err != nil {
			host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointOutOfGas)
			return instance
		}

		arguments := host.Runtime().Arguments()
		if len(arguments) != 3 {
			host.Runtime().SignalUserError("need 3 arguments")
			return instance
		}

		input := testcommon.DefaultTestContractCallInput()
		input.CallerAddr = host.Runtime().GetContextAddress()
		input.GasProvided = testConfig.GasProvidedToChild
		input.Arguments = [][]byte{
			testcommon.ESDTTestTokenName,
			big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes(),
			arguments[2],
		}
		input.RecipientAddr = arguments[0]

		functionName := arguments[1]
		args := [][]byte{arguments[2]}

		transfer := &vmcommon.ESDTTransfer{
			ESDTValue:      big.NewInt(int64(testConfig.ESDTTokensToTransfer)),
			ESDTTokenName:  testcommon.ESDTTestTokenName,
			ESDTTokenType:  0,
			ESDTTokenNonce: 0,
		}

		vmhooks.TransferESDTNFTExecuteWithTypedArgs(
			host,
			input.RecipientAddr,
			[]*vmcommon.ESDTTransfer{transfer},
			int64(testConfig.GasProvidedToChild),
			functionName,
			args)

		return instance
	})
}

// ExecESDTTransferAndAsyncCallChild is an exposed mock contract method
func ExecESDTTransferAndAsyncCallChild(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("execESDTTransferAndAsyncCall", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		err := host.Metering().UseGasBounded(testConfig.GasUsedByParent)
		if err != nil {
			host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointOutOfGas)
			return instance
		}

		arguments := host.Runtime().Arguments()
		if len(arguments) < 4 {
			host.Runtime().SignalUserError("need at least 4 arguments")
			return instance
		}

		receiver := arguments[0]
		builtInFunction := arguments[1]
		functionToCallOnChild := arguments[2]
		asyncCallType := arguments[3]
		numberOfBackTransfers := big.NewInt(int64(1)).Bytes()
		if len(arguments) > 4 {
			numberOfBackTransfers = arguments[4]
		}

		callData := txDataBuilder.NewBuilder()
		// function to be called on child
		callData.Func(string(builtInFunction))
		callData.Bytes(testcommon.ESDTTestTokenName)
		callData.Bytes(big.NewInt(int64(testConfig.ESDTTokensToTransfer)).Bytes())
		callData.Bytes(functionToCallOnChild)
		callData.Bytes(numberOfBackTransfers)

		value := big.NewInt(0).Bytes()

		if asyncCallType[0] == 0 {
			err = host.Async().RegisterLegacyAsyncCall(receiver, callData.ToBytes(), value)
		} else {
			callbackName := "callBack"
			if host.Runtime().ValidateCallbackName(callbackName) == executor.ErrFuncNotFound {
				callbackName = ""
			}
			err = host.Async().RegisterAsyncCall("testGroup", &vmhost.AsyncCall{
				Status:          vmhost.AsyncCallPending,
				Destination:     receiver,
				Data:            callData.ToBytes(),
				ValueBytes:      value,
				SuccessCallback: callbackName,
				ErrorCallback:   callbackName,
				GasLimit:        testConfig.GasProvidedToChild,
				GasLocked:       testConfig.GasToLock,
			})
		}

		if err != nil {
			host.Runtime().FailExecution(err)
		}

		return instance
	})
}
