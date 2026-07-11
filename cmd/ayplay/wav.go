package main

import (
	"bufio"
	"encoding/binary"
	"os"
)

// writeWAV writes mono 16-bit PCM samples as a canonical RIFF/WAVE file. No
// external dependencies (DESIGN.md §7.5): the 44-byte header is emitted by hand.
func writeWAV(path string, samples []int16, sampleRate int) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()

	w := bufio.NewWriter(f)

	const (
		numChannels   = 1
		bitsPerSample = 16
	)
	byteRate := sampleRate * numChannels * bitsPerSample / 8
	blockAlign := numChannels * bitsPerSample / 8
	dataBytes := len(samples) * bitsPerSample / 8

	le := binary.LittleEndian
	put32 := func(v uint32) {
		var b [4]byte
		le.PutUint32(b[:], v)
		w.Write(b[:])
	}
	put16 := func(v uint16) {
		var b [2]byte
		le.PutUint16(b[:], v)
		w.Write(b[:])
	}

	// RIFF header.
	w.WriteString("RIFF")
	put32(uint32(36 + dataBytes)) // ChunkSize
	w.WriteString("WAVE")
	// fmt subchunk.
	w.WriteString("fmt ")
	put32(16)                 // Subchunk1Size (PCM)
	put16(1)                  // AudioFormat = PCM
	put16(numChannels)        // NumChannels
	put32(uint32(sampleRate)) // SampleRate
	put32(uint32(byteRate))   // ByteRate
	put16(uint16(blockAlign)) // BlockAlign
	put16(bitsPerSample)      // BitsPerSample
	// data subchunk.
	w.WriteString("data")
	put32(uint32(dataBytes))
	for _, s := range samples {
		put16(uint16(s))
	}
	return w.Flush()
}
