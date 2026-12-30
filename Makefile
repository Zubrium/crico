SHELL := /bin/sh
VERSION ?= dev
FUZZTIME ?= 3s
.PHONY: build check validate lint test coverage coverage-e2e coverage-integration race fuzz contract-test integration e2e docs docs-dev release package
build:
	@mkdir -p bin
	go build -ldflags "-s -w -X main.version=$(VERSION)" -o bin/crico ./cli/presentation/crico
	go build -ldflags "-s -w" -o bin/demo-service ./sdk/presentation/demo-service

check: validate lint coverage integration e2e docs

integration:
	cd tests/integration && GOWORK=off go test ./...

coverage-integration:
	cd tests/integration && GOWORK=off go test -covermode=atomic -coverpkg=github.com/Zubrium/crico/cli/...,github.com/Zubrium/crico/sdk/... -coverprofile=coverage.out ./...
validate: contract-test
	python3 scripts/check-architecture.py
	python3 scripts/check_skills.py
	python3 -B scripts/test_release.py
	cmp LICENSE sdk/LICENSE
	cmp LICENSE cli/LICENSE
	npm run validate

contract-test:
	node scripts/contracts.mjs
	python3 scripts/check-compatibility.py

lint:
	@test -z "$$(gofmt -l sdk cli)" || { gofmt -l sdk cli; exit 1; }
	go vet ./sdk/... ./cli/...

test:
	@set -e; for m in sdk cli; do (cd $$m && GOWORK=off go test -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...); done

coverage: test coverage-e2e coverage-integration
	python3 -B scripts/test_coverage.py
	python3 scripts/coverage.py

coverage-e2e:
	@set -e; dir=$$(mktemp -d); trap 'rm -rf "$$dir"' EXIT; mkdir -p bin; \
	go build -cover -coverpkg=github.com/Zubrium/crico/cli/... -o bin/crico ./cli/presentation/crico; \
	go build -cover -coverpkg=github.com/Zubrium/crico/sdk/... -o bin/demo-service ./sdk/presentation/demo-service; \
	GOCOVERDIR="$$dir" sh tests/e2e/basic.sh; \
	go tool covdata textfmt -i="$$dir" -o=tests/e2e/coverage.out

race:
	go test -race ./sdk/... ./cli/...

fuzz:
	go test ./sdk/application -run='^$$' -fuzz=FuzzRequest -fuzztime=$(FUZZTIME) -parallel=2
	go test ./cli/infrastructure/config -run='^$$' -fuzz=FuzzLoad -fuzztime=$(FUZZTIME) -parallel=2

e2e: build
	sh tests/e2e/basic.sh
	sh tests/e2e/multi.sh
	python3 scripts/check_docs.py

docs:
	npm run docs

docs-dev:
	npm run docs:dev

release: check
	sh scripts/package.sh "$(VERSION)"

package:
	sh scripts/package.sh "$(VERSION)"
