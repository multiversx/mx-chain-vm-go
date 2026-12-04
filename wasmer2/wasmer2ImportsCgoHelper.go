package wasmer2

import (
	"unsafe"

	"github.com/multiversx/mx-chain-vm-go/executor"
)

// getVMHooksFromContextRawPtr gets the VM hooks back from the context pointer that the executor
// passes to every import: it points to a word that holds the address of Wasmer2Executor.vmHooks
// (see initVMHooks). The word is stored as a uintptr, so that the memory handed to C holds no Go
// pointer, and is read back here as a pointer.
func getVMHooksFromContextRawPtr(contextRawPtr unsafe.Pointer) executor.VMHooks {
	vmHooksPtr := *(*unsafe.Pointer)(contextRawPtr)
	return *(*executor.VMHooks)(vmHooksPtr)
}

func funcPointer(cFuncPtr unsafe.Pointer) *[0]byte {
	return (*[0]byte)(cFuncPtr)
}
