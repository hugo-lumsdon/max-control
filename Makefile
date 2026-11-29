.PHONY: build release test format check
build:
	go run ./scripts/build.go
release:
	go run ./scripts/build.go --all

test:
	go test -race ./...
	cd web && npm test

format:
	gofmt -w cmd internal scripts
	cd web && npm run format

check: test
	cd web && npm run check && npm run format:check
	go vet ./...
