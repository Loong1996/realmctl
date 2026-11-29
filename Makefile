.PHONY: test build linux-amd64 linux-arm64 linux-armv7

test:
	CGO_ENABLED=0 go test ./...

build:
	CGO_ENABLED=0 go build -trimpath -o bin/realmctl ./cmd/realmctl

linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/realmctl-linux-amd64 ./cmd/realmctl

linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o bin/realmctl-linux-arm64 ./cmd/realmctl

linux-armv7:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o bin/realmctl-linux-armv7 ./cmd/realmctl
