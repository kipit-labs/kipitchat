BIN := bin/kipitchat
VERSION ?= $(shell cat VERSION 2>/dev/null || echo dev)
export CGO_ENABLED := 0
# Only goes up: raise it when coverage does.
COVERAGE_FLOOR := 94.0
GOLANGCI_LINT_VERSION := v2.15.0
PLAYWRIGHT_VERSION = $(shell node -p "require('./web/node_modules/@playwright/test/package.json').version")
DEV_ENV := KIPITCHAT_ADDR=:8080 KIPITCHAT_DATA_DIR=./data KIPITCHAT_LOG_LEVEL=debug KIPITCHAT_APP_URL=http://localhost:5173

.PHONY: all build ui ui-stub dev-api dev-web demo test cover e2e e2e-demo bench-memory lint docker clean

all: build

ui:
	cd web && pnpm install --frozen-lockfile && pnpm build

# go:embed needs web/dist to exist; stub it when the UI hasn't been built.
ui-stub:
	@test -f web/dist/index.html || (mkdir -p web/dist && \
		echo '<!doctype html><p>UI not built. Run <code>make ui</code> or use the Vite dev server.</p>' > web/dist/index.html)

build: ui
	go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o $(BIN) ./cmd/kipitchat

# Go API on :8080; run `make dev-web` alongside for the Vite dev server on :5173 (proxies /api).
dev-api: ui-stub
	$(DEV_ENV) go run ./cmd/kipitchat

dev-web:
	cd web && pnpm dev

# The website's demo's server, for the browser: web's `pnpm pages` puts it in web/pages/demo.
demo:
	mkdir -p web/src/demo/gen
	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o web/src/demo/gen/server.wasm ./cmd/kipitchat
	gzip -9 -n -c web/src/demo/gen/server.wasm > web/src/demo/gen/server.bin
	rm web/src/demo/gen/server.wasm
	cp -f "$$(go env GOROOT)/lib/wasm/wasm_exec.js" web/src/demo/gen/

# The website as published, its demo opened in WebKit, Chromium and Firefox.
e2e-demo: build demo
	cd web && pnpm pages
	docker run --rm --network host --add-host localhost:::1 --ipc host -u $$(id -u):$$(id -g) -e HOME=/tmp -e CI -e E2E_PORT \
		-v $(CURDIR):$(CURDIR) -w $(CURDIR)/web mcr.microsoft.com/playwright:v$(PLAYWRIGHT_VERSION)-noble \
		node_modules/.bin/playwright test -c playwright.demo.config.ts $(ARGS)

test: ui-stub
	go test ./...
	cd web && pnpm test

# Every Go test with the race detector and coverage of internal/; fails under COVERAGE_FLOOR.
cover: ui-stub
	CGO_ENABLED=1 go test -race -coverpkg=./internal/... -coverprofile=cover.out ./...
	@go tool cover -func=cover.out | awk -v floor=$(COVERAGE_FLOOR) '/^total:/ { sub("%", "", $$3); print "coverage " $$3 "% (floor " floor "%)"; if ($$3 + 0 < floor) exit 1 }'

# UI tests in real browsers (WebKit at phone size, Chromium desktop), in Playwright's image: no browser to install.
# localhost needs its ::1 in the hosts file: without it, the IPv6 address is asked of the network's DNS, which may name
# another machine, tried for 3 s.
e2e: build
	docker run --rm --network host --add-host localhost:::1 --ipc host -u $$(id -u):$$(id -g) -e HOME=/tmp -e CI -e E2E_PORT \
		-v $(CURDIR):$(CURDIR) -w $(CURDIR)/web mcr.microsoft.com/playwright:v$(PLAYWRIGHT_VERSION)-noble \
		node_modules/.bin/playwright test $(ARGS)

# The server's memory (docs/design.md, Memory budgets): the whole server in a process of its own idle, with 1 000
# sockets and fanning messages out to them; the hub's 1 000 idle sockets; a voice channel of 25 people. Linux (/proc).
bench-memory: ui-stub
	KIPITCHAT_BENCH_MEMORY=1 go test -count=1 -v -run '^TestServerMemory$$' ./cmd/kipitchat
	go test -run - -bench IdleSockets ./internal/delivery/ws
	go test -run - -bench VoiceRoom -benchtime 1x ./internal/infrastructure/sfu

# gofmt, vet, the layer rules and file length (.golangci.yml), oxlint, types.
lint: ui-stub
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run
	cd web && pnpm lint && pnpm exec tsc -b

docker:
	docker build --build-arg VERSION=$(VERSION) -t kipitchat -t ghcr.io/kipit-labs/kipitchat:dev .

clean:
	rm -rf bin web/dist
