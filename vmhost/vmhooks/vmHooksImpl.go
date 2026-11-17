package vmhooks

import (
	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-vm-go/crypto"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/multiversx/mx-chain-vm-go/math"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

//go:generate go run generate/cmd/eiGenMain.go

// VMHooksImpl is the VM structure that implements VMHooks,
// with all the hooks (callbacks) from the executor.
type VMHooksImpl struct {
	host vmhost.VMHost
}

// NewVMHooksImpl creates a new VMHooksImpl instance.
func NewVMHooksImpl(host vmhost.VMHost) *VMHooksImpl {
	return &VMHooksImpl{
		host: host,
	}
}

// MemLoad returns the contents from the given offset of the WASM memory.
func (context *VMHooksImpl) MemLoad(memPtr executor.MemPtr, length executor.MemLength) ([]byte, error) {
	if check.IfNil(context.host) || context.host.Runtime() == nil {
		return nil, vmhost.ErrNilInstance
	}
	instance := context.host.Runtime().GetInstance()
	if check.IfNil(instance) {
		return nil, vmhost.ErrNilInstance
	}

	return instance.MemLoad(memPtr, length)
}

// MemLoadAddress loads a fixed-size address from WASM linear memory and rejects truncated slices under FixRawHooksCopyGasLimitsFlag
func (context *VMHooksImpl) MemLoadAddress(memPtr executor.MemPtr) ([]byte, error) {
	address, err := context.MemLoad(memPtr, vmhost.AddressLen)
	if err != nil {
		return nil, err
	}
	if context.host.Runtime().FixRawHooksCopyGasLimits() && len(address) != vmhost.AddressLen {
		return nil, vmhost.ErrLengthOfBufferNotCorrect
	}

	return address, nil
}

// MemLoadMultiple returns multiple byte slices loaded from the WASM memory, starting at the given offset and having the provided lengths.
func (context *VMHooksImpl) MemLoadMultiple(memPtr executor.MemPtr, lengths []int32) ([][]byte, error) {
	if len(lengths) == 0 {
		return [][]byte{}, nil
	}

	results := make([][]byte, len(lengths))

	for i, length := range lengths {
		result, err := context.MemLoad(memPtr, length)
		if err != nil {
			return nil, err
		}

		results[i] = result
		memPtr = memPtr.Offset(length)
	}

	return results, nil
}

// MemStore stores the given data in the WASM memory at the given offset.
func (context *VMHooksImpl) MemStore(memPtr executor.MemPtr, data []byte) error {
	if check.IfNil(context.host) || context.host.Runtime() == nil {
		return vmhost.ErrNilInstance
	}
	instance := context.host.Runtime().GetInstance()
	if check.IfNil(instance) {
		return vmhost.ErrNilInstance
	}

	return instance.MemStore(memPtr, data)
}

func (context *VMHooksImpl) consumeDataCopyGas(numBytes uint64) error {
	if check.IfNil(context.host) || context.host.Runtime() == nil {
		return vmhost.ErrNilInstance
	}
	if !context.host.Runtime().FixRawHooksCopyGasLimits() {
		return nil
	}

	metering := context.GetMeteringContext()
	if metering == nil {
		return vmhost.ErrNilVMHost
	}
	gasToUse := math.MulUint64(metering.GasSchedule().BaseOperationCost.DataCopyPerByte, numBytes)
	return metering.UseGasBounded(gasToUse)
}

// ConsumeCopyGas meters per-byte copy gas under FixRawHooksCopyGasLimitsFlag
func (context *VMHooksImpl) ConsumeCopyGas(data []byte) error {
	return context.consumeDataCopyGas(uint64(len(data)))
}

// MemLoadWithCopyGas meters copy gas and loads bytes from WASM linear memory
func (context *VMHooksImpl) MemLoadWithCopyGas(memPtr executor.MemPtr, length executor.MemLength) ([]byte, error) {
	if length > 0 {
		if err := context.consumeDataCopyGas(uint64(length)); err != nil {
			return nil, err
		}
	}
	return context.MemLoad(memPtr, length)
}

// MemStoreWithCopyGas meters copy gas and stores data into WASM linear memory
func (context *VMHooksImpl) MemStoreWithCopyGas(memPtr executor.MemPtr, data []byte) error {
	err := context.ConsumeCopyGas(data)
	if err != nil {
		return err
	}

	return context.MemStore(memPtr, data)
}

// GetVMHost returns the vm Context from the vm context map
func (context *VMHooksImpl) GetVMHost() vmhost.VMHost {
	return context.host
}

// GetBlockchainContext returns the blockchain context
func (context *VMHooksImpl) GetBlockchainContext() vmhost.BlockchainContext {
	return context.host.Blockchain()
}

// GetRuntimeContext returns the runtime context
func (context *VMHooksImpl) GetRuntimeContext() vmhost.RuntimeContext {
	return context.host.Runtime()
}

// GetCryptoContext returns the crypto context
func (context *VMHooksImpl) GetCryptoContext() crypto.VMCrypto {
	return context.host.Crypto()
}

// GetManagedTypesContext returns the big int context
func (context *VMHooksImpl) GetManagedTypesContext() vmhost.ManagedTypesContext {
	return context.host.ManagedTypes()
}

// GetOutputContext returns the output context
func (context *VMHooksImpl) GetOutputContext() vmhost.OutputContext {
	return context.host.Output()
}

// GetMeteringContext returns the metering context
func (context *VMHooksImpl) GetMeteringContext() vmhost.MeteringContext {
	return context.host.Metering()
}

// GetStorageContext returns the storage context
func (context *VMHooksImpl) GetStorageContext() vmhost.StorageContext {
	return context.host.Storage()
}

// FailExecution fails the execution with the provided error
func (context *VMHooksImpl) FailExecution(err error) {
	FailExecution(context.host, err)
}

// GetEnableEpochsHandler returns the enable epochs handler
func (context *VMHooksImpl) GetEnableEpochsHandler() vmhost.EnableEpochsHandler {
	return context.host.EnableEpochsHandler()
}

// FailExecution fails the execution with the provided error
func FailExecution(host vmhost.VMHost, err error) {
	if err == nil {
		return
	}

	runtime := host.Runtime()
	metering := host.Metering()
	_ = metering.UseGasBounded(metering.GasLeft())
	runtime.FailExecution(err)
}
