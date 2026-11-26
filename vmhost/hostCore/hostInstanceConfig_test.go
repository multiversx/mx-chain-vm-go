package hostCore

import (
	"errors"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	"github.com/multiversx/mx-chain-vm-go/config"
	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/stretchr/testify/require"
)

type instanceConfigExecutorStub struct {
	executor.Executor
	setInstanceConfigErr error
	config               executor.InstanceConfig
	calls                int
}

func (e *instanceConfigExecutorStub) SetInstanceConfig(instanceConfig executor.InstanceConfig) error {
	e.calls++
	if e.setInstanceConfigErr != nil {
		return e.setInstanceConfigErr
	}
	e.config = instanceConfig
	return nil
}

type instanceConfigRuntimeStub struct {
	vmhost.RuntimeContext
	exec          executor.Executor
	warmCacheWipe int
}

func (r *instanceConfigRuntimeStub) GetVMExecutor() executor.Executor { return r.exec }
func (r *instanceConfigRuntimeStub) ClearWarmInstanceCache()          { r.warmCacheWipe++ }

type instanceConfigMeteringStub struct {
	vmhost.MeteringContext
	schedule config.GasScheduleMap
}

func (m *instanceConfigMeteringStub) SetGasSchedule(schedule config.GasScheduleMap) {
	m.schedule = schedule
}

type instanceConfigBlockchainStub struct {
	vmhost.BlockchainContext
	codesCleared int
}

func (b *instanceConfigBlockchainStub) ClearCompiledCodes() { b.codesCleared++ }

// instanceConfigFlags holds the state of the flags that select the instance config. The current epoch
// view (IsFlagEnabled) and the per-epoch view (IsFlagEnabledInEpoch) are kept separate, to
// check which one each code path consults.
type instanceConfigFlags struct {
	current map[core.EnableEpochFlag]bool
	inEpoch map[core.EnableEpochFlag]bool
}

func newInstanceConfigFlags() *instanceConfigFlags {
	return &instanceConfigFlags{
		current: map[core.EnableEpochFlag]bool{},
		inEpoch: map[core.EnableEpochFlag]bool{},
	}
}

// set changes a flag in both views, as when the enable epochs handler is up to date.
func (f *instanceConfigFlags) set(flag core.EnableEpochFlag, enabled bool) {
	f.current[flag] = enabled
	f.inEpoch[flag] = enabled
}

func newInstanceConfigTestHost(flags *instanceConfigFlags) (*vmHost, *instanceConfigExecutorStub, *instanceConfigRuntimeStub, *instanceConfigMeteringStub, *instanceConfigBlockchainStub) {
	exec := &instanceConfigExecutorStub{}
	runtime := &instanceConfigRuntimeStub{exec: exec}
	metering := &instanceConfigMeteringStub{}
	blockchain := &instanceConfigBlockchainStub{}
	host := &vmHost{
		runtimeContext:    runtime,
		meteringContext:   metering,
		blockchainContext: blockchain,
		enableEpochsHandler: &worldmock.EnableEpochsHandlerStub{
			IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
				return flags.current[flag]
			},
			IsFlagEnabledInEpochCalled: func(flag core.EnableEpochFlag, _ uint32) bool {
				return flags.inEpoch[flag]
			},
		},
		activationEpochMap: map[uint32]struct{}{},
	}
	return host, exec, runtime, metering, blockchain
}

func TestVMHost_IsVMHardeningV1Enabled(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, _, _, _, _ := newInstanceConfigTestHost(flags)

	require.False(t, host.isVMHardeningV1Enabled())

	flags.set(vmhost.VMHardeningV1Flag, true)
	require.True(t, host.isVMHardeningV1Enabled())

	flags.set(vmhost.VMHardeningV1Flag, false)
	require.False(t, host.isVMHardeningV1Enabled())
}

