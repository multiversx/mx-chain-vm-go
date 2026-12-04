package contracts

import (
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
)

// LoadStore is an exposed mock contract method
func LoadStore(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("loadStore", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		arguments := host.Runtime().Arguments()
		if len(arguments) != 1 {
			host.Runtime().SignalUserError("needs 1 argument")
			return instance
		}

		key := arguments[0]
		_, _ = vmhooks.StorageLoadWithWithTypedArgs(host, key)
		value, _ := vmhooks.StorageLoadWithWithTypedArgs(host, key)

		host.Output().Finish(value)
		return instance
	})
}

// LoadStoreFromAddress is an exposed mock contract method
func LoadStoreFromAddress(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("loadStoreFromAddress", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		arguments := host.Runtime().Arguments()
		if len(arguments) != 2 {
			host.Runtime().SignalUserError("need 2 arguments")
			return instance
		}

		address := arguments[0]
		key := arguments[1]

		_, _ = vmhooks.StorageLoadFromAddressWithTypedArgs(host, address, key)
		value, _ := vmhooks.StorageLoadFromAddressWithTypedArgs(host, address, key)

		host.Output().Finish(value)
		return instance
	})
}

// SetStore is an exposed mock contract method
func SetStore(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("setStore", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		arguments := host.Runtime().Arguments()
		if len(arguments) != 2 {
			host.Runtime().SignalUserError("needs 2 arguments")
			return instance
		}

		key := arguments[0]
		value := arguments[1]

		vmhooks.StorageStoreWithTypedArgs(host, key, value)
		vmhooks.StorageStoreWithTypedArgs(host, key, value)

		return instance
	})
}
