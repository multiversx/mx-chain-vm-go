.PHONY: test test-wasmer2-amd64 test-short build vmserver clean

VM_VERSION := $(shell git describe --tags --long --dirty --always)

clean:
	go clean -cache -testcache

build:
	go build ./...

vmserver:
ifndef VMSERVER_PATH
	$(error VMSERVER_PATH is undefined)
endif
	go build -o ./cmd/vmserver/vmserver ./cmd/vmserver
	cp ./cmd/vmserver/vmserver ${VMSERVER_PATH}

test:
	go clean -cache -testcache
	VMEXECUTOR="wasmer2" go test ./...
	$(MAKE) test-wasmer2-amd64

# TODO(advisory): remove this target, and its call in `test`, when the advisory is published and CI runs again
# with the patched wasmer fork. The amd64 Singlepass bug (i32.clz/i32.ctz stale upper half) is only in the
# amd64 library, so on Apple Silicon this runs that test with the amd64 library under Rosetta. Elsewhere
# `go test ./...` above already runs it natively, or it can't tell (arm64).
test-wasmer2-amd64:
ifeq ($(shell uname -s)-$(shell uname -m),Darwin-arm64)
	CGO_ENABLED=1 GOARCH=amd64 VMEXECUTOR="wasmer2" go test -run ClzCtz -count=1 ./wasmer2
endif

test-w2: clean
	VMEXECUTOR="wasmer2" go test ./...

test-v: clean
	go test ./... -v

test-serial: clean
	go test ./... -failfast -p 1

test-short: clean
	go test ./... -short

test-short-v: clean
	go test ./... -short -v

test-short-serial:
	go test ./... -short -failfast -p 1

print-api-costs:
	@echo "bigIntOps.go:"
	@grep "func v1_5\|GasSchedule" vmhost/vmhooks/bigIntOps.go | sed -e "/func/ s:func v1_5_\(.*\)(.*:\1:" -e "/GasSchedule/ s:metering.GasSchedule()::"
	@echo "----------------"
	@echo "baseOps.go:"
	@grep "func v1_5\|GasSchedule" vmhost/vmhooks/baseOps.go | sed -e "/func/ s:func v1_5_\(.*\)(.*:\1:" -e "/GasSchedule/ s:metering.GasSchedule()::"
	@echo "----------------"
	@echo "managedei.go:"
	@grep "func v1_5\|GasSchedule" vmhost/vmhooks/managedei.go | sed -e "/func/ s:func v1_5_\(.*\)(.*:\1:" -e "/GasSchedule/ s:metering.GasSchedule()::"
	@echo "----------------"
	@echo "manBufOps.go:"
	@grep "func v1_5\|GasSchedule" vmhost/vmhooks/manBufOps.go | sed -e "/func/ s:func v1_5_\(.*\)(.*:\1:" -e "/GasSchedule/ s:metering.GasSchedule()::"
	@echo "----------------"
	@echo "smallIntOps.go:"
	@grep "func v1_5\|GasSchedule" vmhost/vmhooks/smallIntOps.go | sed -e "/func/ s:func v1_5_\(.*\)(.*:\1:" -e "/GasSchedule/ s:metering.GasSchedule()::"


build-test-contracts: build-test-contracts-erdpy

