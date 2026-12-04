package contracts

import (
	"errors"
	"math/big"

	"github.com/multiversx/mx-chain-core-go/data/vm"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// TransferToAsyncParentOnCallbackChildMock -
func TransferToAsyncParentOnCallbackChildMock(instanceMock *contextmock.InstanceMock, config interface{}) {
	testConfig := config.(*testcommon.TestConfig)
	instanceMock.AddMockMethod("transferToThirdParty", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		_ = host.Metering().UseGasBounded(testConfig.GasUsedByChild)

		runtime := host.Runtime()
		output := host.Output()

		vmInput := runtime.GetVMInput()
		scAddress := host.Runtime().GetContextAddress()
		arguments := host.Runtime().Arguments()

		valueToTransfer := big.NewInt(0).SetBytes(arguments[0])

		_ = output.Transfer(
			vmInput.CallerAddr,
			scAddress,
			0,
			0,
			valueToTransfer,
			nil,
			nil,
			vm.DirectCall)
		return instance
	})
}

// TransferToThirdPartyAsyncChildMock is an exposed mock contract method
func TransferToThirdPartyAsyncChildMock(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("transferToThirdParty", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		metering := host.Metering()
		err := metering.UseGasBounded(testConfig.GasUsedByChild)
		if err != nil {
			host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointOutOfGas)
			return instance
		}

		arguments := host.Runtime().Arguments()
		outputContext := host.Output()

		_, _ = host.Storage().SetStorage(testcommon.OriginalCallerChild, host.Runtime().GetOriginalCallerAddress())

		if len(arguments) != 3 {
			host.Runtime().SignalUserError("wrong num of arguments")
			return instance
		}

		behavior := byte(0)
		if len(arguments[2]) != 0 {
			behavior = arguments[2][0]
		}
		err = handleChildBehaviorArgument(host, behavior)
		if err != nil {
			return instance
		}

		scAddress := host.Runtime().GetContextAddress()
		valueToTransfer := big.NewInt(0).SetBytes(arguments[0])
		err = outputContext.Transfer(
			testConfig.GetThirdPartyAddress(),
			scAddress,
			0,
			0,
			valueToTransfer,
			nil,
			arguments[1],
			0)
		if err != nil {
			host.Runtime().SignalUserError(err.Error())
			return instance
		}

		outputContext.Finish([]byte("thirdparty"))

		valueToTransfer = big.NewInt(testConfig.TransferToVault)
		err = outputContext.Transfer(
			testConfig.GetVaultAddress(),
			scAddress,
			0,
			0,
			valueToTransfer,
			nil,
			[]byte{},
			0)
		if err != nil {
			host.Runtime().SignalUserError(err.Error())
			return instance
		}

		outputContext.Finish([]byte("vault"))

		_, _ = host.Storage().SetStorage(testcommon.ChildKey, testcommon.ChildData)

		return instance
	})
}

// ExecutedOnSameContextByCallback is an exposed mock contract method
func ExecutedOnSameContextByCallback(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("executedOnSameContextByCallback", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		_, _ = host.Storage().SetStorage(testcommon.ParentKeyB, testcommon.ParentDataA)
		return instance
	})
}

func handleChildBehaviorArgument(host vmhost.VMHost, behavior byte) error {
	if behavior == 1 {
		host.Runtime().SignalUserError("child error")
		return errors.New("behavior / child error")
	}
	if behavior == 2 {
		for {
			host.Output().Finish([]byte("loop"))
		}
	}
	host.Output().Finish([]byte{behavior})
	return nil
}
