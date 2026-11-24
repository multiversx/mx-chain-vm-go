package vmjsonintegrationtest

import (
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-scenario-go/worldmock"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
)

// A contract given in WebAssembly text format (not binary), deployed as it is (`file:` passes the
// bytes unchanged). With WasmerHardeningFlag it is refused.
func TestWatTextContractDeploy(t *testing.T) {
	ScenariosTest(t).
		Folder("wat-text/scenarios/wat-text.scen.json").
		Run().
		CheckNoError()
}

// Without WasmerHardeningFlag (the legacy behaviour, as on chain before the flag): the text is
// assembled and deployed, and its start function runs at instantiation (init returns 42), but its
// write is gone in the next call (0), so what a contract sees depends on instance state that is
// local to the node.
func TestWatTextContractDeployLegacy(t *testing.T) {
	isEnabled := func(flag core.EnableEpochFlag) bool {
		return flag != vmhost.WasmerHardeningFlag
	}
	ScenariosTest(t).
		Folder("wat-text/scenarios/wat-text-legacy.scen.json").
		WithEnableEpochsHandler(&worldmock.EnableEpochsHandlerStub{
			IsFlagEnabledCalled: isEnabled,
			IsFlagEnabledInEpochCalled: func(flag core.EnableEpochFlag, _ uint32) bool {
				return isEnabled(flag)
			},
		}).
		Run().
		CheckNoError()
}
