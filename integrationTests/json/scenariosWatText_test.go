package vmjsonintegrationtest

import (
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// A contract given in WebAssembly text format (not binary), deployed as it is (`file:` passes the
// bytes unchanged). It is refused, with or without VMHardeningV1Flag: no text contract was ever
// deployed on chain.
func TestWatTextContractDeploy(t *testing.T) {
	for _, hardening := range []bool{false, true} {
		isEnabled := func(flag core.EnableEpochFlag) bool {
			return hardening || flag != vmhost.VMHardeningV1Flag
		}
		ScenariosTest(t).
			Folder("wat-text/scenarios/wat-text.scen.json").
			WithEnableEpochsHandler(&worldmock.EnableEpochsHandlerStub{
				IsFlagEnabledCalled: isEnabled,
				IsFlagEnabledInEpochCalled: func(flag core.EnableEpochFlag, _ uint32) bool {
					return isEnabled(flag)
				},
			}).
			Run().
			CheckNoError()
	}
}
