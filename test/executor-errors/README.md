# Error conformance

The error code and message that a user, or a contract, gets when a deploy or a call fails. A contract
can store these messages (here, in the callback of an async call), so they are part of consensus and
must stay the same across VM and executor implementations.

## Contents

From mx-sdk-rs, copied by its `vm-test-build-copy.sh` (the scenarios cannot assemble WebAssembly
text, so the corpus is written out as `.wasm` files there):

- `test-wasm/`: the corpus. It has one module per kind of error, and `runtime.wasm`, a valid
  contract whose endpoints fail at run time. Its source is the WebAssembly text in mx-sdk-rs, in
  `contracts/feature-tests/executor-errors-features/test-wasm`, assembled by `interactor/src/corpus.rs`.
- `output/executor-errors-features.mxsc.json`: the contract that deploys and calls.
- `scenarios/released-results.txt`: the results of the released VM (mx-chain-vm-go `master`,
  `v1.5.53`), recorded there. It is kept for reference and is not run here.

Recorded here:

- `scenarios/legacy-results.txt` and `scenarios/hardened-results.txt`: recorded from this VM, with
  `VMHardeningV1Flag` off and on.
- `scenarios/legacy/` and `scenarios/hardened/`: the scenarios generated from them, by the
  interactor of the contract in mx-sdk-rs. They are run by
  `integrationTests/json/scenariosExecutorErrors_test.go`.

Each module is deployed in four ways. Each scenario is named after its module:

| Step | How | What is checked |
|---|---|---|
| `direct` | a user deploys it | the transaction's return code and message |
| `sync` | the contract deploys it, in the transaction (`deployCode`) | the transaction's return code and message |
| `async` | the contract deploys it through an async call to itself (`tryDeploy`) | the code and message that the callback stored |
| `fallible` | the contract deploys it through a fallible sync call to itself (`tryDeployFallible`) | the error code that the contract stored: a fallible sync call reports 1 for any error, and no message |

The endpoints of `runtime.wasm` are called directly, through an async call (`tryCall`), and through a
fallible sync call (`tryCallFallible`).

## Recording

```sh
cd integrationTests/json
EXECUTOR_ERRORS_RECORD=1 go test -run TestExecutorErrorsRecord .
```

Then, from mx-sdk-rs, with `VM` the root of this repository:

```sh
cargo run -p executor-errors-interactor -- scenarios $VM/test/executor-errors/scenarios/legacy-results.txt $VM/test/executor-errors/scenarios/legacy
cargo run -p executor-errors-interactor -- scenarios $VM/test/executor-errors/scenarios/hardened-results.txt $VM/test/executor-errors/scenarios/hardened
```

The recorder runs the scenarios of `scenarios/legacy` without their expectations, so they must
exist first; any results file generates them.

## Where legacy differs from the released VM

With the flag off, this VM gives the messages of the released one (`diff released-results.txt
legacy-results.txt`), with one exception:

| Module | Released (`v1.5.53`) | This VM, flag off and on |
|---|---|---|
| `invalid_export_name_pipe` | deploys | refused: `invalid function (invalid name): bad\|name` |

The released VM split the export names it got from the executor at `|`, so this module exported
`bad` and `name` there. This is a bug fix, released without a flag.

The released messages come from different components, and are kept that way when the flag is off:

- the bytecode check of the released VM runs again before compilation
  (`vmhost/contexts/legacyBytecodeValidator.go`): `malformed`, `table_no_max`;
- the executor lets Wasmer's validator run before its own checks (`InstanceConfig.CentralizedErrors`
  off): `unknown_section`;
- the executor leaves imports other than functions to instantiation
  (`InstanceConfig.DisallowNonFunctionImports` off): `import_memory`;
- the executor checks the export names now, but its error gets no `could not create wasmer
  instance` prefix (code 306, see `wasmer2/error2.go`), since the released VM made that check
  itself: `invalid_export_name_dash`.

With the flag on, the executor's checks run first, and the messages are the executor's short
messages (`hardened-results.txt`): `could not create wasmer instance: <reason>`, one fixed reason
per error code, with nothing from the contract or from Wasmer (see the error module of the
executor, `vm-executor/src/error/README.md`).
