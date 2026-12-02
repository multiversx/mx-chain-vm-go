package vmhooksgenerate

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// stackModelVersion is one version of the stack model: the Rust enum variant, the suffix of the
// Rust items, and its input file.
type stackModelVersion struct {
	variant string
	suffix  string
	path    string
}

// stackModelVersions lists the versions, in the order of their numeric codes after 0 (disabled).
var stackModelVersions = []stackModelVersion{
	{variant: "V1_0", suffix: "v1_0", path: "generate/cmd/input/wasm_stack_model_v1_0.txt"},
}

// stackModelConstants are the constants that every version must define, in the order of the
// fields of the Rust StackModel struct (the limits are the fields of its FunctionLimits).
var stackModelConstants = []string{
	"MAX_WEIGHT",
	"MAX_FRAME_WEIGHT",
	"MAX_CONTROL_DEPTH",
	"MAX_OPEN_BLOCK_STATE",
	"FRAME_BASE",
	"FRAME_PER_PARAM",
	"FRAME_PER_LOCAL",
	"FRAME_PER_VALUE",
}

// stackEffectEntry is one line of wasm_stack_effects.txt for an operator.
type stackEffectEntry struct {
	operator string
	// kind is "fixed", "unsupported", or the name of a control kind.
	kind   string
	pops   string
	pushes string
}

type stackEffectsSpec struct {
	path          string
	constants     map[string]string
	entries       []stackEffectEntry
	operatorsSeen map[string]bool
}

var controlKinds = map[string]string{
	"block":         "Block",
	"loop":          "Loop",
	"if":            "If",
	"else":          "Else",
	"end":           "End",
	"branch":        "Branch",
	"call":          "Call",
	"call_indirect": "CallIndirect",
}

func loadStackEffects(path string) *stackEffectsSpec {
	file, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer func() { _ = file.Close() }()

	spec := &stackEffectsSpec{path: path, constants: make(map[string]string), operatorsSeen: make(map[string]bool)}
	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		switch {
		case fields[0] == "const" && len(fields) == 3:
			spec.constants[fields[1]] = fields[2]
		case len(fields) == 2 && fields[1] == "unsupported":
			spec.add(stackEffectEntry{operator: fields[0], kind: "unsupported"}, lineNumber)
		case len(fields) == 2:
			if _, ok := controlKinds[fields[1]]; !ok {
				panic(fmt.Sprintf("%s:%d: unknown control kind '%s'", path, lineNumber, fields[1]))
			}
			spec.add(stackEffectEntry{operator: fields[0], kind: fields[1]}, lineNumber)
		case len(fields) == 3:
			spec.add(stackEffectEntry{operator: fields[0], kind: "fixed", pops: fields[1], pushes: fields[2]}, lineNumber)
		default:
			panic(fmt.Sprintf("%s:%d: cannot parse '%s'", path, lineNumber, line))
		}
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}
	return spec
}

func (spec *stackEffectsSpec) add(entry stackEffectEntry, lineNumber int) {
	if spec.operatorsSeen[entry.operator] {
		panic(fmt.Sprintf("%s:%d: operator %s listed twice", spec.path, lineNumber, entry.operator))
	}
	spec.operatorsSeen[entry.operator] = true
	spec.entries = append(spec.entries, entry)
}

