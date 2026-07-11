//go:build audio

package main

import (
	"io"
	"time"

	"github.com/ebitengine/oto/v3"

	"github.com/ccebelenski/scramble/internal/ay"
	"github.com/ccebelenski/scramble/internal/snd"
)

// schedReader adapts a snd.Scheduler into an io.Reader of little-endian signed
// 16-bit mono PCM, emitting exactly total samples then EOF. oto pulls from this
// in its own callback goroutine (DESIGN.md §7.5: all register scheduling happens
// in the audio pull path).
type schedReader struct {
	sched *snd.Scheduler
	left  int  // samples remaining
	hi    bool // pending high byte
	pend  byte
}

func (r *schedReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if r.hi {
			p[n] = r.pend
			r.hi = false
			n++
			continue
		}
		if r.left == 0 {
			if n == 0 {
				return 0, io.EOF
			}
			return n, nil
		}
		s := uint16(r.sched.Next())
		r.left--
		p[n] = byte(s) // low byte
		n++
		r.pend = byte(s >> 8)
		r.hi = true
	}
	return n, nil
}

// playRealtime streams the scheduled synthesis to the default audio device via
// oto v3 (48 kHz, mono, signed 16-bit) and blocks until playback finishes.
func playRealtime(sched *snd.Scheduler, total int) error {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   ay.OutRate,
		ChannelCount: 1,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return err
	}
	<-ready

	player := ctx.NewPlayer(&schedReader{sched: sched, left: total})
	player.Play()
	for player.IsPlaying() {
		time.Sleep(10 * time.Millisecond)
	}
	if err := player.Err(); err != nil {
		player.Close()
		return err
	}
	return player.Close()
}
