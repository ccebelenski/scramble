# Terminal Scramble — build/test/vet/run. Binaries land in ./bin/.
GO      ?= go
BIN     := bin
PKGS    := ./...

.PHONY: all build test vet race bench run framedump ayplay ayplay-audio soundlog clean tidy

all: vet test build

build: ayplay soundlog
	@mkdir -p $(BIN)
	$(GO) build -o $(BIN)/scramble ./cmd/scramble
	$(GO) build -o $(BIN)/framedump ./cmd/framedump

# soundlog: the S2 sound-capture harness (headless Z80 + AY recorders -> .ayl).
# No audio device / ALSA needed; needs a git-ignored roms/ only at run time.
soundlog:
	@mkdir -p $(BIN)
	$(GO) build -o $(BIN)/soundlog ./cmd/soundlog

# ayplay: renders an .ayl register log to WAV (always builds; no audio device
# needed). Real-time speaker playback requires the audio tag + oto system libs.
ayplay:
	@mkdir -p $(BIN)
	$(GO) build -o $(BIN)/ayplay ./cmd/ayplay

# ayplay-audio: workstation build with live playback via ebitengine/oto v3.
# Needs ALSA/PipeWire dev tooling (pkg-config + libasound). NOT buildable on the
# headless dev VM — use `make ayplay` (WAV) there.
ayplay-audio:
	@mkdir -p $(BIN)
	$(GO) build -tags audio -o $(BIN)/ayplay-audio ./cmd/ayplay

test:
	$(GO) test $(PKGS)

# internal/soundboard must implement github.com/remogatto/z80's MemoryAccessor
# interface, whose mandated ReadByte/WriteByte(uint16) methods trip vet's
# stdmethods heuristic (it expects io.ByteReader/Writer signatures). We can't
# rename them without breaking the interface, so stdmethods is disabled for that
# one package only; every other check runs everywhere.
vet:
	$(GO) vet `$(GO) list $(PKGS) | grep -v /internal/soundboard`
	$(GO) vet -stdmethods=false ./internal/soundboard/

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
