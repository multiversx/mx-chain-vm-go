package hostCore

import (
	"context"
	"math"
	"runtime/debug"
	"sync"
	"time"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/marshal"
	logger "github.com/multiversx/mx-chain-logger-go"
	scenexec "github.com/multiversx/mx-chain-scenario-go/scenario/executor"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/parsers"
	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/crypto"
	"github.com/multiversx/mx-chain-vm-go/crypto/factory"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/multiversx/mx-chain-vm-go/vmhost/contexts"
	"github.com/multiversx/mx-chain-vm-go/vmhost/verifier"
	"github.com/multiversx/mx-chain-vm-go/vmhost/vmhooks"
	"github.com/multiversx/mx-chain-vm-go/wasmer2"
)

var log = logger.GetOrCreate("vm/host")
var logGasTrace = logger.GetOrCreate("gasTrace")

// MaximumRuntimeInstanceStackSize specifies the maximum number of allowed Wasmer
// instances on the InstanceStack of the RuntimeContext
var MaximumRuntimeInstanceStackSize = uint64(10)

var _ vmhost.VMHost = (*vmHost)(nil)
var _ scenexec.VMInterface = (*vmHost)(nil)

const minExecutionTimeout = time.Second
const internalVMErrors = "internalVMErrors"
const timeoutGracePeriod = 1 * time.Second

// allFlags must have all flags used by mx-chain-vm-go in the current version
var allFlags = []core.EnableEpochFlag{
	vmhost.CryptoOpcodesV2Flag,
	vmhost.MultiESDTNFTTransferAndExecuteByUserFlag,
	vmhost.UseGasBoundedShouldFailExecutionFlag,
	vmhost.CheckBuiltInCallOnTransferValueAndFailExecutionFlag,
	vmhost.ValidationOnGobDecodeFlag,
	vmhost.BarnardOpcodesFlag,
	vmhost.FixGetBalanceFlag,
	vmhost.AttributeExtraGasUsageFlag,
	vmhost.FixCorrectSmallIntAndGasLimitsFlag,
	vmhost.OutputRollbackOnDestContextFlag,
	vmhost.FixRawHooksCopyGasLimitsFlag,
	vmhost.OpcodeV1_1Flag,
	vmhost.DisallowStartFunctionFlag,
	vmhost.DisallowRefParamsFlag,
	vmhost.MeterLocalsPerFunctionFlag,
	vmhost.StackModelV1Flag,
}

// vmHost implements HostContext interface.
type vmHost struct {
	cryptoHook       crypto.VMCrypto
	mutExecution     sync.RWMutex
	closingInstance  bool
	executionTimeout time.Duration

	ethInput []byte

	blockchainContext   vmhost.BlockchainContext
	runtimeContext      vmhost.RuntimeContext
	asyncContext        vmhost.AsyncContext
	outputContext       vmhost.OutputContext
	meteringContext     vmhost.MeteringContext
	storageContext      vmhost.StorageContext
	managedTypesContext vmhost.ManagedTypesContext

	gasSchedule          config.GasScheduleMap
	instanceSettings     instanceSettings
	builtInFuncContainer vmcommon.BuiltInFunctionContainer
	esdtTransferParser   vmcommon.ESDTTransferParser
	callArgsParser       vmhost.CallArgsParser
	enableEpochsHandler  vmhost.EnableEpochsHandler
	activationEpochMap   map[uint32]struct{}

	transferLogIdentifiers    map[string]bool
	mapOpcodeAddressIsAllowed map[string]map[string]struct{}
	outputVerifier            verifier.OutputVerifier
}

