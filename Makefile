SHELL := /bin/bash
export PATH := $(CURDIR)/build/tools:$(CURDIR)/.tools/go1.27.3/go/bin:$(CURDIR)/.tools/bin:$(PATH)
export GOTOOLCHAIN := local
export GOPROXY := off
export GOSUMDB := off
export GOFLAGS := -mod=readonly

.PHONY: part1-harness test-part1-desktop test-vault-helper test-production-vault test-vault-read-race
.PHONY: daemon-build tools-check bindings assets gofmt-check architecture-check check check-front check-go check-race check-race-shard ci-package test-integration build package test-desktop run test-visual test-scroll icon-check test-dev

tools-check:
	bash scripts/build/tools-check.sh
bindings:
	bash scripts/build/bindings.sh
assets: bindings
	npm --prefix frontend run build
gofmt-check:
	@test -z "$$(gofmt -l main.go internal cmd quality)" || (gofmt -l main.go internal cmd quality; exit 1)
architecture-check: assets
	go run ./quality/architecture/architecture.go
	node quality/architecture/architecture-frontend.mjs
# check = check-front + check-go + check-race.
check: check-front check-go check-race
check-front: tools-check assets gofmt-check architecture-check
	staticcheck -tags gtk3 ./...
	npm --prefix frontend run format:check
	npm --prefix frontend run lint
	# assets already runs build = tsc --noEmit + Vite; no source mutates below it.
	npm --prefix frontend run test -- --run
check-go: tools-check assets
	go vet -tags gtk3 ./...
	go test -p 1 -tags gtk3 ./...
# orçamento de tempo é medido no go test normal; sob -race só se procura corrida
# (storage soma ~610 s sob -race em 4 núcleos, 17/11: teto de 20 min, não 10)
RACE_SKIP := ^(TestIPCListsAndBulkUpdatesFiveHundredDevices|TestAllInventoryProjectionKeepsDetailOutsideTheRefreshFrame|TestImportIPCPreviewAndConfirmFiveHundred|TestImportPersistsFiveHundredWithinBudget|TestL06T2BasePublicationReclaimsMaterialSeriesWithinBudget|TestPresentationBrandMaximumRealIPC|TestEnlaceFillsOnlyTheRemainingInventoryCapacity|TestSessionHistoryAllDrops100kWithinBudget|TestInspectDBStatsCountsMillionRowsWithoutPublishingValues|TestMonitoringSeriesBackfillTimingAndDiskBudget|TestAceiteColetor3ASeriesReadsWhileWriterHoldsCompany)$$
RACE_PKGS ?= ./...
RACE_RUN ?=
check-race: assets
	go test -race -timeout 20m -tags gtk3 -skip '$(RACE_SKIP)' $(if $(RACE_RUN),-run '$(RACE_RUN)') $(RACE_PKGS)
# fatia de -race sem frontend nem Wails: só pacotes que não embutem frontend/dist
check-race-shard:
	go test -race -timeout 20m -tags gtk3 -skip '$(RACE_SKIP)' $(if $(RACE_RUN),-run '$(RACE_RUN)') $(RACE_PKGS)
test-integration: daemon-build
	go test -count=1 -v -tags gtk3 ./internal/adapters/ipc -run TestIntegration
	python3 scripts/desktop/test-process.py
daemon-build: assets
	mkdir -p build/bin
	go build -trimpath -tags gtk3 -o build/bin/infradesktopd ./cmd/infradesktopd
	go build -trimpath -tags gtk3 -o build/bin/infranet-inspect ./cmd/infranet-inspect
	go build -trimpath -tags gtk3 -o build/bin/infranet-inspect-mcp ./cmd/infranet-inspect-mcp
	go build -trimpath -tags gtk3 -o build/bin/infranet-ai-mcp ./cmd/infranet-ai-mcp

build: tools-check daemon-build package-collector
	installer_sum=$$(sha256sum packaging/linux/install-collector | cut -d ' ' -f 1) && \
	collector_sum=$$(sha256sum build/infradesktop-coletor_$$(cat VERSION)_amd64.deb | cut -d ' ' -f 1) && \
	go build -trimpath -tags "production gtk3" -o build/bin/infradesktop \
		-ldflags="-s -w -X infradesktop/internal/adapters/collectorssh.bundledInstallerSHA256=$$installer_sum \
		-X infradesktop/internal/adapters/collectorssh.bundledCollectorSHA256=$$collector_sum" .
package: build
	python3 scripts/build/package.py

.PHONY: package-collector
package-collector:
	mkdir -p build/bin
	go build -trimpath -tags collector_headless -o build/bin/infradesktopd-collector ./cmd/infradesktopd
	go build -trimpath -tags collector_headless -o build/bin/infranet-inspect-collector ./cmd/infranet-inspect
	python3 packaging/linux/package-collector.py

install-test: package
	python3 packaging/linux/install-test.py

test-desktop:
	xvfb-run -a -s "-screen 0 2000x1700x24 -nolisten tcp" python3 scripts/desktop/test-desktop.py
	python3 scripts/desktop/test-window-fit.py

run: build
	python3 scripts/dev/run-dev.py

test-visual: test-layout

test-scroll:
	node scripts/visual/test-scroll.mjs

icon-check:
	python3 scripts/build/generate-infradesktop-icon.py --check

test-dev:
	xvfb-run -a -s "-screen 0 2000x1700x24 -nolisten tcp" python3 scripts/dev/test-dev.py

# Separate uninstalled daemon: explicit test key provider cannot be a fallback in
# the production daemon produced by `build` and packaged by `package`.
part1-harness:
	mkdir -p build/bin
	go build -trimpath -tags gtk3 -ldflags '-X infradesktop/internal/composition.devVaultEnabled=true' -o build/bin/infradesktopd-part1-test ./cmd/infradesktopd
	go build -trimpath -o build/bin/part1-ssh-fixture ./scripts/desktop/part1-fixture

test-part1-desktop: build part1-harness
	xvfb-run -a -s "-screen 0 2000x1700x24 -nolisten tcp" python3 scripts/desktop/test-part1-desktop.py

test-vault-helper:
	python3 scripts/desktop/test-vault-provision.py

test-production-vault: build
	python3 scripts/desktop/test-production-vault.py

test-vault-read-race:
	python3 scripts/desktop/test-vault-read-race.py

.PHONY: quality ci
ci: tools-check assets quality check ci-package
# parte de empacotamento e processo do ci, rodada em job próprio no CI
ci-package: tools-check test-integration package test-vault-helper test-production-vault test-vault-read-race

quality:
	@test -d frontend/dist || (echo "rode make assets"; exit 1)
	bash quality/run.sh

.PHONY: test-layout
test-layout:
	node scripts/visual/test-layout.mjs
