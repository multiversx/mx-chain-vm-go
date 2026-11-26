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
  The executor has the same files, in `vm-executor-wasmer/tests/error_conformance`.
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

With the flag off, this VM differs from the released one (`diff released-results.txt
legacy-results.txt`, 12 lines). In each of these cases, a contract can tell the difference:

| Module | Released (`v1.5.53`) | This VM, flag off |
|---|---|---|
| `invalid_export_name_pipe` | deploys | refused: `invalid function (invalid name): bad\|name` |
| `import_memory` | `Error while importing "env"."memory": unknown import. ...` | `only function imports are allowed in smart contracts` |
| `malformed` | `invalid contract code: section size exceeds bytecode length` | `malformed contract code: Unexpected EOF (at offset 10)` |
| `table_no_max` | `invalid contract code: table must specify a maximum size` | `table must declare a maximum size` |
| `unknown_section` | `Validation error: invalid section code: 32 (at offset 10)` | `malformed contract code: unknown section id 32` |

The messages are those of a deploy by a contract (`sync` and `async`); a deploy by a user gets
`invalid contract code` in every case.
