package vmhooksgenerate

import (
	"bufio"
	"os"
)

// OpcodeNames holds the opcode and cost lists that the generator reads from cmd/input.
type OpcodeNames struct {
	AllowedV1_0 []string
	AllowedV1_1 []string

	// AdditionalCosts are executor costs that are not charged per opcode, so they cannot
	// be found in any of the allowed opcode lists.
	AdditionalCosts []string
}

func loadOpcodeNamesForVersion(filePath string) []string {
	var names []string

	readFile, err := os.Open(filePath)
	if err != nil {
		panic(err)
	}
	defer func() { _ = readFile.Close() }()

	fileScanner := bufio.NewScanner(readFile)
	fileScanner.Split(bufio.ScanLines)

	for fileScanner.Scan() {
		line := fileScanner.Text()
		names = append(names, line)
	}

	return names
}

// LoadOpcodeNames reads all opcode and cost lists from cmd/input.
func LoadOpcodeNames() *OpcodeNames {
	return &OpcodeNames{
		AllowedV1_0:     loadOpcodeNamesForVersion("generate/cmd/input/wasm_allowed_opcodes_v1_0.txt"),
		AllowedV1_1:     loadOpcodeNamesForVersion("generate/cmd/input/wasm_allowed_opcodes_v1_1.txt"),
		AdditionalCosts: loadOpcodeNamesForVersion("generate/cmd/input/wasm_additional_costs.txt"),
	}
}

// AllCostNames yields every cost that the VM hands over to the executor: the opcodes allowed
// in any version, followed by the additional costs, which are not charged per opcode.
//
// The result is the exact layout of the ExecutorGasSchedule structs on both sides of the FFI boundary,
// so changing it requires rebuilding the executor.
func (on *OpcodeNames) AllCostNames() []string {
	var costNames []string
	alreadyAdded := make(map[string]bool)
	addCost := func(costName string) {
		if alreadyAdded[costName] {
			return
		}
		alreadyAdded[costName] = true
		costNames = append(costNames, costName)
	}

	for _, opcodeName := range on.AllowedV1_0 {
		addCost(opcodeName)
	}
	for _, opcodeName := range on.AllowedV1_1 {
		addCost(opcodeName)
	}
	for _, costName := range on.AdditionalCosts {
		addCost(costName)
	}

	return costNames
}

// maxCostNameLength helps with aligning to the right
func maxCostNameLength(costNames []string) int {
	var max int
	for _, name := range costNames {
		if len(name) > max {
			max = len(name)
		}
	}
	return max
}
