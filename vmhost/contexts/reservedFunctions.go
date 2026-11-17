package contexts

import (
	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/core/check"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// reservedFunctions holds the reserved function names
type reservedFunctions struct {
	epochsHandler           vmcommon.EnableEpochsHandler
	functionNames           vmcommon.FunctionNames
	functionActivationFlags map[string]core.EnableEpochFlag
	builtInFuncContainer    vmcommon.BuiltInFunctionContainer
}

// NewReservedFunctions creates a new reservedFunctions
func NewReservedFunctions(
	scAPINames vmcommon.FunctionNames,
	builtInFuncContainer vmcommon.BuiltInFunctionContainer,
	functionActivationFlags map[string]core.EnableEpochFlag,
	epochsHandler vmcommon.EnableEpochsHandler,
) *reservedFunctions {
	result := &reservedFunctions{
		functionNames:           make(vmcommon.FunctionNames),
		functionActivationFlags: functionActivationFlags,
		epochsHandler:           epochsHandler,
		builtInFuncContainer:    builtInFuncContainer,
	}

	for name, value := range scAPINames {
		result.functionNames[name] = value
	}

	var empty struct{}
	result.functionNames[vmhost.UpgradeFunctionName] = empty
	result.functionNames[vmhost.DeleteFunctionName] = empty

	return result
}

func (reservedFunctions *reservedFunctions) isFixRawHooksCopyGasLimitsEnabled() bool {
	return !check.IfNil(reservedFunctions.epochsHandler) &&
		reservedFunctions.epochsHandler.IsFlagEnabled(vmhost.FixRawHooksCopyGasLimitsFlag)
}

// IsReserved returns whether a function is reserved
func (reservedFunctions *reservedFunctions) IsReserved(functionName string) bool {
	function, err := reservedFunctions.builtInFuncContainer.Get(functionName)
	if err == nil && (function.IsActive() || reservedFunctions.isFixRawHooksCopyGasLimitsEnabled()) {
		return true
	}

	if _, ok := reservedFunctions.functionNames[functionName]; ok {
		barnardOpcodesEnabled := reservedFunctions.epochsHandler.IsFlagEnabled(vmhost.BarnardOpcodesFlag)

		if !barnardOpcodesEnabled {
			if flag, ok := reservedFunctions.functionActivationFlags[functionName]; ok {
				return reservedFunctions.epochsHandler.IsFlagEnabled(flag)
			}
		}

		return true
	}

	return false
}

// GetReserved gets the reserved functions as a slice of strings
func (reservedFunctions *reservedFunctions) GetReserved() []string {
	keys := make([]string, 0, len(reservedFunctions.functionNames))

	barnardOpcodesEnabled := reservedFunctions.epochsHandler.IsFlagEnabled(vmhost.BarnardOpcodesFlag)

	for key := range reservedFunctions.functionNames {
		if !barnardOpcodesEnabled {
			if flag, ok := reservedFunctions.functionActivationFlags[key]; ok {
				if !reservedFunctions.epochsHandler.IsFlagEnabled(flag) {
					continue
				}
			}
		}

		keys = append(keys, key)
	}

	protocolFuncNames := reservedFunctions.builtInFuncContainer.Keys()
	reserveInactive := reservedFunctions.isFixRawHooksCopyGasLimitsEnabled()
	for name := range protocolFuncNames {
		function, err := reservedFunctions.builtInFuncContainer.Get(name)
		if err != nil || (!function.IsActive() && !reserveInactive) {
			continue
		}

		keys = append(keys, name)
	}

	return keys
}
