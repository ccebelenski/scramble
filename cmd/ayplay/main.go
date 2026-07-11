// Command ayplay renders an .ayl AY register log through the dual-AY synthesiser
// core (internal/ay + internal/snd). It is the audition/debug tool for the sound
// thread (DESIGN.md §7.2/§7.5) and the numerical-verification path used by the
// orchestrator.
//
//	ayplay [-wav out.wav] [-dur seconds] file.ayl
//
// The WAV path (16-bit PCM mono 48 kHz, no external dependencies) is ALWAYS
// available, including on this headless box. Real-time speaker playback via
// ebitengine/oto is compiled in only with the build tag:
//
//	go build -tags audio ./cmd/ayplay     # workstation, needs ALSA/PipeWire
//	go build ./cmd/ayplay                 # headless, WAV-only
//
// With no -wav on a non-audio build, ayplay reports that it cannot play and asks
// for -wav or a -tags audio build.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ccebelenski/scramble/internal/ay"
	"github.com/ccebelenski/scramble/internal/snd"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ayplay:", err)
		os.Exit(1)
	}
}

func run() error {
	wavPath := flag.String("wav", "", "render to this WAV file (16-bit PCM mono 48kHz) instead of playing")
	dur := flag.Float64("dur", 0, "render duration in seconds (default: script length + 1s tail)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: ayplay [-wav out.wav] [-dur seconds] file.ayl")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		return fmt.Errorf("expected exactly one .ayl file")
	}

	script, err := snd.LoadAYL(flag.Arg(0))
	if err != nil {
		return err
	}

	// Total output samples: explicit -dur, else script end + 1s tail (min 0.5s).
	var totalSamples int
	if *dur > 0 {
		totalSamples = int(*dur * ay.OutRate)
	} else {
		endSec := float64(script.EndUS())/1e6 + 1.0
		if endSec < 0.5 {
			endSec = 0.5
		}
		totalSamples = int(endSec * ay.OutRate)
	}
	if totalSamples < 1 {
		totalSamples = 1
	}

	core := ay.NewCore()
	sched := snd.NewScheduler(core, script.Writes)

	if *wavPath != "" {
		samples := make([]int16, totalSamples)
		for i := range samples {
			samples[i] = sched.Next()
		}
		if err := writeWAV(*wavPath, samples, ay.OutRate); err != nil {
			return err
		}
		fmt.Printf("wrote %s: %d samples, %.2fs, mono 16-bit @ %d Hz (%d writes)\n",
			*wavPath, len(samples), float64(len(samples))/ay.OutRate, ay.OutRate, len(script.Writes))
		return nil
	}

	// No WAV requested: attempt real-time playback (guarded by the audio tag).
	return playRealtime(sched, totalSamples)
}
