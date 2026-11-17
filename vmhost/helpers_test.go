package vmhost

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGuardedGetBytesSlice(t *testing.T) {
	t.Parallel()

	dataSlice := []byte("data1_data2_data3_data4")

	slice, err := GuardedGetBytesSlice(dataSlice, 100, 100)
	require.Nil(t, slice)
	require.NotNil(t, err)

	slice, err = GuardedGetBytesSlice(dataSlice, 5, -1)
	require.Nil(t, slice)
	require.NotNil(t, err)

	expectedResult := []byte("data1")
	slice, err = GuardedGetBytesSlice(dataSlice, 0, 5)
	require.Nil(t, err)
	require.True(t, bytes.Equal(expectedResult, slice))
}

func TestInverseBytes(t *testing.T) {
	t.Parallel()

	data := []byte("qwerty")
	expectedData := []byte("ytrewq")

	result := InverseBytes(data)
	require.Equal(t, expectedData, result)

	result = InverseBytes(nil)
	require.Equal(t, []byte{}, result)

	result = InverseBytes([]byte("a"))
	require.Equal(t, []byte("a"), result)
}

func TestWrappableError_UnwrapAndErrorsIs(t *testing.T) {
	t.Parallel()

	baseErr := errors.New("base error")
	targetErr := errors.New("target error")

	// 1. Single error wrapped
	wErr1 := WrapError(baseErr)
	require.True(t, errors.Is(wErr1, baseErr))
	require.False(t, errors.Is(wErr1, targetErr))
	require.Equal(t, baseErr, errors.Unwrap(wErr1))

	// 2. Multiple wrapped errors
	wErr2 := wErr1.WrapWithError(targetErr)
	require.True(t, errors.Is(wErr2, baseErr))
	require.True(t, errors.Is(wErr2, targetErr))

	// 3. Unwrap chain traversal should not panic
	current := error(wErr2)
	for current != nil {
		current = errors.Unwrap(current)
	}

	// 4. Unwrap on empty wrappableError should return nil
	emptyErr := &wrappableError{}
	require.Nil(t, emptyErr.Unwrap())
}

func TestWrappableError_LinearAppendAndMaxCap(t *testing.T) {
	t.Parallel()

	baseErr := errors.New("base")
	wErr := WrapError(baseErr)
	for i := 0; i < maxWrappedErrors+50; i++ {
		wErr = wErr.WrapWithMessage("layer")
	}

	allErrs := wErr.GetAllErrors()
	require.Len(t, allErrs, maxWrappedErrors)
	require.Equal(t, baseErr, wErr.GetBaseError())

	// Merging two WrappableErrors also respects maxWrappedErrors
	w1 := WrapError(errors.New("w1"))
	w2 := WrapError(errors.New("w2"))
	for i := 0; i < 200; i++ {
		w1 = w1.WrapWithMessage("a")
		w2 = w2.WrapWithMessage("b")
	}
	merged := w1.WrapWithError(w2)
	require.Len(t, merged.GetAllErrors(), maxWrappedErrors)

	// 3-index slice cap on Unwrap isolates parent from downstream WrapWithMessage calls
	p := WrapError(errors.New("root")).WrapWithMessage("mid").WrapWithMessage("leaf")
	unwrapped := p.Unwrap().(WrappableError)
	_ = unwrapped.WrapWithMessage("mutated-child")
	require.Len(t, p.GetAllErrors(), 3)
	require.Contains(t, p.Error(), "leaf")
	require.NotContains(t, p.Error(), "mutated-child")

	// Typed-nil *wrappableError must never panic across WrapError, WrapWithError, Error, Is, or getters
	var typedNil *wrappableError
	require.Nil(t, WrapError(typedNil))
	require.Equal(t, "", typedNil.Error())
	require.False(t, typedNil.Is(errors.New("ok")))
	require.Nil(t, typedNil.GetAllErrors())
	safeWrapped := WrapError(errors.New("ok")).WrapWithError(typedNil)
	require.Len(t, safeWrapped.GetAllErrors(), 1)
	require.Contains(t, safeWrapped.Error(), "ok")
	require.True(t, errors.Is(safeWrapped, safeWrapped.GetBaseError()))
}