// NewVMHost creates a new VM vmHost
func NewVMHost(
	blockChainHook vmcommon.BlockchainHook,
	hostParameters *vmhost.VMHostParameters,
) (vmhost.VMHost, error) {
	if check.IfNil(blockChainHook) {
		return nil, vmhost.ErrNilBlockChainHook
	}
	if hostParameters == nil {
		return nil, vmhost.ErrNilHostParameters
	}
	if check.IfNil(hostParameters.ESDTTransferParser) {
		return nil, vmhost.ErrNilESDTTransferParser
	}
	if check.IfNil(hostParameters.BuiltInFuncContainer) {
		return nil, vmhost.ErrNilBuiltInFunctionsContainer
	}
	if check.IfNil(hostParameters.EpochNotifier) {
		return nil, vmhost.ErrNilEpochNotifier
	}
	if check.IfNil(hostParameters.EnableEpochsHandler) {
		return nil, vmhost.ErrNilEnableEpochsHandler
	}
	err := core.CheckHandlerCompatibility(hostParameters.EnableEpochsHandler, allFlags)
	if err != nil {
		return nil, err
	}
	if check.IfNil(hostParameters.Hasher) {
		return nil, vmhost.ErrNilHasher
	}
	if hostParameters.VMType == nil {
		return nil, vmhost.ErrNilVMType
	}
	if hostParameters.MapOpcodeAddressIsAllowed == nil {
		return nil, vmhost.ErrNilMapOpcodeAddress
	}

	cryptoHook, err := factory.NewVMCrypto()
	if err != nil {
		return nil, err
	}

	host := &vmHost{
		cryptoHook:                cryptoHook,
		meteringContext:           nil,
		runtimeContext:            nil,
		asyncContext:              nil,
		blockchainContext:         nil,
		storageContext:            nil,
		managedTypesContext:       nil,
		gasSchedule:               hostParameters.GasSchedule,
		builtInFuncContainer:      hostParameters.BuiltInFuncContainer,
		esdtTransferParser:        hostParameters.ESDTTransferParser,
		callArgsParser:            parsers.NewCallArgsParser(),
		executionTimeout:          minExecutionTimeout,
		enableEpochsHandler:       hostParameters.EnableEpochsHandler,
		mapOpcodeAddressIsAllowed: hostParameters.MapOpcodeAddressIsAllowed,
	}
	newExecutionTimeout := time.Duration(hostParameters.TimeOutForSCExecutionInMilliseconds) * time.Millisecond
	if newExecutionTimeout > minExecutionTimeout {
		host.executionTimeout = newExecutionTimeout
	}

	host.blockchainContext, err = contexts.NewBlockchainContext(host, blockChainHook)
	if err != nil {
		return nil, err
	}

	vmExecutor, err := host.createExecutor(hostParameters)
	if err != nil {
		return nil, err
	}

	host.runtimeContext, err = contexts.NewRuntimeContext(
		host,
		hostParameters.VMType,
		host.builtInFuncContainer,
		vmExecutor,
		hostParameters.Hasher,
	)
	if err != nil {
		return nil, err
	}

	host.meteringContext, err = contexts.NewMeteringContext(host, hostParameters.GasSchedule, hostParameters.BlockGasLimit)
	if err != nil {
		return nil, err
	}

	host.outputContext, err = contexts.NewOutputContext(host)
	if err != nil {
		return nil, err
	}

	host.storageContext, err = contexts.NewStorageContext(
		host,
		blockChainHook,
		hostParameters.ProtectedKeyPrefix,
	)
	if err != nil {
		return nil, err
	}

	host.asyncContext, err = contexts.NewAsyncContext(host, host.callArgsParser, host.esdtTransferParser, &marshal.GogoProtoMarshalizer{})
	if err != nil {
		return nil, err
	}

	host.managedTypesContext, err = contexts.NewManagedTypesContext(host)
	if err != nil {
		return nil, err
	}

	host.runtimeContext.SetMaxInstanceStackSize(MaximumRuntimeInstanceStackSize)

	// Cached artifacts are keyed by code hash only. The executor records the instance config an
	// artifact was compiled under and refuses it under another one, but not the executor build
	// that produced it. The node already clears the cache on startup and before replacing a
	// host; this guards embedders that create a host over a blockchain hook whose cache was not
	// cleared.
	host.blockchainContext.ClearCompiledCodes()

	host.initContexts()
	hostParameters.EpochNotifier.RegisterNotifyHandler(host)

	host.transferLogIdentifiers = make(map[string]bool)
	host.transferLogIdentifiers["transferValueOnly"] = true
	host.transferLogIdentifiers["ESDTTransfer"] = true
	host.transferLogIdentifiers["ESDTNFTTransfer"] = true
	host.transferLogIdentifiers["MultiESDTNFTTransfer"] = true

	host.outputVerifier = verifier.NewVMOutputVerifier()

	return host, nil
}

