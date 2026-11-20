// Package executor contains the interfaces and definitions for the VM Executor
package executor

import (
	"github.com/multiversx/mx-chain-core-go/core/check"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
)

// CompilationOptions contains configurations for instantiating an executor instance.
//
// The unmetered locals and the memory.grow limits are compiled into the instance, so they are
// part of InstanceConfig, not of these options.
type CompilationOptions struct {
	GasLimit           uint64
	OpcodeTrace        bool
	Metering           bool
	RuntimeBreakpoints bool
}

// Executor defines the functionality needed to create any executor instance.
type Executor interface {
	check.NilInterfaceChecker

	// SetInstanceConfig sets the configuration applied to every instance created from now on:
	// opcode version, opcode costs and start function policy.
	SetInstanceConfig(instanceConfig InstanceConfig) error

	// FunctionNames return the low-level function names provided to contracts.
	FunctionNames() vmcommon.FunctionNames

	// NewInstanceWithOptions creates a new executor instance.
	NewInstanceWithOptions(
		contractCode []byte,
		options CompilationOptions) (Instance, error)

	// NewInstanceFromCompiledCodeWithOptions is used to restore an executor instance from cache.
	NewInstanceFromCompiledCodeWithOptions(
		compiledCode []byte,
		options CompilationOptions) (Instance, error)
}
