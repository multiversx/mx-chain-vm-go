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

// instanceConfigFlags holds the state of the two instance settings flags. The current epoch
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

func TestVMHost_GetInstanceSettingsForCurrentEpoch(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, _, _, _, _ := newInstanceConfigTestHost(flags)

	require.Equal(t, instanceSettings{opcodeVersion: executor.OpcodeVersionV1_0}, host.getInstanceSettingsForCurrentEpoch())

	flags.set(vmhost.OpcodeV1_1Flag, true)
	require.Equal(t, instanceSettings{opcodeVersion: executor.OpcodeVersionV1_1}, host.getInstanceSettingsForCurrentEpoch())

	flags.set(vmhost.DisallowStartFunctionFlag, true)
	require.Equal(t, instanceSettings{
		opcodeVersion:         executor.OpcodeVersionV1_1,
		disallowStartFunction: true,
	}, host.getInstanceSettingsForCurrentEpoch())

	flags.set(vmhost.OpcodeV1_1Flag, false)
	require.Equal(t, instanceSettings{
		opcodeVersion:         executor.OpcodeVersionV1_0,
		disallowStartFunction: true,
	}, host.getInstanceSettingsForCurrentEpoch())

	flags.set(vmhost.DisallowRefParamsFlag, true)
	require.Equal(t, instanceSettings{
		opcodeVersion:         executor.OpcodeVersionV1_0,
		disallowStartFunction: true,
		disallowRefParams:     true,
	}, host.getInstanceSettingsForCurrentEpoch())

	flags.set(vmhost.DisallowV128Flag, true)
	require.Equal(t, instanceSettings{
		opcodeVersion:         executor.OpcodeVersionV1_0,
		disallowStartFunction: true,
		disallowRefParams:     true,
		disallowV128:          true,
	}, host.getInstanceSettingsForCurrentEpoch())

	flags.set(vmhost.StackModelV1Flag, true)
	require.Equal(t, instanceSettings{
		opcodeVersion:         executor.OpcodeVersionV1_0,
		disallowStartFunction: true,
		disallowRefParams:     true,
		disallowV128:          true,
		stackModelVersion:     executor.StackModelV1_0,
	}, host.getInstanceSettingsForCurrentEpoch())

	flags.set(vmhost.MeterLocalsPerFunctionFlag, true)
	require.Equal(t, instanceSettings{
		opcodeVersion:          executor.OpcodeVersionV1_0,
		disallowStartFunction:  true,
		disallowRefParams:      true,
		disallowV128:           true,
		meterLocalsPerFunction: true,
		stackModelVersion:      executor.StackModelV1_0,
	}, host.getInstanceSettingsForCurrentEpoch())
}

func TestVMHost_ApplyInstanceConfig(t *testing.T) {
	settings := instanceSettings{
		opcodeVersion:          executor.OpcodeVersionV1_1,
		disallowStartFunction:  true,
		disallowRefParams:      true,
		disallowV128:           true,
		meterLocalsPerFunction: true,
		stackModelVersion:      executor.StackModelV1_0,
	}

	t.Run("success clears caches", func(t *testing.T) {
		host, exec, runtime, metering, blockchain := newInstanceConfigTestHost(newInstanceConfigFlags())
		schedule := config.MakeGasMapForTests()

		err := host.applyInstanceConfig(settings, schedule)
		require.Nil(t, err)
		require.Equal(t, executor.OpcodeVersionV1_1, exec.config.OpcodeVersion)
		require.True(t, exec.config.DisallowStartFunction)
		require.True(t, exec.config.DisallowRefParams)
		require.True(t, exec.config.DisallowV128)
		require.True(t, exec.config.MeterLocalsPerFunction)
		require.Equal(t, executor.StackModelV1_0, exec.config.StackModelVersion)
		require.NotNil(t, exec.config.OpcodeCost)
		require.Equal(t, settings, host.instanceSettings)
		require.Equal(t, schedule, host.gasSchedule)
		require.Equal(t, schedule, metering.schedule)
		require.Equal(t, 1, runtime.warmCacheWipe)
		require.Equal(t, 1, blockchain.codesCleared)
	})
	t.Run("invalid gas schedule", func(t *testing.T) {
		host, exec, runtime, _, blockchain := newInstanceConfigTestHost(newInstanceConfigFlags())

		err := host.applyInstanceConfig(settings, config.GasScheduleMap{})
		require.NotNil(t, err)
		require.Equal(t, 0, exec.calls)
		require.Equal(t, 0, runtime.warmCacheWipe)
		require.Equal(t, 0, blockchain.codesCleared)
	})
	t.Run("executor error leaves state untouched", func(t *testing.T) {
		host, exec, runtime, metering, blockchain := newInstanceConfigTestHost(newInstanceConfigFlags())
		exec.setInstanceConfigErr = errors.New("set instance config failed")

		err := host.applyInstanceConfig(settings, config.MakeGasMapForTests())
		require.Equal(t, exec.setInstanceConfigErr, err)
		require.Equal(t, instanceSettings{}, host.instanceSettings)
		require.Nil(t, host.gasSchedule)
		require.Nil(t, metering.schedule)
		require.Equal(t, 0, runtime.warmCacheWipe)
		require.Equal(t, 0, blockchain.codesCleared)
	})
}

