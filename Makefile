# Terminal Scramble — build/test/vet/run. Binaries land in ./bin/.
GO      ?= go
BIN     := bin
PKGS    := ./...

.PHONY: all build test vet run clean tidy

all: vet test build

build:
	@mkdir -p $(BIN)
	$(GO) build -o $(BIN)/scramble ./cmd/scramble

test:
	$(GO) test $(PKGS)

vet:
	$(GO) vet $(PKGS)

# Run the M0 demo directly (needs a real terminal ≥ 224x129).
run:
	$(GO) run ./cmd/scramble

tidy:
	$(GO) mod tidy

clean:
	rm -rf $(BIN)