// Creates a new executor instance. Should only be called once per VM host instantiation.
func (host *vmHost) createExecutor(hostParameters *vmhost.VMHostParameters) (executor.Executor, error) {
	vmHooks := vmhooks.NewVMHooksImpl(host)

	host.instanceSettings = host.getInstanceSettingsForCurrentEpoch()
	instanceConfig, err := makeInstanceConfig(host.instanceSettings, host.gasSchedule)
	if err != nil {
		return nil, err
	}

	var vmExecutorFactory executor.ExecutorAbstractFactory

	if hostParameters.OverrideVMExecutor != nil {
		vmExecutorFactory = hostParameters.OverrideVMExecutor
	} else {
		vmExecutorFactory = wasmer2.ExecutorFactory()
	}
	vmExecutorFactoryArgs := executor.ExecutorFactoryArgs{
		VMHooks:                  vmHooks,
		InstanceConfig:           instanceConfig,
		RkyvSerializationEnabled: true,
		WasmerSIGSEGVPassthrough: hostParameters.WasmerSIGSEGVPassthrough,
	}
	return vmExecutorFactory.CreateExecutor(vmExecutorFactoryArgs)
}

// GetVersion returns the VM version string
func (host *vmHost) GetVersion() string {
	return vmhost.VMVersion
}

// Crypto returns the VMCrypto instance of the host
func (host *vmHost) Crypto() crypto.VMCrypto {
	return host.cryptoHook
}

// Blockchain returns the BlockchainContext instance of the host
func (host *vmHost) Blockchain() vmhost.BlockchainContext {
	return host.blockchainContext
}

// Runtime returns the RuntimeContext instance of the host
func (host *vmHost) Runtime() vmhost.RuntimeContext {
	return host.runtimeContext
}

// Output returns the OutputContext instance of the host
func (host *vmHost) Output() vmhost.OutputContext {
	return host.outputContext
}

// Metering returns the MeteringContext instance of the host
func (host *vmHost) Metering() vmhost.MeteringContext {
	return host.meteringContext
}

// Async returns the AsyncContext instance of the host
func (host *vmHost) Async() vmhost.AsyncContext {
	return host.asyncContext
}

// Storage returns the StorageContext instance of the host
func (host *vmHost) Storage() vmhost.StorageContext {
	return host.storageContext
}

// EnableEpochsHandler returns the enableEpochsHandler instance of the host
func (host *vmHost) EnableEpochsHandler() vmhost.EnableEpochsHandler {
	return host.enableEpochsHandler
}

// ManagedTypes returns the ManagedTypeContext instance of the host
func (host *vmHost) ManagedTypes() vmhost.ManagedTypesContext {
	return host.managedTypesContext
}

// GetContexts returns the main contexts of the host
func (host *vmHost) GetContexts() (
	vmhost.ManagedTypesContext,
	vmhost.BlockchainContext,
	vmhost.MeteringContext,
	vmhost.OutputContext,
	vmhost.RuntimeContext,
	vmhost.AsyncContext,
	vmhost.StorageContext,
) {
	return host.managedTypesContext,
		host.blockchainContext,
		host.meteringContext,
		host.outputContext,
		host.runtimeContext,
		host.asyncContext,
		host.storageContext
}

// InitState resets the contexts of the host and reconfigures its flags
func (host *vmHost) InitState() {
	host.initContexts()
}

func (host *vmHost) close() {
	host.runtimeContext.ClearWarmInstanceCache()
}

// Close will close all underlying processes
func (host *vmHost) Close() error {
	host.mutExecution.Lock()
	host.close()
	host.closingInstance = true
	host.mutExecution.Unlock()

	return nil
}

