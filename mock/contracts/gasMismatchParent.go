package contracts

import (
	"math/big"

	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
)

// GasMismatchAsyncCallParentMock is an exposed mock contract method
func GasMismatchAsyncCallParentMock(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("gasMismatchParent", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		managedTypes := host.ManagedTypes()
		instance := contextmock.GetMockInstance(host)

		destHandle := managedTypes.NewManagedBufferFromBytes(testcommon.ChildAddress)
		valueHandle := managedTypes.NewBigIntFromInt64(0)
		functionHandle := managedTypes.NewManagedBufferFromBytes([]byte("gasMismatchChild"))
		argumentsHandle := managedTypes.NewManagedBuffer()
		_ = managedTypes.WriteManagedVecOfManagedBuffers([][]byte{}, argumentsHandle)

		vmhooks.ManagedAsyncCallWithHost(
			host,
			destHandle,
			valueHandle,
			functionHandle,
			argumentsHandle,
		)

		return instance

	})
}

// GasMismatchCallBackParentMock is an exposed mock contract method
func GasMismatchCallBackParentMock(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("callBack", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		output := host.Output()
		arguments := host.Runtime().Arguments()

		output.Finish(big.NewInt(0xCA11BAC3).Bytes())

		for _, arg := range arguments {
			output.Finish(arg)
		}

		output.Finish(big.NewInt(0xCA11BAC3).Bytes())
		return instance
	})
}
