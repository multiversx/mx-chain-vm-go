package wasmer2

import (
	"fmt"
	"reflect"
	"runtime"
	"unsafe"

	"github.com/multiversx/mx-chain-vm-go/executor"
)

var _ = (executor.Memory)((*Wasmer2Memory)(nil))

// Wasmer2Instance represents a WebAssembly instance.
type Wasmer2Memory struct {
	// The underlying WebAssembly instance.
	cgoInstance *cWasmerInstanceT

	// centralizedErrors: see Wasmer2Instance.
	centralizedErrors bool
}

// Length calculates the memory length (in bytes).
func (memory *Wasmer2Memory) Length() uint32 {
	return uint32(cWasmerMemoryDataLength(memory.cgoInstance))
}

// Data returns a slice of bytes over the WebAssembly memory.
// nolint
func (memory *Wasmer2Memory) Data() []byte {
	var length = memory.Length()
	var data = (*uint8)(cWasmerMemoryData(memory.cgoInstance))

	var header reflect.SliceHeader
	header = *(*reflect.SliceHeader)(unsafe.Pointer(&header))

	header.Data = uintptr(unsafe.Pointer(data))
	header.Len = int(length)
	header.Cap = int(length)

	return *(*[]byte)(unsafe.Pointer(&header))
}

// Grow the memory by a number of pages (65kb each).
func (memory *Wasmer2Memory) Grow(numberOfPages uint32) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var cError cWasmerErrorT
	var growResult = cWasmerMemoryGrow(memory.cgoInstance, cUint32T(numberOfPages), &cError)

	if growResult != cWasmerOk {
		executorError := newExecutorError(growResult, &cError, memory.centralizedErrors)
		if memory.centralizedErrors {
			return executorError
		}
		if executorError.Message == "unknown details" {
			executorError.Message = "(unknown details)"
		}
		return fmt.Errorf("memory grow error: Failed to grow the memory:\n    %w", executorError)
	}

	return nil
}

// Destroy destroys inner memory. Does nothing in wasmer2.
func (memory *Wasmer2Memory) Destroy() {
}

// IsInterfaceNil returns true if underlying object is nil
func (memory *Wasmer2Memory) IsInterfaceNil() bool {
	return memory == nil
}