// checkAgainstAllowedOpcodes makes the stack effects and the opcode whitelist agree: an operator
// that is allowed in some opcode version must have a stack effect, so that a new opcode cannot be
// allowed without deciding how it changes the operand stack, and a stale line is an error too.
func (spec *stackEffectsSpec) checkAgainstAllowedOpcodes(opcodes *OpcodeNames) {
	allowed := make(map[string]bool)
	for _, name := range opcodes.AllowedV1_0 {
		allowed[name] = true
	}
	for _, name := range opcodes.AllowedV1_1 {
		allowed[name] = true
	}

	var problems []string
	for name := range allowed {
		if !spec.operatorsSeen[name] {
			problems = append(problems, fmt.Sprintf("allowed opcode %s has no line in %s", name, spec.path))
		}
	}
	for name := range spec.operatorsSeen {
		if !allowed[name] {
			problems = append(problems, fmt.Sprintf("%s has a stack effect but is not an allowed opcode", name))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		panic(strings.Join(problems, "\n"))
	}
}

// checkConstants makes sure that every constant of the model is defined, and nothing else.
func (spec *stackEffectsSpec) checkConstants() {
	known := make(map[string]bool)
	for _, name := range stackModelConstants {
		known[name] = true
		if _, ok := spec.constants[name]; !ok {
			panic(fmt.Sprintf("%s: constant %s is not defined", spec.path, name))
		}
	}
	for name := range spec.constants {
		if !known[name] {
			panic(fmt.Sprintf("%s: unknown constant %s", spec.path, name))
		}
	}
	values := make(map[string]uint64)
	for _, name := range stackModelConstants {
		value, err := strconv.ParseUint(spec.constants[name], 10, 64)
		if err != nil {
			panic(fmt.Sprintf("%s: constant %s is not an unsigned integer", spec.path, name))
		}
		values[name] = value
	}
	// the heaviest function must fit in the budget, or the limit of the calls saturates to 0 and
	// the frame that the allowance stands for is larger than the whole budget
	if values["MAX_FRAME_WEIGHT"] > values["MAX_WEIGHT"] {
		panic(fmt.Sprintf("%s: MAX_FRAME_WEIGHT is larger than MAX_WEIGHT", spec.path))
	}
}

// loadAndCheckStackModels reads every version of the stack model and checks it.
func loadAndCheckStackModels() []*stackEffectsSpec {
	opcodes := LoadOpcodeNames()

	specs := make([]*stackEffectsSpec, len(stackModelVersions))
	for i, version := range stackModelVersions {
		specs[i] = loadStackEffects(version.path)
		specs[i].checkConstants()
		specs[i].checkAgainstAllowedOpcodes(opcodes)
	}
	return specs
}

// WriteRustStackModelVersions generates code for vm-executor/src/stack_model/model_versions.rs:
// the constants of every version. They do not depend on any engine.
func WriteRustStackModelVersions(out *eiGenWriter) {
	specs := loadAndCheckStackModels()

	autoGeneratedHeader(out)
	out.WriteString(`
use super::{FunctionLimits, StackModel, StackModelVersion};

impl StackModel {
    /// The model of a version, or ` + "`None`" + ` when stack tracking is disabled.
    pub fn of_version(version: StackModelVersion) -> Option<StackModel> {
        match version {
            StackModelVersion::Unconstrained => None,
`)
	for i, version := range stackModelVersions {
		c := specs[i].constants
		out.WriteString(fmt.Sprintf(`            StackModelVersion::%s => Some(StackModel {
                max_weight: %s,
                limits: FunctionLimits {
                    max_frame_weight: %s,
                    max_control_depth: %s,
                    max_open_block_state: %s,
                },
                frame_base: %s,
                frame_per_param: %s,
                frame_per_local: %s,
                frame_per_value: %s,
            }),
`, version.variant, c["MAX_WEIGHT"], c["MAX_FRAME_WEIGHT"], c["MAX_CONTROL_DEPTH"],
			c["MAX_OPEN_BLOCK_STATE"], c["FRAME_BASE"], c["FRAME_PER_PARAM"], c["FRAME_PER_LOCAL"],
			c["FRAME_PER_VALUE"]))
	}
	out.WriteString(`        }
    }
}
`)
}

// WriteRustWasmerStackEffects generates code for wasmer_stack_effects.rs: the stack effect of
// every operator, keyed by the wasmparser operator type that the wasmer crate gets.
func WriteRustWasmerStackEffects(out *eiGenWriter) {
	specs := loadAndCheckStackModels()

	autoGeneratedHeader(out)
	out.WriteString(`
use crate::executor_interface::{StackEffect, StackModelVersion};
use wasmer::wasmparser::Operator;

/// The stack effect of an operator, or ` + "`None`" + ` when it has none: an operator that is not
/// allowed in any opcode version, or one that the validator refuses, or when stack tracking is
/// disabled.
pub(crate) fn stack_effect(version: StackModelVersion, op: &Operator) -> Option<StackEffect> {
    match version {
        StackModelVersion::Unconstrained => None,
`)
	for _, version := range stackModelVersions {
		out.WriteString(fmt.Sprintf("        StackModelVersion::%s => stack_effect_%s(op),\n", version.variant, version.suffix))
	}
	out.WriteString(`    }
}
`)
	for i, version := range stackModelVersions {
		out.WriteString(fmt.Sprintf(`
#[rustfmt::skip]
fn stack_effect_%s(op: &Operator) -> Option<StackEffect> {
    match op {
`, version.suffix))
		for _, entry := range specs[i].entries {
			switch entry.kind {
			case "unsupported":
				continue
			case "fixed":
				out.WriteString(fmt.Sprintf(
					"        Operator::%s { .. } => Some(StackEffect::Fixed { pops: %s, pushes: %s }),\n",
					entry.operator, entry.pops, entry.pushes))
			default:
				out.WriteString(fmt.Sprintf(
					"        Operator::%s { .. } => Some(StackEffect::%s),\n",
					entry.operator, controlKinds[entry.kind]))
			}
		}
		out.WriteString(`        _ => None,
    }
}
`)
	}
}
