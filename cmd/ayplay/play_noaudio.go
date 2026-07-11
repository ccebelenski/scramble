//go:build !audio

package main

import (
	"fmt"

	"github.com/ccebelenski/scramble/internal/snd"
)

// playRealtime is the no-audio fallback compiled on boxes without an audio
// device (the default build). Speaker output requires ebitengine/oto and its
// system libraries, which are pulled in only with `-tags audio`. Here we tell
// the user how to get sound.
func playRealtime(_ *snd.Scheduler, _ int) error {
	return fmt.Errorf("built without audio support: render with -wav out.wav, " +
		"or rebuild for a machine with an audio device using `go build -tags audio ./cmd/ayplay`")
}
