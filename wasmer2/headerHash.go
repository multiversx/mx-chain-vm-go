package wasmer2

import (
	_ "embed"
	"fmt"
	"hash/fnv"
)

// cHeader is the C header this package is compiled with (bridge2.go includes the same file).
//
//go:embed libvmexeccapi.h
var cHeader []byte

// checkHeaderHash refuses an executor library that was built with another C header than the one
// this package is compiled with. Such a library would read the structs passed to it at other
// offsets and call other hooks than the ones meant, without any error: the hash makes the
// mismatch an error instead.
func checkHeaderHash() error {
	return compareHeaderHash(cHeader, cWasmerHeaderHash())
}

// compareHeaderHash compares the hash of the header (FNV-1a, 64 bits, of the whole file, as the
// executor's build script computes it) with the one compiled into the library.
func compareHeaderHash(header []byte, libraryHash uint64) error {
	hash := fnv.New64a()
	_, _ = hash.Write(header)
	headerHash := hash.Sum64()
	if headerHash != libraryHash {
		return fmt.Errorf("%w: header hash %#016x, library hash %#016x", ErrHeaderMismatch, headerHash, libraryHash)
	}
	return nil
}
