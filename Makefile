# Terminal Scramble — build/test/vet/run. Binaries land in ./bin/.
GO      ?= go
BIN     := bin
PKGS    := ./...

.PHONY: all build test vet race bench run framedump clean tidy

all: vet test build

build:
	@mkdir -p $(BIN)
	$(GO) build -o $(BIN)/scramble ./cmd/scramble
	$(GO) build -o $(BIN)/framedump ./cmd/framedump

test:
	$(GO) test $(PKGS)

vet:
	$(GO) vet $(PKGS)

# Race-detector run of the whole suite.
race:
	$(GO) test -race $(PKGS)

# Renderer benchmarks: bytes/frame + ns/frame for full-change vs sparse frames.
bench:
	$(GO) test -bench=. -benchmem -run=^$$ ./internal/term

# Run the M1 demo directly (needs a real terminal ≥ 224x129).
run:
	$(GO) run ./cmd/scramble

# Render the static M1 mock frame to a PPM for human inspection, and print its
# golden hash (DESIGN.md §9).
framedump:
	$(GO) run ./cmd/framedump -o mockframe.ppm

tidy:
	$(GO) mod tidy

clean:
	rm -rf $(BIN)
