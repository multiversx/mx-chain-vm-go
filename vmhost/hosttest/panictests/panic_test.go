package panictests

import (
	"math/big"
	"runtime"
	"sync"
	"testing"
	"time"

	contextmock "github.com/multiversx/mx-chain-vm-go/mock/context"
	"github.com/multiversx/mx-chain-vm-go/testcommon"
	"github.com/multiversx/mx-chain-vm-go/vmhost"
	"github.com/stretchr/testify/require"
)

const increment = "increment"

func TestExecution_PanicInGoWithSilentWasmer_SIGSEGV(t *testing.T) {
	code := testcommon.GetTestSCCode("counter", "../../../")
	blockchain := testcommon.BlockchainHookStubForCallSigSegv(code, big.NewInt(1))
	host := testcommon.NewTestHostBuilder(t).
		WithWasmerSIGSEGVPassthrough(true).
		WithBlockchainHook(blockchain).
		Build()
	defer func() {
		host.Reset()
	}()

	blockchain.GetStorageDataCalled = func(_ []byte, _ []byte) ([]byte, uint32, error) {
		var i *int

		// dereference a nil pointer
		*i = *i + 1
		return nil, 0, nil
	}

	input := testcommon.CreateTestContractCallInputBuilder().
		WithGasProvided(1000000).
		WithFunction(increment).
		Build()

	// Ensure that no more panic
	defer func() {
		r := recover()
		require.Nil(t, r)
	}()

	_, err := host.RunSmartContractCall(input)
	require.Equal(t, err, vmhost.ErrExecutionPanicked)
}

func TestExecution_PanicInGoWithSilentWasmer_SIGFPE(t *testing.T) {
	code := testcommon.GetTestSCCode("counter", "../../../")
	blockchain := testcommon.BlockchainHookStubForCallSigSegv(code, big.NewInt(1))
	host := testcommon.NewTestHostBuilder(t).
		WithWasmerSIGSEGVPassthrough(true).
		WithBlockchainHook(blockchain).
		Build()
	defer func() {
		host.Reset()
	}()

	blockchain.GetStorageDataCalled = func(_ []byte, _ []byte) ([]byte, uint32, error) {
		i := 5
		j := 4
		// trick the linter with this for loop. It will eventually cause a division by 0 exception
		for counter := 0; counter <= j; counter++ {
			i = i / (counter - 4)
		}
		return nil, 0, nil
	}

	input := testcommon.CreateTestContractCallInputBuilder().
		WithGasProvided(1000000).
		WithFunction(increment).
		Build()

	// Ensure that host.RunSmartContractCall() still panics, but the panic is a
	// wrapped error.
	defer func() {
		r := recover()
		require.Nil(t, r)
	}()

	_, err := host.RunSmartContractCall(input)
	require.Equal(t, err, vmhost.ErrExecutionPanicked)
}

func TestTwoPanicsInSuccession(t *testing.T) {
	if runtime.GOARCH == "arm64" {
		t.Skip("skipping test on arm64")
	}

	TestExecution_PanicInGoWithSilentWasmer_TimeoutAndSIGSEGV(t)
	TestExecution_PanicInGoWithSilentWasmer_TimeoutAndSIGSEGV(t)
}

func TestExecution_PanicInGoWithSilentWasmer_Timeout(t *testing.T) {
	code := testcommon.GetTestSCCode("counter", "../../../")
	blockchain := testcommon.BlockchainHookStubForCallSigSegv(code, big.NewInt(1))
	host := testcommon.NewTestHostBuilder(t).
		WithWasmerSIGSEGVPassthrough(true).
		WithBlockchainHook(blockchain).
		Build()
	defer func() {
		host.Reset()
	}()

	blockchain.GetStorageDataCalled = func(_ []byte, _ []byte) ([]byte, uint32, error) {
		time.Sleep(2 * time.Second)
		return nil, 0, nil
	}

	input := testcommon.CreateTestContractCallInputBuilder().
		WithGasProvided(1000000).
		WithFunction(increment).
		Build()

	// Ensure that panics are not thrown
	defer func() {
		r := recover()
		require.Nil(t, r)
	}()

	_, err := host.RunSmartContractCall(input)
	require.Equal(t, err, vmhost.ErrExecutionFailedWithTimeout)
}

func TestExecution_PanicInGoWithSilentWasmer_TimeoutAndSIGSEGV(t *testing.T) {
	code := testcommon.GetTestSCCode("counter", "../../../")
	blockchain := testcommon.BlockchainHookStubForCallSigSegv(code, big.NewInt(1))
	host := testcommon.NewTestHostBuilder(t).
		WithWasmerSIGSEGVPassthrough(true).
		WithBlockchainHook(blockchain).
		Build()

	defer func() {
		host.Reset()
	}()

	blockchain.GetStorageDataCalled = func(_ []byte, _ []byte) ([]byte, uint32, error) {
		var i *int

		// dereference a nil pointer
		time.Sleep(time.Second)
		*i = *i + 1
		return nil, 0, nil
	}

	input := testcommon.CreateTestContractCallInputBuilder().
		WithGasProvided(1000000).
		WithFunction(increment).
		Build()

	// Ensure that panics are not thrown
	defer func() {
		r := recover()
		require.Nil(t, r)
	}()

	_, err := host.RunSmartContractCall(input)
	require.NotNil(t, err)
}

func TestExecution_MultipleHostsPanicInGoWithSilentWasmer_TimeoutAndSIGSEGV(t *testing.T) {
	if runtime.GOARCH == "arm64" {
		t.Skip("skipping test on arm64")
	}

	numParallel := 100
	hosts := make([]vmhost.VMHost, numParallel)
	blockchains := make([]*contextmock.BlockchainHookStub, numParallel)
	for k := 0; k < numParallel; k++ {
		code := testcommon.GetTestSCCode("counter", "../../../")
		blockchains[k] = testcommon.BlockchainHookStubForCallSigSegv(code, big.NewInt(1))
		hosts[k] = testcommon.NewTestHostBuilder(t).
			WithWasmerSIGSEGVPassthrough(true).
			WithBlockchainHook(blockchains[k]).
			Build()
		blockchains[k].GetStorageDataCalled = func(_ []byte, _ []byte) ([]byte, uint32, error) {
			var i *int

			// dereference a nil pointer
			time.Sleep(time.Second)
			*i = *i + 1
			return nil, 0, nil
		}
	}

	defer func() {
		for _, vm := range hosts {
			vm.Reset()
		}
	}()

	wg := sync.WaitGroup{}
	wg.Add(numParallel)
	for k := 0; k < numParallel; k++ {
		go func(idx int) {
			input := testcommon.CreateTestContractCallInputBuilder().
				WithGasProvided(1000000).
				WithFunction(increment).
				Build()
			// Ensure that no more panic
			defer func() {
				r := recover()
				require.Nil(t, r)
			}()

			_, err := hosts[idx].RunSmartContractCall(input)
			require.NotNil(t, err)
			wg.Done()
		}(k)
	}

	wg.Wait()
}
