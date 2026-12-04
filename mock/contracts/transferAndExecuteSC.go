package contracts

import (
	"encoding/hex"
	"fmt"
	"math/big"

	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
)

// TransferAndExecuteFuncName -
var TransferAndExecuteFuncName = "transferAndExecute"

// TransferAndExecuteReturnData -
var TransferAndExecuteReturnData = []byte{1, 2, 3}

// TransferAndExecute is an exposed mock contract method
func TransferAndExecute(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod(TransferAndExecuteFuncName, func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		_ = host.Metering().UseGasBounded(testConfig.GasUsedByParent)

		arguments := host.Runtime().Arguments()
		noOfTransfers := int(big.NewInt(0).SetBytes(arguments[0]).Int64())

		for transfer := 0; transfer < noOfTransfers; transfer++ {
			vmhooks.TransferValueExecuteWithTypedArgs(host,
				GetChildAddressForTransfer(transfer),
				big.NewInt(testConfig.TransferFromParentToChild),
				int64(testConfig.GasProvidedToChild),
				big.NewInt(int64(transfer)).Bytes(), // transfer data
				[][]byte{},
			)
		}

		host.Output().Finish(TransferAndExecuteReturnData)

		return instance
	})
}

func TransferEGLDToParent(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("transferEGLDToParent", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		_ = host.Metering().UseGasBounded(testConfig.GasUsedByChild)

		vmhooks.TransferValueExecuteWithTypedArgs(host,
			testcommon.ParentAddress,
			big.NewInt(testConfig.ChildBalance/2),
			0,
			[]byte{}, // transfer data
			[][]byte{},
		)

		return instance
	})
}

func TransferAndExecuteWithBuiltIn(instanceMock *contextmock.InstanceMock, config interface{}) {
	instanceMock.AddMockMethod("transferAndExecuteWithBuiltIn", func() *contextmock.InstanceMock {
		testConfig := config.(*testcommon.TestConfig)
		host := instanceMock.Host
		instance := contextmock.GetMockInstance(host)

		_ = host.Metering().UseGasBounded(testConfig.GasUsedByChild)

		transferString := "ESDTTransfer@" + hex.EncodeToString([]byte("XYY-ABCDEF")) + "@" + hex.EncodeToString(big.NewInt(100000).Bytes())
		vmhooks.TransferValueExecuteWithTypedArgs(host,
			testcommon.UserAddress,
			big.NewInt(0),
			1,
			[]byte(transferString),
			[][]byte{},
		)

		return instance
	})
}

// GetChildAddressForTransfer -
func GetChildAddressForTransfer(transfer int) []byte {
	return testcommon.MakeTestSCAddress(fmt.Sprintf("childSC-%d", transfer))
}
