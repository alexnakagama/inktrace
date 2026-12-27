.PHONY: build test fmt lint verify dist

build:
	go build -o bin/inktrace ./cmd/inktrace

test:
	go test ./...

fmt:
	gofmt -w .

lint:
	@files="$$(gofmt -l .)" || exit 1; \
	if [ -n "$$files" ]; then echo "needs gofmt:"; echo "$$files"; exit 1; fi
	go vet ./...

verify: lint test build

dist:
	bash scripts/dist.sh
