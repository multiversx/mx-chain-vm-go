package vmjsonintegrationtest

import (
	"fmt"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	scenexec "github.com/multiversx/mx-chain-scenario-go/scenario/executor"
	scenio "github.com/multiversx/mx-chain-scenario-go/scenario/io"
	scenmodel "github.com/multiversx/mx-chain-scenario-go/scenario/model"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	vmscenario "github.com/multiversx/mx-chain-vm-go/scenario"
	"github.com/multiversx/mx-chain-vm-go/testcommon/testexecutor"
	"github.com/stretchr/testify/require"
)

// The error conformance suite, with the results of the released VM: the error code and message
// that a user, and a contract, get for every case of the corpus in executor-errors/test-wasm.
//
// The corpus, the contract and released-results.txt come from mx-sdk-rs
// (contracts/feature-tests/executor-errors-features), copied by its vm-test-build-copy.sh. The
// scenarios are generated from released-results.txt by the interactor of that contract.

const executorErrorsFolder = "executor-errors/scenarios"

func TestExecutorErrorsReleased(t *testing.T) {
	ScenariosTest(t).
		Folder(executorErrorsFolder + "/released").
		Run().
		CheckNoError()
}

// Records what this VM does in every case, to released-results.txt, running the released scenarios
// without their expectations. This is the baseline of the suite (the VM of the latest release), which
// mx-sdk-rs keeps and regenerates its scenarios from.
func TestExecutorErrorsRecord(t *testing.T) {
	if os.Getenv("EXECUTOR_ERRORS_RECORD") == "" {
		t.Skip("set EXECUTOR_ERRORS_RECORD=1 to record the results file")
	}
	results := recordExecutorErrors(t)
	err := os.WriteFile(path.Join(getTestRoot(), executorErrorsFolder, "released-results.txt"), []byte(results), 0644)
	require.Nil(t, err)
}

func recordExecutorErrors(t *testing.T) string {
	files, err := filepath.Glob(path.Join(getTestRoot(), executorErrorsFolder, "released", "*.scen.json"))
	require.Nil(t, err)
	sort.Strings(files)

	var deployLines, callLines []string
	for _, file := range files {
		lines := recordExecutorErrorsScenario(t, file)
		if strings.HasPrefix(filepath.Base(file), "deploy-") {
			deployLines = append(deployLines, lines...)
		} else {
			callLines = append(callLines, lines...)
		}
	}
	return strings.Join(append(deployLines, callLines...), "\n") + "\n"
}

// Runs one scenario, without its expectations, and returns one results line per transaction.
func recordExecutorErrorsScenario(t *testing.T, file string) []string {
	vmBuilder := vmscenario.NewScenarioVMHostBuilder()
	vmBuilder.OverrideVMExecutor = testexecutor.NewDefaultTestExecutorFactory(t)
	executor := scenexec.NewScenarioExecutor(vmBuilder)
	defer executor.Close()

	controller := scenio.NewScenarioController(executor, scenio.NewDefaultFileResolver(), vmBuilder.GetVMType())
	scenario, err := scenio.ParseScenariosScenario(controller.Parser, file)
	require.Nil(t, err)

	// the set state step runs as a scenario, which also initializes the VM and the file resolver
	setState := *scenario
	setState.Steps = scenario.Steps[:1]
	require.Nil(t, executor.RunScenario(&setState, controller.Parser.ExprInterpreter.FileResolver))

	var lines []string
	for _, step := range scenario.Steps[1:] {
		txStep, isTx := step.(*scenmodel.TxStep)
		if !isTx {
			continue
		}
		txStep.ExpectedResult = nil
		output, err := executor.ExecuteTxStep(txStep)
		require.Nil(t, err, file)

		outcome := executorErrorsOutcome(output.ReturnCode, output.ReturnMessage)
		// after an async call or a fallible sync call, the contract stored the outcome
		if txStep.TxIdent == "async" || txStep.TxIdent == "fallible" {
			if output.ReturnCode != vmcommon.Ok {
				outcome = "transaction " + outcome
			} else {
				outcome = recordedOutcome(executor, txStep.Tx.To.Value)
			}
		}
		lines = append(lines, fmt.Sprintf("%s %-9s %s", scenario.Name, txStep.TxIdent+":", outcome))
	}
	return lines
}

func executorErrorsOutcome(code vmcommon.ReturnCode, message string) string {
	if code == vmcommon.Ok {
		return "ok"
	}
	return fmt.Sprintf("status %2d, message %s", int(code), strconv.Quote(message))
}

// The outcome that the callback of the contract stored.
func recordedOutcome(executor *scenexec.ScenarioExecutor, recorder []byte) string {
	account := executor.World.AcctMap.GetAccount(recorder)
	code := new(big.Int).SetBytes(account.Storage["lastErrorCode"])
	return executorErrorsOutcome(vmcommon.ReturnCode(code.Int64()), string(account.Storage["lastErrorMessage"]))
}
