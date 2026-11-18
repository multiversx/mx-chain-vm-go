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

// startFunctionWat declares a WebAssembly start function, which the engine runs as part of instantiation,
// before any exported function can be called. The start function sets a global that the
// "get" endpoint returns: a cold instance runs the start function, a reused (warm) one does
// not, so with the start function allowed the same call can return different results.
// Used to check that DisallowStartFunctionFlag rejects such contracts, also from caches.
const startFunctionWat = `(module
  (type $void (func))
  (import "env" "bigIntNew" (func $bigIntNew (param i64) (result i32)))
  (import "env" "bigIntFinishUnsigned" (func $bigIntFinishUnsigned (param i32)))
  (global $marker (mut i64) (i64.const 0))
  (memory $mem 2)
  (func $start (type $void)
    (global.set $marker (i64.const 42))
  )
  (start $start)
  (func $init (type $void))
  (func $get (type $void)
    (call $bigIntFinishUnsigned (call $bigIntNew (global.get $marker)))
  )
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "get" (func $get))
)
`

// refParamsWat imports a VM hook declared with an externref parameter. The signature is wrong for the hook,
// and Singlepass panics while compiling an import with a reference-typed parameter, so without
// DisallowRefParamsFlag the contract never gets as far as the signature check at instantiation.
// Used to check that DisallowRefParamsFlag rejects such contracts before compilation.
const refParamsWat = `(module
  (type $void (func))
  (import "env" "bigIntNew" (func $bigIntNew (param externref)))
  (memory $mem 2)
  (func $init (type $void))
  (export "memory" (memory $mem))
  (export "init" (func $init))
)
`

func TestOpcodeV1_1Activation(t *testing.T) {
	code := testcommon.WatToWasm(refTypesWat)

	deployWithFlag(t, code, vmhost.OpcodeV1_1Flag, false, func(verify *testcommon.VMOutputVerifier) {
		verify.Ok()
	})
	deployWithFlag(t, code, vmhost.OpcodeV1_1Flag, true, func(verify *testcommon.VMOutputVerifier) {
		verify.ContractInvalid()
	})
}

func TestDisallowStartFunctionActivation(t *testing.T) {
	code := testcommon.WatToWasm(startFunctionWat)

	deployWithFlag(t, code, vmhost.DisallowStartFunctionFlag, false, func(verify *testcommon.VMOutputVerifier) {
		verify.Ok()
	})
	deployWithFlag(t, code, vmhost.DisallowStartFunctionFlag, true, func(verify *testcommon.VMOutputVerifier) {
		verify.ContractInvalid()
	})
}

// Without the flag the contract reaches the compiler, which cannot handle the reference-typed
// import and fails (the executor contains the panic); with it, the executor refuses the contract
// before compiling it. Either way the deploy ends up failed, so only the flag-on result is the
// precise ContractInvalid.
func TestDisallowRefParamsActivation(t *testing.T) {
	code := testcommon.WatToWasm(refParamsWat)

	deployWithFlag(t, code, vmhost.DisallowRefParamsFlag, false, func(verify *testcommon.VMOutputVerifier) {
		verify.ReturnCode(vmcommon.ContractInvalid)
	})
	deployWithFlag(t, code, vmhost.DisallowRefParamsFlag, true, func(verify *testcommon.VMOutputVerifier) {
		verify.ContractInvalid()
	})
}

// Each case is a contract that runs while its flag is off, and must be refused once it is on.
var instanceSettingsCases = []struct {
	name     string
	wat      string
	function string
	flag     core.EnableEpochFlag
}{
	{name: "opcode version", wat: refTypesWat, function: "isNull", flag: vmhost.OpcodeV1_1Flag},
	{name: "start function", wat: startFunctionWat, function: "get", flag: vmhost.DisallowStartFunctionFlag},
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
				testcommon.WatToWasm(tc.wat),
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
				testcommon.WatToWasm(tc.wat),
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
