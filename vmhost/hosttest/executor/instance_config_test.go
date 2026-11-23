package executortest

import (
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/stretchr/testify/require"
)

// enableEpochsHandlerWithFlag enables every flag except the given one, which follows *enabled.
// Both lookups are wired, since the host checks the current epoch on creation and the
// confirmed epoch in EpochConfirmed.
func enableEpochsHandlerWithFlag(flag core.EnableEpochFlag, enabled *bool) *worldmock.EnableEpochsHandlerStub {
	isEnabled := func(f core.EnableEpochFlag) bool {
		if f == flag {
			return *enabled
		}
		return true
	}
	return &worldmock.EnableEpochsHandlerStub{
		IsFlagEnabledCalled: isEnabled,
		IsFlagEnabledInEpochCalled: func(f core.EnableEpochFlag, _ uint32) bool {
			return isEnabled(f)
		},
	}
}

func deployWithFlag(t *testing.T, code []byte, flag core.EnableEpochFlag, enabled bool, assert func(verify *testcommon.VMOutputVerifier)) {
	testcommon.BuildInstanceCreatorTest(t).
		WithInput(testcommon.CreateTestContractCreateInputBuilder().
			WithGasProvided(100000000).
			WithContractCode(code).
			Build()).
		WithAddress(newAddress).
		WithEnableEpochsHandler(enableEpochsHandlerWithFlag(flag, &enabled)).
		AndAssertResults(func(_ *contextmock.BlockchainHookStub, verify *testcommon.VMOutputVerifier) {
			assert(verify)
		})
}

// refTypesWat uses reference types, which the V1_0 opcode whitelist accepts and the V1_1 one drops.
// Used to check that code cached under V1_0 is not run under V1_1.
const refTypesWat = `(module
  (type $void (func))
  (memory $mem 2)
  (func $init (type $void))
  (func $isNull (type $void)
    (drop (ref.is_null (ref.null func)))
  )
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "isNull" (func $isNull))
)
`

func TestOpcodeV1_1Activation(t *testing.T) {
	code := testcommon.WatToWasm(refTypesWat)

	deployWithFlag(t, code, vmhost.WasmerHardeningFlag, false, func(verify *testcommon.VMOutputVerifier) {
		verify.Ok()
	})
	deployWithFlag(t, code, vmhost.WasmerHardeningFlag, true, func(verify *testcommon.VMOutputVerifier) {
		verify.ContractInvalid()
	})
}

// instanceSettingsCase is a contract that runs while its flag is off, and must be refused once
// it is on.
type instanceSettingsCase struct {
	name string
	wat  string
	// text stores the contract as the WebAssembly text itself, not assembled
	text     bool
	function string
	flag     core.EnableEpochFlag
}

var instanceSettingsCases = []instanceSettingsCase{
	{name: "opcode version", wat: refTypesWat, function: "isNull", flag: vmhost.WasmerHardeningFlag},
	{name: "start function", wat: startFunctionWat, function: "get", flag: vmhost.WasmerHardeningFlag},
	{name: "text format", wat: textFormatWat, text: true, function: "getMarker", flag: vmhost.WasmerHardeningFlag},
}

func (tc *instanceSettingsCase) code() []byte {
	if tc.text {
		return []byte(tc.wat)
	}
	return testcommon.WatToWasm(tc.wat)
}

func instanceSettingsCaseInput(scAddress []byte, function string) *vmcommon.ContractCallInput {
	return testcommon.CreateTestContractCallInputBuilder().
		WithRecipientAddr(scAddress).
		WithGasProvided(100000).
		WithFunction(function).
		Build()
}

// A host that outlives the activation epoch of one of the instance settings flags: the first
// call, before activation, leaves the contract both in the warm instance cache and in the
// compiled code cache. Neither may serve the call after activation. The opcode whitelist is
// applied at compile time only, and a warm instance is never re-instantiated, so either cache
// hit would accept what a cold instantiation rejects.
func TestInstanceSettings_EpochChangeInvalidatesCaches(t *testing.T) {
	for _, tc := range instanceSettingsCases {
		t.Run(tc.name, func(t *testing.T) {
			world := worldmock.NewMockWorld()
			scAddress := testcommon.MakeTestSCAddress(tc.name)
			world.AcctMap.CreateSmartContractAccount(
				testcommon.ParentAddress,
				scAddress,
				tc.code(),
				world)

			flagEnabled := false
			host := testcommon.NewTestHostBuilder(t).
				WithBlockchainHook(world).
				WithBuiltinFunctions().
				WithEnableEpochsHandler(enableEpochsHandlerWithFlag(tc.flag, &flagEnabled)).
				Build()
			defer host.Reset()

			input := instanceSettingsCaseInput(scAddress, tc.function)

			vmOutput, err := host.RunSmartContractCall(input)
			testcommon.NewVMOutputVerifier(t, vmOutput, err).Ok()
			require.NotEmpty(t, world.CompiledCode)

			flagEnabled = true
			epochSubscriber, ok := host.(vmcommon.EpochSubscriberHandler)
			require.True(t, ok)
			epochSubscriber.EpochConfirmed(1, 0)

			require.Empty(t, world.CompiledCode)

			vmOutput, err = host.RunSmartContractCall(input)
			testcommon.NewVMOutputVerifier(t, vmOutput, err).ContractInvalid()
		})
	}
}

// TestInstanceSettings_RecreatedHostDoesNotTrustRetainedCompiledCode makes sure that a host
// created after activation, over a compiled-code cache retained from a host created before,
// does not run artifacts compiled under the old settings. The cache is keyed by code hash
// only, so a hit would accept what a miss rejects.
func TestInstanceSettings_RecreatedHostDoesNotTrustRetainedCompiledCode(t *testing.T) {
	for _, tc := range instanceSettingsCases {
		t.Run(tc.name, func(t *testing.T) {
			world := worldmock.NewMockWorld()
			scAddress := testcommon.MakeTestSCAddress(tc.name)
			world.AcctMap.CreateSmartContractAccount(
				testcommon.ParentAddress,
				scAddress,
				tc.code(),
				world)

			buildHost := func(flagEnabled bool) vmhost.VMHost {
				return testcommon.NewTestHostBuilder(t).
					WithBlockchainHook(world).
					WithBuiltinFunctions().
					WithEnableEpochsHandler(enableEpochsHandlerWithFlag(tc.flag, &flagEnabled)).
					Build()
			}

			input := instanceSettingsCaseInput(scAddress, tc.function)

			hostBefore := buildHost(false)
			vmOutput, err := hostBefore.RunSmartContractCall(input)
			testcommon.NewVMOutputVerifier(t, vmOutput, err).Ok()
			hostBefore.Reset()
			require.NotEmpty(t, world.CompiledCode)

			// the world, and with it the compiled code cache, outlives the first host
			hostAfter := buildHost(true)
			defer hostAfter.Reset()

			require.Empty(t, world.CompiledCode)

			vmOutput, err = hostAfter.RunSmartContractCall(input)
			testcommon.NewVMOutputVerifier(t, vmOutput, err).ContractInvalid()
		})
	}
}