func TestVMHost_ApplyInstanceConfig(t *testing.T) {
	t.Run("success clears caches", func(t *testing.T) {
		host, exec, runtime, metering, blockchain := newInstanceConfigTestHost(newInstanceConfigFlags())
		schedule := config.MakeGasMapForTests()

		err := host.applyInstanceConfig(true, schedule)
		require.Nil(t, err)
		require.Equal(t, executor.OpcodeVersionV1_1, exec.config.OpcodeVersion)
		require.True(t, exec.config.DisallowStartFunction)
		require.True(t, exec.config.DisallowRefParams)
		require.True(t, exec.config.DisallowV128Declarations)
		require.True(t, exec.config.DisallowFloatDeclarations)
		require.True(t, exec.config.DisallowTextFormat)
		require.True(t, exec.config.MeterLocalsPerFunction)
		require.True(t, exec.config.CentralizedErrors)
		require.Equal(t, executor.StackModelV1_0, exec.config.StackModelVersion)
		require.NotNil(t, exec.config.OpcodeCost)
		require.True(t, host.vmHardeningV1)
		require.Equal(t, schedule, host.gasSchedule)
		require.Equal(t, schedule, metering.schedule)
		require.Equal(t, 1, runtime.warmCacheWipe)
		require.Equal(t, 1, blockchain.codesCleared)
	})
	t.Run("invalid gas schedule", func(t *testing.T) {
		host, exec, runtime, _, blockchain := newInstanceConfigTestHost(newInstanceConfigFlags())

		err := host.applyInstanceConfig(true, config.GasScheduleMap{})
		require.NotNil(t, err)
		require.Equal(t, 0, exec.calls)
		require.Equal(t, 0, runtime.warmCacheWipe)
		require.Equal(t, 0, blockchain.codesCleared)
	})
	t.Run("executor error leaves state untouched", func(t *testing.T) {
		host, exec, runtime, metering, blockchain := newInstanceConfigTestHost(newInstanceConfigFlags())
		exec.setInstanceConfigErr = errors.New("set instance config failed")

		err := host.applyInstanceConfig(true, config.MakeGasMapForTests())
		require.Equal(t, exec.setInstanceConfigErr, err)
		require.False(t, host.vmHardeningV1)
		require.Nil(t, host.gasSchedule)
		require.Nil(t, metering.schedule)
		require.Equal(t, 0, runtime.warmCacheWipe)
		require.Equal(t, 0, blockchain.codesCleared)
	})
}

func TestVMHost_ReconfigureInstanceConfig(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, exec, runtime, _, blockchain := newInstanceConfigTestHost(flags)
	host.gasSchedule = config.MakeGasMapForTests()

	// unchanged flag: nothing happens
	host.reconfigureInstanceConfig(1)
	require.Equal(t, 0, exec.calls)

	// flag flips: executor reconfigured and caches wiped
	flags.set(vmhost.VMHardeningV1Flag, true)
	host.reconfigureInstanceConfig(2)
	require.Equal(t, 1, exec.calls)
	require.True(t, host.vmHardeningV1)
	require.Equal(t, 1, runtime.warmCacheWipe)
	require.Equal(t, 1, blockchain.codesCleared)

	// executor failure is only logged, the old config is kept
	flags.set(vmhost.VMHardeningV1Flag, false)
	exec.setInstanceConfigErr = errors.New("boom")
	host.reconfigureInstanceConfig(3)
	require.True(t, host.vmHardeningV1)
}

// EpochConfirmed must decide on the epoch it is notified about, not on the enable epochs
// handler's current epoch: the handler is a subscriber of the same notifier, so whether it has
// already moved to the new epoch depends on the order in which the subscribers were registered.
func TestVMHost_EpochConfirmedUsesTheConfirmedEpoch(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, exec, _, _, _ := newInstanceConfigTestHost(flags)
	host.gasSchedule = config.MakeGasMapForTests()

	// the confirmed epoch activates the flag, the handler's current epoch does not yet
	flags.inEpoch[vmhost.VMHardeningV1Flag] = true

	host.EpochConfirmed(5, 0)
	require.Equal(t, 1, exec.calls)
	require.Equal(t, executor.OpcodeVersionV1_1, exec.config.OpcodeVersion)
	require.True(t, exec.config.DisallowStartFunction)
	require.True(t, exec.config.DisallowRefParams)
	require.True(t, exec.config.DisallowV128Declarations)
	require.True(t, exec.config.DisallowFloatDeclarations)
	require.True(t, exec.config.DisallowTextFormat)
	require.True(t, exec.config.MeterLocalsPerFunction)
	require.True(t, exec.config.CentralizedErrors)
	require.Equal(t, executor.StackModelV1_0, exec.config.StackModelVersion)
}

