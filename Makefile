GO ?= go
VERSION ?= dev
FLAGS := -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$(VERSION)"
.DEFAULT_GOAL := build
.PHONY: panel panel-check
panel:
	cd frontend && npm ci --ignore-scripts --no-fund --no-audit && npm run build
panel-check:
	cd frontend && npm ci --ignore-scripts --no-fund --no-audit && npm run check

.PHONY: build test verify smoke linux linux-amd64 linux-arm64 linux-armv7 docker
build:
	CGO_ENABLED=0 $(GO) build $(FLAGS) -o bin/hopaxis ./cmd/hopaxis
test:
	$(GO) test -count=1 -timeout=25m ./...
verify:
	$(GO) vet ./...
	$(GO) test -race -p 3 -count=1 -timeout=35m ./...
smoke: build
	python3 scripts/smoke.py bin/hopaxis
linux: linux-amd64 linux-arm64 linux-armv7
linux-amd64 linux-arm64 linux-armv7:
	CGO_ENABLED=0 GOOS=linux GOARCH=$(subst armv7,arm,$(patsubst linux-%,%,$@)) GOARM=7 $(GO) build $(FLAGS) -o bin/hopaxis-$@ ./cmd/hopaxis
	CGO_ENABLED=0 GOOS=linux GOARCH=$(subst armv7,arm,$(patsubst linux-%,%,$@)) GOARM=7 $(GO) build $(FLAGS) -o bin/hopaxis-claim-$@ ./cmd/hopaxis-claim
	CGO_ENABLED=0 GOOS=linux GOARCH=$(subst armv7,arm,$(patsubst linux-%,%,$@)) GOARM=7 $(GO) build $(FLAGS) -o bin/hopaxis-archive-$@ ./cmd/hopaxis-archive
docker:
	docker build --build-arg VERSION=$(VERSION) -t hopaxis:$(VERSION) .
