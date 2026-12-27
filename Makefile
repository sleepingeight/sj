.PHONY: fmt fmt-check lint test charts check

fmt:
	golangci-lint fmt

fmt-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	golangci-lint fmt --diff

lint:
	golangci-lint run

test:
	go test ./... -count=1

charts:
	python3 scripts/benchcharts.py

check: fmt-check lint test