func TestVMHost_GasScheduleChange(t *testing.T) {
	flags := newInstanceConfigFlags()
	flags.set(vmhost.VMHardeningV1Flag, true)
	host, exec, _, metering, _ := newInstanceConfigTestHost(flags)
	host.vmHardeningV1 = true
	schedule := config.MakeGasMapForTests()

	// a gas schedule change keeps the flag-selected config
	host.GasScheduleChange(schedule)
	require.Equal(t, executor.OpcodeVersionV1_1, exec.config.OpcodeVersion)
	require.True(t, exec.config.DisallowStartFunction)
	require.Equal(t, schedule, metering.schedule)

	// error path is only logged
	exec.setInstanceConfigErr = errors.New("boom")
	host.GasScheduleChange(schedule)
	require.Equal(t, 2, exec.calls)
}

// GasScheduleChange must keep the flag state the executor is configured with, not read the
// enable epochs handler's current epoch: at an epoch change, the handler may already be in the
// new epoch while EpochConfirmed has not yet reached the host, depending on the order in which
// the subscribers were registered. Only EpochConfirmed changes the flag state.
func TestVMHost_GasScheduleChangeKeepsTheConfiguredFlagState(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, exec, _, _, _ := newInstanceConfigTestHost(flags)
	schedule := config.MakeGasMapForTests()

	// the handler is already in the activation epoch, the host has not been told yet
	flags.set(vmhost.VMHardeningV1Flag, true)
	host.GasScheduleChange(schedule)
	require.False(t, host.vmHardeningV1)
	require.Equal(t, executor.OpcodeVersionV1_0, exec.config.OpcodeVersion)
	require.Equal(t, executor.StackModelUnconstrained, exec.config.StackModelVersion)

	// the epoch is confirmed: now the flag state changes
	host.EpochConfirmed(5, 0)
	require.True(t, host.vmHardeningV1)
	require.Equal(t, executor.OpcodeVersionV1_1, exec.config.OpcodeVersion)
	require.Equal(t, executor.StackModelV1_0, exec.config.StackModelVersion)

	// and later gas schedule changes keep it, whatever the handler's current view says
	flags.current[vmhost.VMHardeningV1Flag] = false
	host.GasScheduleChange(schedule)
	require.True(t, host.vmHardeningV1)
	require.Equal(t, executor.OpcodeVersionV1_1, exec.config.OpcodeVersion)
	require.Equal(t, 3, exec.calls)
}

// Every executor rule of VMHardeningV1Flag is off without it (the legacy behaviour, e.g. text
// contracts are assembled and accepted, no stack tracking) and on with it.
func TestMakeInstanceConfig_VMHardeningV1(t *testing.T) {
	for _, hardening := range []bool{false, true} {
		instanceConfig, err := makeInstanceConfig(hardening, config.MakeGasMapForTests())
		require.Nil(t, err)
		expectedOpcodeVersion := executor.OpcodeVersionV1_0
		expectedStackModelVersion := executor.StackModelUnconstrained
		if hardening {
			expectedOpcodeVersion = executor.OpcodeVersionV1_1
			expectedStackModelVersion = executor.StackModelV1_0
		}
		require.Equal(t, expectedOpcodeVersion, instanceConfig.OpcodeVersion)
		require.Equal(t, expectedStackModelVersion, instanceConfig.StackModelVersion)
		require.Equal(t, hardening, instanceConfig.DisallowStartFunction)
		require.Equal(t, hardening, instanceConfig.DisallowRefParams)
		require.Equal(t, hardening, instanceConfig.DisallowV128Declarations)
		require.Equal(t, hardening, instanceConfig.DisallowFloatDeclarations)
		require.Equal(t, hardening, instanceConfig.DisallowTextFormat)
		require.Equal(t, hardening, instanceConfig.MeterLocalsPerFunction)
		require.Equal(t, hardening, instanceConfig.CentralizedErrors)
		require.Equal(t, hardening, instanceConfig.DisallowNonFunctionImports)
	}
}