// Reset is a function which closes the VM and resets the closingInstance variable
func (host *vmHost) Reset() {
	host.mutExecution.Lock()
	host.close()
	// keep closingInstance flag to false
	host.mutExecution.Unlock()
}

func (host *vmHost) initContexts() {
	host.ClearContextStateStack()
	host.managedTypesContext.InitState()
	host.outputContext.InitState()
	host.meteringContext.InitState()
	host.runtimeContext.InitState()
	host.asyncContext.InitState()
	host.storageContext.InitState()
	host.blockchainContext.InitState()
	host.ethInput = nil
}

// ClearContextStateStack cleans the state stacks of all the contexts of the host
func (host *vmHost) ClearContextStateStack() {
	host.managedTypesContext.ClearStateStack()
	host.outputContext.ClearStateStack()
	host.meteringContext.ClearStateStack()
	host.runtimeContext.ClearStateStack()
	host.asyncContext.ClearStateStack()
	host.storageContext.ClearStateStack()
	host.blockchainContext.ClearStateStack()
}

// instanceSettings are the parts of executor.InstanceConfig that are selected by enable epoch
// flags. The rest of the config, the opcode costs, comes from the gas schedule.
type instanceSettings struct {
	opcodeVersion          executor.OpcodeVersion
	disallowStartFunction  bool
	disallowRefParams      bool
	meterLocalsPerFunction bool
	stackModelVersion      executor.StackModelVersion
}

func (host *vmHost) getInstanceSettingsForCurrentEpoch() instanceSettings {
	return getInstanceSettings(host.enableEpochsHandler.IsFlagEnabled)
}

func (host *vmHost) getInstanceSettingsForEpoch(epoch uint32) instanceSettings {
	return getInstanceSettings(func(flag core.EnableEpochFlag) bool {
		return host.enableEpochsHandler.IsFlagEnabledInEpoch(flag, epoch)
	})
}

func getInstanceSettings(isFlagEnabled func(flag core.EnableEpochFlag) bool) instanceSettings {
	settings := instanceSettings{
		opcodeVersion:          executor.OpcodeVersionV1_0,
		disallowStartFunction:  isFlagEnabled(vmhost.DisallowStartFunctionFlag),
		disallowRefParams:      isFlagEnabled(vmhost.DisallowRefParamsFlag),
		meterLocalsPerFunction: isFlagEnabled(vmhost.MeterLocalsPerFunctionFlag),
	}
	if isFlagEnabled(vmhost.OpcodeV1_1Flag) {
		settings.opcodeVersion = executor.OpcodeVersionV1_1
	}
	if isFlagEnabled(vmhost.StackModelV1Flag) {
		settings.stackModelVersion = executor.StackModelV1_0
	}

	return settings
}

func makeInstanceConfig(
	settings instanceSettings,
	gasSchedule config.GasScheduleMap,
) (executor.InstanceConfig, error) {
	gasCostConfig, err := config.CreateGasConfig(gasSchedule)
	if err != nil {
		return executor.InstanceConfig{}, err
	}

	return executor.InstanceConfig{
		OpcodeVersion:          settings.opcodeVersion,
		OpcodeCost:             executor.NewOpcodeCost(gasCostConfig.WASMOpcodeCost),
		MeterLocalsPerFunction: settings.meterLocalsPerFunction,
		UnmeteredLocals:        gasCostConfig.WASMOpcodeCost.LocalsUnmetered,
		LocalAllocateCost:      gasCostConfig.WASMOpcodeCost.LocalAllocate,
		MaxMemoryGrow:          gasCostConfig.WASMOpcodeCost.MaxMemoryGrow,
		MaxMemoryGrowDelta:     gasCostConfig.WASMOpcodeCost.MaxMemoryGrowDelta,
		DisallowStartFunction:  settings.disallowStartFunction,
		DisallowRefParams:      settings.disallowRefParams,
		StackModelVersion:      settings.stackModelVersion,
	}, nil
}