func TestVMHost_ReconfigureInstanceSettings(t *testing.T) {
	for _, flag := range []core.EnableEpochFlag{vmhost.OpcodeV1_1Flag, vmhost.DisallowStartFunctionFlag, vmhost.DisallowRefParamsFlag, vmhost.DisallowV128Flag, vmhost.MeterLocalsPerFunctionFlag, vmhost.StackModelV1Flag} {
		t.Run(string(flag), func(t *testing.T) {
			flags := newInstanceConfigFlags()
			host, exec, runtime, _, blockchain := newInstanceConfigTestHost(flags)
			host.gasSchedule = config.MakeGasMapForTests()

			// unchanged settings: nothing happens
			host.reconfigureInstanceSettings(1)
			require.Equal(t, 0, exec.calls)

			// flag flips: executor reconfigured and caches wiped
			flags.set(flag, true)
			host.reconfigureInstanceSettings(2)
			require.Equal(t, 1, exec.calls)
			require.Equal(t, host.getInstanceSettingsForEpoch(2), host.instanceSettings)
			require.Equal(t, 1, runtime.warmCacheWipe)
			require.Equal(t, 1, blockchain.codesCleared)

			// executor failure is only logged, the old settings are kept
			appliedSettings := host.instanceSettings
			flags.set(flag, false)
			exec.setInstanceConfigErr = errors.New("boom")
			host.reconfigureInstanceSettings(3)
			require.Equal(t, appliedSettings, host.instanceSettings)
		})
	}
}

// EpochConfirmed must decide on the epoch it is notified about, not on the enable epochs
// handler's current epoch: the handler is a subscriber of the same notifier, so whether it has
// already moved to the new epoch depends on the order in which the subscribers were registered.
func TestVMHost_EpochConfirmedUsesTheConfirmedEpoch(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, exec, _, _, _ := newInstanceConfigTestHost(flags)
	host.gasSchedule = config.MakeGasMapForTests()

	// the confirmed epoch activates the flag, the handler's current epoch does not yet
	flags.inEpoch[vmhost.DisallowStartFunctionFlag] = true

	host.EpochConfirmed(5, 0)
	require.Equal(t, 1, exec.calls)
	require.True(t, exec.config.DisallowStartFunction)
}

func TestVMHost_EpochConfirmedPassesDisallowRefParams(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, exec, _, _, _ := newInstanceConfigTestHost(flags)
	host.gasSchedule = config.MakeGasMapForTests()

	flags.inEpoch[vmhost.DisallowRefParamsFlag] = true

	host.EpochConfirmed(5, 0)
	require.Equal(t, 1, exec.calls)
	require.True(t, exec.config.DisallowRefParams)
}

func TestVMHost_EpochConfirmedPassesMeterLocalsPerFunction(t *testing.T) {
	flags := newInstanceConfigFlags()
	host, exec, _, _, _ := newInstanceConfigTestHost(flags)
	host.gasSchedule = config.MakeGasMapForTests()

	flags.inEpoch[vmhost.MeterLocalsPerFunctionFlag] = true

	host.EpochConfirmed(5, 0)
	require.Equal(t, 1, exec.calls)
	require.True(t, exec.config.MeterLocalsPerFunction)
}

func TestVMHost_GasScheduleChange(t *testing.T) {
	flags := newInstanceConfigFlags()
	flags.set(vmhost.OpcodeV1_1Flag, true)
	flags.set(vmhost.DisallowStartFunctionFlag, true)
	host, exec, _, metering, _ := newInstanceConfigTestHost(flags)
	schedule := config.MakeGasMapForTests()

	// a gas schedule change keeps the flag-selected settings
	host.GasScheduleChange(schedule)
	require.Equal(t, executor.OpcodeVersionV1_1, exec.config.OpcodeVersion)
	require.True(t, exec.config.DisallowStartFunction)
	require.Equal(t, schedule, metering.schedule)

	// error path is only logged
	exec.setInstanceConfigErr = errors.New("boom")
	host.GasScheduleChange(schedule)
	require.Equal(t, 2, exec.calls)
}
