package wasmer2

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// The library in this folder must be the one built with the header in this folder.
func TestHeaderHash_LibraryMatchesHeader(t *testing.T) {
	require.NoError(t, checkHeaderHash())
}

func TestHeaderHash_MismatchIsRefused(t *testing.T) {
	// FNV-1a 64 of "foobar", the reference value the executor's build script is tested against
	require.NoError(t, compareHeaderHash([]byte("foobar"), 0x85944171f73967e8))

	err := compareHeaderHash([]byte("foobar "), 0x85944171f73967e8)
	require.True(t, errors.Is(err, ErrHeaderMismatch), "%v", err)
}