// applyInstanceConfig pushes the instance config, built from the given flag-selected settings
// and gas schedule, to the executor, and the gas schedule to the metering context.
//
// Everything in the instance config is either baked into compiled code (the opcode costs, by
// the metering injected at compile time, and the opcode version, by the whitelist applied at
// compile time) or decides whether an instance may exist at all (the start function policy).
// Changing any of it makes every instance created so far stale, so both caches holding such
// instances - the warm instances and the precompiled code - are discarded here, before any
// subsequent instantiation can pick a stale one up. That is why all of it is applied together,
// by this single function, rather than by separate paths that would have to be kept in agreement.
//
// Must be called under host.mutExecution.
func (host *vmHost) applyInstanceConfig(
	settings instanceSettings,
	gasSchedule config.GasScheduleMap,
) error {
	instanceConfig, err := makeInstanceConfig(settings, gasSchedule)
	if err != nil {
		return err
	}

	err = host.runtimeContext.GetVMExecutor().SetInstanceConfig(instanceConfig)
	if err != nil {
		return err
	}

	host.gasSchedule = gasSchedule
	host.instanceSettings = settings

	host.meteringContext.SetGasSchedule(gasSchedule)

	host.runtimeContext.ClearWarmInstanceCache()
	host.blockchainContext.ClearCompiledCodes()

	return nil
}

// reconfigureInstanceSettings re-applies the instance config whenever the flag-selected
// settings of the given epoch differ from the ones the executor was configured with. The
// executor only samples them when the host creates it, so a host that outlives the activation
// epoch of one of these flags would otherwise keep running with the old settings.
func (host *vmHost) reconfigureInstanceSettings(epoch uint32) {
	host.mutExecution.Lock()
	defer host.mutExecution.Unlock()

	settings := host.getInstanceSettingsForEpoch(epoch)
	if settings == host.instanceSettings {
		return
	}

	err := host.applyInstanceConfig(settings, host.gasSchedule)
	if err != nil {
		log.Error("cannot apply new instance settings", "err", err)
	}
}

// GasScheduleChange applies a new gas schedule to the host
func (host *vmHost) GasScheduleChange(newGasSchedule config.GasScheduleMap) {
	host.mutExecution.Lock()
	defer host.mutExecution.Unlock()

	err := host.applyInstanceConfig(host.getInstanceSettingsForCurrentEpoch(), newGasSchedule)
	if err != nil {
		log.Error("cannot apply new gas config", "err", err)
	}
}

// GetGasScheduleMap returns the currently stored gas schedule
func (host *vmHost) GetGasScheduleMap() config.GasScheduleMap {
	return host.gasSchedule
}

// GetGasTrace returns the curent gas trace, used in scenario tests
func (host *vmHost) GetGasTrace() map[string]map[string][]uint64 {
	return host.meteringContext.GetGasTrace()
}

// SetGasTracing configures the gas tracing flag, used in scenario tests
func (host *vmHost) SetGasTracing(enableGasTracing bool) {
	host.meteringContext.SetGasTracing(enableGasTracing)
}