build-test-contracts-erdpy:
	erdpy contract build --no-optimization ./test/contracts/answer
	erdpy contract build ./test/contracts/async-call-builtin
	erdpy contract build ./test/contracts/async-call-child
	erdpy contract build ./test/contracts/async-call-parent
	erdpy contract build ./test/contracts/breakpoint
	erdpy contract build ./test/contracts/big-floats
	erdpy contract build ./test/contracts/counter
	erdpy contract build ./test/contracts/deployer
	erdpy contract build ./test/contracts/deployer-child
	erdpy contract build ./test/contracts/deployer-fromanother-contract
	erdpy contract build ./test/contracts/deployer-parent
	erdpy contract build ./test/contracts/vmhooks
	erdpy contract build ./test/contracts/erc20
	erdpy contract build ./test/contracts/exchange
	
	erdpy contract build ./test/contracts/exec-dest-ctx-builtin
	erdpy contract build ./test/contracts/exec-dest-ctx-by-caller/child
	erdpy contract build ./test/contracts/exec-dest-ctx-by-caller/parent
	erdpy contract build ./test/contracts/exec-dest-ctx-child
	erdpy contract build ./test/contracts/exec-dest-ctx-esdt/basic
	erdpy contract build ./test/contracts/exec-dest-ctx-parent
	erdpy contract build ./test/contracts/exec-dest-ctx-recursive
	erdpy contract build ./test/contracts/exec-dest-ctx-recursive-child
	erdpy contract build ./test/contracts/exec-dest-ctx-recursive-parent
	
	erdpy contract build ./test/contracts/exec-same-ctx-child
	erdpy contract build ./test/contracts/exec-same-ctx-parent
	erdpy contract build ./test/contracts/exec-same-ctx-recursive
	erdpy contract build ./test/contracts/exec-same-ctx-recursive-child
	erdpy contract build ./test/contracts/exec-same-ctx-recursive-parent
	erdpy contract build ./test/contracts/exec-same-ctx-simple-child
	erdpy contract build ./test/contracts/exec-same-ctx-simple-parent
	
	erdpy contract build ./test/contracts/exec-sync-ctx-multiple/alpha
	erdpy contract build ./test/contracts/exec-sync-ctx-multiple/beta
	erdpy contract build ./test/contracts/exec-sync-ctx-multiple/delta
	erdpy contract build ./test/contracts/exec-sync-ctx-multiple/gamma
	
	erdpy contract build ./test/contracts/init-correct
	erdpy contract build ./test/contracts/init-simple
	erdpy contract build ./test/contracts/init-wrong
	erdpy contract build ./test/contracts/managed-buffers
	erdpy contract build ./test/contracts/misc
	erdpy contract build --no-optimization ./test/contracts/num-with-fp
	erdpy contract build ./test/contracts/promises
	erdpy contract build ./test/contracts/promises-train
	erdpy contract build ./test/contracts/promises-tracking
	erdpy contract build ./test/contracts/signatures
	erdpy contract build ./test/contracts/timelocks
	erdpy contract build ./test/contracts/upgrader-fromanother-contract

build-delegation:
ifndef SANDBOX
	$(error SANDBOX variable is undefined)
endif
	rm -rf ${SANDBOX}/sc-delegation-rs
	git clone --depth=1 --branch=master https://github.com/multiversx/sc-delegation-rs.git ${SANDBOX}/sc-delegation-rs
	rm -rf ${SANDBOX}/sc-delegation-rs/.git
	erdpy contract build ${SANDBOX}/sc-delegation-rs
	erdpy contract test --directory="tests" ${SANDBOX}/sc-delegation-rs
	cp ${SANDBOX}/sc-delegation-rs/output/delegation.wasm ./test/delegation/delegation.wasm


build-dns:
ifndef SANDBOX
	$(error SANDBOX variable is undefined)
endif
	rm -rf ${SANDBOX}/sc-dns-rs
	git clone --depth=1 --branch=master https://github.com/multiversx/sc-dns-rs.git ${SANDBOX}/sc-dns-rs
	rm -rf ${SANDBOX}/sc-dns-rs/.git
	erdpy contract build ${SANDBOX}/sc-dns-rs
	erdpy contract test --directory="tests" ${SANDBOX}/sc-dns-rs
	cp ${SANDBOX}/sc-dns-rs/output/dns.wasm ./test/dns/dns.wasm


build-sc-examples:
ifndef SANDBOX
	$(error SANDBOX variable is undefined)
endif
	rm -rf ${SANDBOX}/sc-examples

	erdpy contract new --template=erc20-c --directory ${SANDBOX}/sc-examples erc20-c
	erdpy contract build ${SANDBOX}/sc-examples/erc20-c
	cp ${SANDBOX}/sc-examples/erc20-c/output/wrc20.wasm ./test/erc20/contracts/erc20-c.wasm


build-sc-examples-rs:
ifndef SANDBOX
	$(error SANDBOX variable is undefined)
endif
	rm -rf ${SANDBOX}/sc-examples-rs
	
	erdpy contract new --template=simple-coin --directory ${SANDBOX}/sc-examples-rs simple-coin
	erdpy contract new --template=adder --directory ${SANDBOX}/sc-examples-rs adder
	erdpy contract build ${SANDBOX}/sc-examples-rs/adder
	erdpy contract build ${SANDBOX}/sc-examples-rs/simple-coin
	erdpy contract test ${SANDBOX}/sc-examples-rs/adder
	erdpy contract test ${SANDBOX}/sc-examples-rs/simple-coin
	cp ${SANDBOX}/sc-examples-rs/adder/output/adder.wasm ./test/adder/adder.wasm
	cp ${SANDBOX}/sc-examples-rs/simple-coin/output/simple-coin.wasm ./test/erc20/contracts/simple-coin.wasm

lint-install:
ifeq (,$(wildcard test -f bin/golangci-lint))
	@echo "Installing golint"
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s
endif

run-lint:
	@echo "Running golint"
	bin/golangci-lint run --max-issues-per-linter 0 --max-same-issues 0 --timeout=2m

lint: lint-install run-lint
