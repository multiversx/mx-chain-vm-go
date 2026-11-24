package contexts

import (
	"fmt"

	"github.com/multiversx/mx-chain-core-go/core"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

var reservedFunctionsActivationFlag = map[string]core.EnableEpochFlag{
	"mbufferToSmallIntUnsigned":                    vmhost.BarnardOpcodesFlag,
	"mbufferToSmallIntSigned":                      vmhost.BarnardOpcodesFlag,
	"mbufferFromSmallIntUnsigned":                  vmhost.BarnardOpcodesFlag,
	"mbufferFromSmallIntSigned":                    vmhost.BarnardOpcodesFlag,
	"getBlockRoundTimeMs":                          vmhost.BarnardOpcodesFlag,
	"epochStartBlockTimeStamp":                     vmhost.BarnardOpcodesFlag,
	"epochStartBlockNonce":                         vmhost.BarnardOpcodesFlag,
	"epochStartBlockRound":                         vmhost.BarnardOpcodesFlag,
	"managedGetAllTransfersCallValue":              vmhost.BarnardOpcodesFlag,
	"managedExecuteOnDestContextWithErrorReturn":   vmhost.BarnardOpcodesFlag,
	"managedMultiTransferESDTNFTExecuteWithReturn": vmhost.BarnardOpcodesFlag,
	"managedGetCodeHash":                           vmhost.BarnardOpcodesFlag,
	"managedGetESDTTokenType":                      vmhost.BarnardOpcodesFlag,
}

// wasmValidator is a validator for WASM SmartContracts
type wasmValidator struct {
	reserved *reservedFunctions
}

// newWASMValidator creates a new WASMValidator
func newWASMValidator(
	scAPINames vmcommon.FunctionNames,
	builtInFuncContainer vmcommon.BuiltInFunctionContainer,
	enableEpochsHandler vmcommon.EnableEpochsHandler,
) *wasmValidator {
	return &wasmValidator{
		reserved: NewReservedFunctions(scAPINames, builtInFuncContainer, reservedFunctionsActivationFlag, enableEpochsHandler),
	}
}

// verifyFunctions checks the exported function names against the reserved names, then the arity of
// the functions.
//
// The format of the names (length, characters, first character) is checked by the executor when it
// creates the instance, so every name seen here has a valid format, and the list of names is
// complete: it cannot contain a NUL or a '|', which is what broke the list from the C API before.
func (validator *wasmValidator) verifyFunctions(instance executor.Instance) error {
	functionNames := instance.GetFunctionNames()
	// nil: the executor could not give the names.
	// empty: the contract exports no functions, which has always made it invalid (the names used to
	// come as [""], and the empty name failed the format check).
	if len(functionNames) == 0 {
		return vmhost.ErrContractInvalid
	}

	for _, functionName := range functionNames {
		err := validator.verifyNotReserved(functionName)
		if err != nil {
			return err
		}
	}

	return instance.ValidateFunctionArities()
}

var protectedFunctions = map[string]bool{
	core.InternalVMErrorsOperation:  true,
	vmhost.TransferValueOnlyString:  true,
	core.WriteLogIdentifier:         true,
	core.SignalErrorOperation:       true,
	core.CompletedTxEventIdentifier: true,
}

var protectedFunctionsV2 = map[string]bool{
	core.SCDeployIdentifier:  true,
	core.SCUpgradeIdentifier: true,
}

func isProtectedFunctionName(functionName string, fixRawHooksCopyGasLimits bool) bool {
	if protectedFunctions[functionName] {
		return true
	}
	return fixRawHooksCopyGasLimits && protectedFunctionsV2[functionName]
}

func (validator *wasmValidator) verifyProtectedFunctions(instance executor.Instance) error {
	functionNames := instance.GetFunctionNames()
	if functionNames == nil {
		return vmhost.ErrContractInvalid
	}

	fixLimits := validator.reserved != nil && validator.reserved.isFixRawHooksCopyGasLimitsEnabled()
	for _, functionName := range functionNames {
		if isProtectedFunctionName(functionName, fixLimits) {
			return vmhost.ErrContractInvalid
		}
	}

	return nil
}

// verifyValidFunctionName checks the format of a name that comes from outside the contract
// exports (such as a callback name), and that it is not reserved.
func (validator *wasmValidator) verifyValidFunctionName(functionName string) error {
	err := verifyCallFunction(functionName)
	if err != nil {
		return err
	}

	return validator.verifyNotReserved(functionName)
}

func (validator *wasmValidator) verifyNotReserved(functionName string) error {
	errInvalidName := fmt.Errorf("%w: %x", vmhost.ErrInvalidFunctionName, functionName)
	if validator.reserved.IsReserved(functionName) {
		return errInvalidName
	}

	return nil
}

// verifyCallFunction checks the format of a function name given by the caller (or the contract, for
// callbacks). The exports of a contract are checked by the executor, with the same rules.
func verifyCallFunction(functionName string) error {
	const maxLengthOfFunctionName = 256

	errInvalidName := fmt.Errorf("%w: %s", vmhost.ErrInvalidFunctionName, functionName)

	if len(functionName) == 0 {
		return errInvalidName
	}
	if len(functionName) >= maxLengthOfFunctionName {
		return errInvalidName
	}
	if isFirstCharacterNumeric(functionName) {
		return errInvalidName
	}
	if !validCharactersOnly(functionName) {
		return errInvalidName
	}

	return nil
}

func validCharactersOnly(input string) bool {
	for i := 0; i < len(input); i++ {
		b := input[i]
		isAlphaNum := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
		if !isAlphaNum {
			return false
		}
	}

	return true
}

func isFirstCharacterNumeric(name string) bool {
	return name[0] >= '0' && name[0] <= '9'
}
