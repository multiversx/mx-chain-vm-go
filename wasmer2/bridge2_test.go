package wasmer2

import (
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/multiversx/mx-chain-vm-go/executor"
	"github.com/stretchr/testify/require"
)

// setAllFields sets every field of the struct pointed to by ptr to a distinct non-zero value.
func setAllFields(t *testing.T, ptr interface{}) {
	value := reflect.ValueOf(ptr).Elem()
	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		switch field.Kind() {
		case reflect.Uint32, reflect.Uint64:
			field.SetUint(uint64(i) + 1)
		case reflect.Bool:
			field.SetBool(true)
		default:
			t.Fatalf("unsupported field kind %s for %s", field.Kind(), value.Type().Field(i).Name)
		}
	}
}

// namedFields returns the fields of a struct type, skipping the blank padding
// fields that cgo may add.
func namedFields(structType reflect.Type) []reflect.StructField {
	fields := make([]reflect.StructField, 0, structType.NumField())
	for i := 0; i < structType.NumField(); i++ {
		if structType.Field(i).Name != "_" {
			fields = append(fields, structType.Field(i))
		}
	}
	return fields
}

// requireAllFieldsSet checks that no (non-padding) field of the struct is left at its zero value.
func requireAllFieldsSet(t *testing.T, structValue reflect.Value, what string) {
	for _, field := range namedFields(structValue.Type()) {
		require.False(t, structValue.FieldByName(field.Name).IsZero(), "%s: field %s not set", what, field.Name)
	}
}

// Guards toCWasmerCompilationOptions against a field being added to either
// executor.CompilationOptions or vm_exec_compilation_options_t without the
// conversion being updated: every field is set to a non-zero value, and the
// converted struct must have the same number of fields, all non-zero.
func TestToCWasmerCompilationOptions_CoversAllFields(t *testing.T) {
	goOptions := executor.CompilationOptions{}
	setAllFields(t, &goOptions)

	cValue := reflect.ValueOf(toCWasmerCompilationOptions(goOptions))
	requireAllFieldsSet(t, cValue, "compilation options")
	require.Equal(t, reflect.TypeOf(goOptions).NumField(), len(namedFields(cValue.Type())),
		"field count mismatch between Go and C compilation options")
}

// executor.ExecutorGasSchedule is reinterpreted as vm_exec_gas_schedule_t via unsafe.Pointer, so
// the two must have identical layout: same fields, in the same order, at the same offsets.
func TestExecutorGasSchedule_LayoutMatchesC(t *testing.T) {
	goType := reflect.TypeOf(executor.ExecutorGasSchedule{})
	cType := reflect.TypeOf(cWasmerGasScheduleT{})
	cFields := namedFields(cType)

	require.Equal(t, goType.Size(), cType.Size(), "size mismatch between Go and C gas schedule")
	require.Equal(t, goType.NumField(), len(cFields), "field count mismatch between Go and C gas schedule")
	for i, cField := range cFields {
		goField := goType.Field(i)
		cName := strings.TrimPrefix(cField.Name, "opcode_")
		require.Equal(t, strings.ToLower(goField.Name), strings.ReplaceAll(cName, "_", ""),
			"field %d name mismatch", i)
		require.Equal(t, goField.Type.Kind(), cField.Type.Kind(), "field %s kind mismatch", goField.Name)
		require.Equal(t, goField.Offset, cField.Offset, "field %s offset mismatch", goField.Name)
	}
}

// Every ExecutorGasSchedule field must be populated from executor.WASMOpcodeCost.
func TestNewExecutorGasSchedule_CoversAllFields(t *testing.T) {
	wasmOps := executor.WASMOpcodeCost{}
	setAllFields(t, &wasmOps)

	gasSchedule := executor.NewExecutorGasSchedule(&wasmOps)
	requireAllFieldsSet(t, reflect.ValueOf(*gasSchedule), "gas schedule")
}

