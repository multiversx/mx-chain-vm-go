package vmhookstest

import (
	"testing"

	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
	"github.com/stretchr/testify/assert"
)

func TestManagedMap(t *testing.T) {
	key := []byte("key")
	value := []byte("value")

	_, err := testcommon.BuildMockInstanceCallTest(t).
		WithContracts(
			testcommon.CreateMockContract(testcommon.ParentAddress).
				WithBalance(1000).
				WithMethods(func(instance *contextmock.InstanceMock, config interface{}) {
					instance.AddMockMethod("testFunction", func() *contextmock.InstanceMock {
						host := instance.Host
						managedType := host.ManagedTypes()
						mMap := managedType.NewManagedMap()

						keyBuff := managedType.NewManagedBufferFromBytes(key)
						valueBuff := managedType.NewManagedBufferFromBytes(value)
						err := managedType.ManagedMapPut(mMap, keyBuff, valueBuff)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}

						outValueBuf := managedType.NewManagedBufferFromBytes(
							make([]byte, len(value)))
						err = managedType.ManagedMapGet(mMap, keyBuff, outValueBuf)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}
						outValueBytes, err := managedType.GetBytes(outValueBuf)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}
						host.Output().Finish(outValueBytes)

						contains, err := managedType.ManagedMapContains(mMap, keyBuff)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}
						if contains {
							host.Output().Finish([]byte{1})
						} else {
							host.Output().Finish([]byte{0})
						}

						outValueBuf = managedType.NewManagedBufferFromBytes(
							make([]byte, len(value)))
						err = managedType.ManagedMapRemove(mMap, keyBuff, outValueBuf)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}
						host.Output().Finish(outValueBytes)

						containsAfterRemove, err := managedType.ManagedMapContains(mMap, keyBuff)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}
						if containsAfterRemove {
							host.Output().Finish([]byte{1})
						} else {
							host.Output().Finish([]byte{0})
						}

						outValueBuf = managedType.NewManagedBufferFromBytes(
							make([]byte, len(value)))
						err = managedType.ManagedMapGet(mMap, keyBuff, outValueBuf)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}
						outValueBytes, err = managedType.GetBytes(outValueBuf)
						if err != nil {
							vmhooks.FailExecution(host, err)
							return instance
						}
						host.Output().Finish(outValueBytes)

						return instance
					})
				}),
		).
		WithInput(testcommon.CreateTestContractCallInputBuilder().
			WithRecipientAddr(testcommon.ParentAddress).
			WithGasProvided(1000).
			WithFunction("testFunction").
			Build()).
		AndAssertResults(func(world *worldmock.MockWorld, verify *testcommon.VMOutputVerifier) {
			verify.Ok().
				ReturnData(value, []byte{1}, value, []byte{0}, []byte{})
		})
	assert.Nil(t, err)
}