// RunSmartContractCreate executes the deployment of a new contract
func (host *vmHost) RunSmartContractCreate(input *vmcommon.ContractCreateInput) (vmOutput *vmcommon.VMOutput, err error) {
	err = validateVMInput(&input.VMInput)
	if err != nil {
		return nil, err
	}

	host.mutExecution.RLock()
	defer host.mutExecution.RUnlock()

	if host.closingInstance {
		return nil, vmhost.ErrVMIsClosing
	}

	host.setGasTracerEnabledIfLogIsTrace()
	ctx, cancel := context.WithTimeout(context.Background(), host.executionTimeout)
	defer cancel()

	log.Trace("RunSmartContractCreate begin",
		"len(code)", len(input.ContractCode),
		"metadata", input.ContractCodeMetadata,
		"gasProvided", input.GasProvided,
		"gasLocked", input.GasLocked)

	done := make(chan struct{})
	var localOutput *vmcommon.VMOutput
	var localErr error
	go func() {
		defer func() {
			r := recover()
			if r != nil {
				log.Error("VM execution panicked", "error", r, "stack", "\n"+string(debug.Stack()))
				localErr = vmhost.ErrExecutionPanicked
				if ctx.Err() == nil {
					host.Runtime().CleanInstance()
				}
			} else if ctx.Err() == nil {
				host.Runtime().EndExecution()
			}

			close(done)
		}()

		host.InitState()
		localOutput = host.doRunSmartContractCreate(input)
		if ctx.Err() != nil {
			return
		}
		host.CompleteLogEntriesWithCallType(localOutput, vmhost.DeploySmartContractString)

		logsFromErrors := host.createLogEntryFromErrors(input.CallerAddr, input.CallerAddr, "_init")
		if logsFromErrors != nil {
			localOutput.Logs = append(localOutput.Logs, logsFromErrors)
		}

		vInput := host.createVerificationInputForCreate(input)
		errVerify := host.outputVerifier.Verify(vInput, localOutput)
		if errVerify != nil {
			log.Debug("exit boundary VM output verification failed", "error", errVerify)
			localOutput = host.Output().CreateVMOutputInCaseOfError(errVerify)
			localErr = errVerify
		}

		log.Trace("RunSmartContractCreate end",
			"returnCode", localOutput.ReturnCode,
			"returnMessage", localOutput.ReturnMessage,
			"gasRemaining", localOutput.GasRemaining)
		host.logFromGasTracer("init")
	}()

	select {
	case <-done:
		return localOutput, localErr
	case <-ctx.Done():
		host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointExecutionFailed)
		select {
		case <-done:
			host.Runtime().CleanInstance()
		case <-time.After(timeoutGracePeriod):
			log.Warn("VM create execution timed out and failed to stop within grace period; waiting for instance to finish",
				"caller", input.CallerAddr)
			<-done
			host.Runtime().CleanInstance()
		}
		host.Runtime().FailExecution(vmhost.ErrExecutionFailedWithTimeout)
		vmOutput = host.Output().CreateVMOutputInCaseOfError(vmhost.ErrExecutionFailedWithTimeout)
		err = vmhost.ErrExecutionFailedWithTimeout
	}

	return
}

