SHELL := /bin/sh
VERSION ?= dev
FUZZTIME ?= 3s
.PHONY: build check validate lint test race fuzz e2e docs docs-dev release package
build:
	@mkdir -p bin
	cd cli && GOWORK=off go build -ldflags "-s -w -X main.version=$(VERSION)" -o ../bin/crico ./presentation/crico
check: validate lint test e2e docs
validate:
	python3 scripts/check-architecture.py
	python3 scripts/check_skills.py
	python3 -B scripts/test_release.py
	cmp LICENSE cli/LICENSE
	npm run validate
lint:
	@test -z "$$(gofmt -l cli)" || { gofmt -l cli; exit 1; }
	cd cli && GOWORK=off go vet ./...
test:
	cd cli && GOWORK=off go test ./...
race:
	cd cli && GOWORK=off go test -race ./...
fuzz:
	cd cli && GOWORK=off go test ./infrastructure/coreconfig -run='^$$' -fuzz=FuzzHCL -fuzztime=$(FUZZTIME) -parallel=2
e2e: build
	cd cli && GOWORK=off go test ./presentation/corecommand ./infrastructure/coreconfig ./application/coreconfig
	python3 scripts/check_docs.py
docs:
	npm run docs
docs-dev:
	npm run docs:dev
release: check
	sh scripts/package.sh "$(VERSION)"
package:
	sh scripts/package.sh "$(VERSION)"