// Every hook in vm_exec_vm_hook_c_func_pointers must be given a function pointer.
func TestPopulateCgoFunctionPointers_CoversAllFields(t *testing.T) {
	pointers := reflect.ValueOf(*populateCgoFunctionPointers())
	for _, field := range namedFields(pointers.Type()) {
		require.False(t, pointers.FieldByName(field.Name).IsNil(), "hook %s not populated", field.Name)
	}
}

// Guards toCWasmerInstanceConfig the same way: every field of vm_exec_instance_config_t must be
// populated, there must be one per executor.InstanceConfig field, and the gas schedule must arrive
// exactly as extracted.
func TestToCWasmerInstanceConfig_CoversAllFields(t *testing.T) {
	wasmOps := executor.WASMOpcodeCost{}
	setAllFields(t, &wasmOps)
	gasSchedule := executor.NewExecutorGasSchedule(&wasmOps)

	instanceConfig := executor.InstanceConfig{
		OpcodeVersion:         executor.OpcodeVersionV1_1,
		GasSchedule:           gasSchedule,
		UnmeteredLocals:       1,
		LocalAllocateCost:     4,
		MaxMemoryGrow:         2,
		MaxMemoryGrowDelta:    3,
		DisallowStartFunction: true,
		DisallowRefParams:     true,
		StackModelVersion:     executor.StackModelV1_0,
	}
	cConfig := toCWasmerInstanceConfig(instanceConfig, gasSchedule)
	require.Equal(t, uint32(instanceConfig.OpcodeVersion), uint32(cConfig.opcode_version))
	require.Equal(t, uint32(instanceConfig.StackModelVersion), uint32(cConfig.stack_model_version))
	require.True(t, bool(cConfig.disallow_start_function))
	require.True(t, bool(cConfig.disallow_ref_params))
	require.Equal(t, uint32(1), uint32(cConfig.unmetered_locals))
	require.Equal(t, uint32(4), uint32(cConfig.local_allocate_cost))
	require.Equal(t, uint32(2), uint32(cConfig.max_memory_grow))
	require.Equal(t, uint32(3), uint32(cConfig.max_memory_grow_delta))

	cValue := reflect.ValueOf(cConfig)
	requireAllFieldsSet(t, cValue, "instance config")
	require.Equal(t, reflect.TypeOf(executor.InstanceConfig{}).NumField(), len(namedFields(cValue.Type())),
		"field count mismatch between Go and C instance config")
	require.Equal(t, *(*cWasmerGasScheduleT)(unsafe.Pointer(gasSchedule)), cWasmerGasScheduleT(cConfig.gas_schedule),
		"gas schedule not copied verbatim")
}

// TestInstanceConfig_FFILayout pins the layout of vm_exec_instance_config_t as cgo sees it, from
// the header. The Rust side checks the same numbers on its #[repr(C)] struct
// (capi_instance_config.rs, test `layout`), so a library built from another layout fails one of
// the two.
func TestInstanceConfig_FFILayout(t *testing.T) {
	var c cWasmerInstanceConfigT
	gasSchedule := unsafe.Sizeof(c.gas_schedule)
	require.Zero(t, gasSchedule%4)
	require.Equal(t, uintptr(0), unsafe.Offsetof(c.opcode_version))
	require.Equal(t, uintptr(4), unsafe.Offsetof(c.gas_schedule))
	require.Equal(t, gasSchedule+4, unsafe.Offsetof(c.unmetered_locals))
	require.Equal(t, gasSchedule+8, unsafe.Offsetof(c.local_allocate_cost))
	require.Equal(t, gasSchedule+12, unsafe.Offsetof(c.max_memory_grow))
	require.Equal(t, gasSchedule+16, unsafe.Offsetof(c.max_memory_grow_delta))
	require.Equal(t, gasSchedule+20, unsafe.Offsetof(c.disallow_start_function))
	require.Equal(t, gasSchedule+21, unsafe.Offsetof(c.disallow_ref_params))
	require.Equal(t, gasSchedule+24, unsafe.Offsetof(c.stack_model_version))
	require.Equal(t, gasSchedule+28, unsafe.Sizeof(c))
}