// RunSmartContractCall executes the call of an existing contract
func (host *vmHost) RunSmartContractCall(input *vmcommon.ContractCallInput) (vmOutput *vmcommon.VMOutput, err error) {
	err = validateVMInput(&input.VMInput)
	if err != nil {
		return nil, err
	}

	host.mutExecution.RLock()
	defer host.mutExecution.RUnlock()

	if host.closingInstance {
		return nil, vmhost.ErrVMIsClosing
	}

	host.setGasTracerEnabledIfLogIsTrace()
	ctx, cancel := context.WithTimeout(context.Background(), host.executionTimeout)
	defer cancel()

	log.Trace("RunSmartContractCall begin",
		"function", input.Function,
		"gasProvided", input.GasProvided,
		"gasLocked", input.GasLocked)

	done := make(chan struct{})
	var localOutput *vmcommon.VMOutput
	var localErr error
	go func() {
		defer func() {
			r := recover()
			if r != nil {
				log.Error("VM execution panicked", "error", r, "stack", "\n"+string(debug.Stack()))
				localErr = vmhost.ErrExecutionPanicked
				if ctx.Err() == nil {
					host.Runtime().CleanInstance()
				}
			} else if ctx.Err() == nil {
				host.Runtime().EndExecution()
			}

			close(done)
		}()

		host.InitState()
		switch input.Function {
		case vmhost.UpgradeFunctionName:
			localOutput = host.doRunSmartContractUpgrade(input)
		case vmhost.DeleteFunctionName:
			localOutput = host.doRunSmartContractDelete(input)
		default:
			localOutput = host.doRunSmartContractCall(input)
		}
		if ctx.Err() != nil {
			return
		}

		logsFromErrors := host.createLogEntryFromErrors(input.CallerAddr, input.RecipientAddr, input.Function)
		if logsFromErrors != nil {
			localOutput.Logs = append(localOutput.Logs, logsFromErrors)
		}

		vInput := host.createVerificationInputForCall(input)
		errVerify := host.outputVerifier.Verify(vInput, localOutput)
		if errVerify != nil {
			log.Debug("exit boundary VM output verification failed", "error", errVerify)
			localOutput = host.Output().CreateVMOutputInCaseOfError(errVerify)
			localErr = errVerify
		}

		log.Trace("RunSmartContractCall end",
			"function", input.Function,
			"returnCode", localOutput.ReturnCode,
			"returnMessage", localOutput.ReturnMessage,
			"gasRemaining", localOutput.GasRemaining)
		host.logFromGasTracer(input.Function)
	}()

	select {
	case <-done:
		// Normal termination.
		return localOutput, localErr
	case <-ctx.Done():
		// Terminated due to timeout. The VM sets the `ExecutionFailed` breakpoint
		// in Wasmer. Also, the VM must wait for Wasmer to reach the end of a WASM
		// basic block in order to close the WASM instance cleanly. This is done by
		// reading the `done` channel with a grace period, awaiting the call to `close(done)`
		// from above. If the execution does not stop within the grace period, the instance
		// is abandoned without destroying C memory to prevent crashes.
		host.Runtime().SetRuntimeBreakpointValue(vmhost.BreakpointExecutionFailed)
		select {
		case <-done:
			host.Runtime().CleanInstance()
		case <-time.After(timeoutGracePeriod):
			log.Warn("VM call execution timed out and failed to stop within grace period; waiting for instance to finish",
				"caller", input.CallerAddr,
				"recipient", input.RecipientAddr,
				"function", input.Function)
			<-done
			host.Runtime().CleanInstance()
		}
		host.Runtime().FailExecution(vmhost.ErrExecutionFailedWithTimeout)
		vmOutput = host.Output().CreateVMOutputInCaseOfError(vmhost.ErrExecutionFailedWithTimeout)
		err = vmhost.ErrExecutionFailedWithTimeout
	}

	return
}

func (host *vmHost) createLogEntryFromErrors(sndAddress, rcvAddress []byte, function string) *vmcommon.LogEntry {
	formattedErrors := host.runtimeContext.GetAllErrors()
	if formattedErrors == nil {
		return nil
	}

	logFromError := &vmcommon.LogEntry{
		Identifier: []byte(internalVMErrors),
		Address:    sndAddress,
		Topics:     [][]byte{rcvAddress, []byte(function)},
		Data:       [][]byte{[]byte(formattedErrors.Error())},
	}

	return logFromError
}

// AreInSameShard returns true if the provided addresses are part of the same shard
func (host *vmHost) AreInSameShard(leftAddress []byte, rightAddress []byte) bool {
	blockchain := host.Blockchain()
	leftShard := blockchain.GetShardOfAddress(leftAddress)
	rightShard := blockchain.GetShardOfAddress(rightAddress)

	return leftShard == rightShard
}

// IsAllowedToExecute returns true if the special opcode is allowed to be run by the address
func (host *vmHost) IsAllowedToExecute(opcode string) bool {
	mapAddresses, ok := host.mapOpcodeAddressIsAllowed[opcode]
	if !ok {
		return false
	}

	_, ok = mapAddresses[string(host.Runtime().GetContextAddress())]
	return ok
}

// IsInterfaceNil returns true if there is no value under the interface
func (host *vmHost) IsInterfaceNil() bool {
	return host == nil
}

// SetRuntimeContext sets the runtimeContext for this host, used in tests
func (host *vmHost) SetRuntimeContext(runtime vmhost.RuntimeContext) {
	host.runtimeContext = runtime
}

// GetRuntimeErrors obtains the cumultated error object after running the SC
func (host *vmHost) GetRuntimeErrors() error {
	if host.runtimeContext != nil {
		return host.runtimeContext.GetAllErrors()
	}
	return nil
}

