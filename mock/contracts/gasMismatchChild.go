package contracts

import (
	"math/big"

	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
)

// GasMismatchAsyncCallChildMock is an exposed mock contract method
func GasMismatchAsyncCallChildMock(instanceMock *contextmock.InstanceMock, _ interface{}) {
	instanceMock.AddMockMethod("gasMismatchChild", func() *contextmock.InstanceMock {
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)
		host.Output().Finish(big.NewInt(42).Bytes())
		return instance
	})
}