// SetBuiltInFunctionsContainer sets the built in function container - only for testing
func (host *vmHost) SetBuiltInFunctionsContainer(builtInFuncs vmcommon.BuiltInFunctionContainer) {
	if check.IfNil(builtInFuncs) {
		return
	}
	host.builtInFuncContainer = builtInFuncs
}

// EpochConfirmed is called whenever a new epoch is confirmed
func (host *vmHost) EpochConfirmed(epoch uint32, _ uint64) {
	// the executor samples the flag-selected instance settings when the host creates it, so a
	// host that outlives the activation epoch of one of those flags must be told about it
	host.reconfigureInstanceSettings(epoch)

	_, ok := host.activationEpochMap[epoch]
	if ok {
		host.Runtime().ClearWarmInstanceCache()
		host.Blockchain().ClearCompiledCodes()
	}
}

func validateVMInput(vmInput *vmcommon.VMInput) error {
	if vmInput.GasProvided > math.MaxInt64 {
		return vmhost.ErrInvalidGasProvided
	}

	return nil
}

func (host *vmHost) setGasTracerEnabledIfLogIsTrace() {
	host.Metering().SetGasTracing(false)
	if logGasTrace.GetLevel() == logger.LogTrace {
		host.Metering().SetGasTracing(true)
	}
}

func (host *vmHost) logFromGasTracer(functionName string) {
	if logGasTrace.GetLevel() == logger.LogTrace {
		scGasTrace := host.meteringContext.GetGasTrace()
		totalGasUsedByAPIs := 0
		for scAddress, gasTrace := range scGasTrace {
			logGasTrace.Trace("Gas Trace for", "SC Address", scAddress, "function", functionName)
			for apiName, value := range gasTrace {
				totalGasUsed := uint64(0)
				for _, usedGas := range value {
					totalGasUsed += usedGas
				}
				logGasTrace.Trace("Gas Trace for", "apiName", apiName, "totalGasUsed", totalGasUsed, "numberOfCalls", len(value))
				totalGasUsedByAPIs += int(totalGasUsed)
			}
			logGasTrace.Trace("Gas Trace for", "TotalGasUsedByAPIs", totalGasUsedByAPIs)
		}
	}
}

// CompleteLogEntriesWithCallType sets the call type on a log entry if it's not already filled
func (host *vmHost) CompleteLogEntriesWithCallType(vmOutput *vmcommon.VMOutput, callType string) {
	for _, logEntry := range vmOutput.Logs {
		_, containsId := host.transferLogIdentifiers[string(logEntry.Identifier)]
		if !containsId {
			continue
		}
		if len(logEntry.Data) == 0 {
			logEntry.Data = [][]byte{[]byte(callType)}
		} else if len(logEntry.Data[0]) == 0 {
			logEntry.Data[0] = []byte(callType)
		}
	}
}

// SetOutputVerifier sets the exit boundary verifier for the host
func (host *vmHost) SetOutputVerifier(v verifier.OutputVerifier) {
	host.outputVerifier = v
}

func (host *vmHost) createVerificationInputForCall(input *vmcommon.ContractCallInput) *verifier.VerificationInput {
	isReadOnly := host.Runtime().ReadOnly()
	vInput := verifier.NewVerificationInputFromCall(input, isReadOnly)
	if len(input.CallerAddr) != verifier.AddressLen || len(input.RecipientAddr) != verifier.AddressLen {
		vInput.AllowCustomAddressLength = true
	}
	vInput.FixRawHooksCopyGasLimits = host.Runtime().FixRawHooksCopyGasLimits()
	return vInput
}

func (host *vmHost) createVerificationInputForCreate(input *vmcommon.ContractCreateInput) *verifier.VerificationInput {
	vInput := verifier.NewVerificationInputFromCreate(input)
	if len(input.CallerAddr) != verifier.AddressLen {
		vInput.AllowCustomAddressLength = true
	}
	vInput.FixRawHooksCopyGasLimits = host.Runtime().FixRawHooksCopyGasLimits()
	return vInput
}
