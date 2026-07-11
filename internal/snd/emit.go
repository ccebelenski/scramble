package snd

import (
	"bufio"
	"fmt"
	"io"
)

// WriteAYL emits a .ayl register log in the format ParseAYL reads (DESIGN.md
// §7.3): zero or more leading "# ..." header/comment lines followed by
// time-ordered "time_us chip reg value" data lines. It is the inverse of
// ParseAYL: for any []Write w and header lines, parsing WriteAYL's output yields
// the same writes in the same order (guaranteed by the round-trip test).
//
// header lines are emitted verbatim, each prefixed with "# " (a "# " already
// present is not doubled). writes are emitted in the given order — the caller is
// responsible for time-ordering them (a capture already produces monotonic
// timestamps). Values are written as 0x-prefixed hex; chip/reg/time as decimal,
// matching the canonical form in §7.3.
func WriteAYL(w io.Writer, header []string, writes []Write) error {
	bw := bufio.NewWriter(w)
	for _, h := range header {
		if len(h) >= 2 && h[0] == '#' && h[1] == ' ' {
			if _, err := fmt.Fprintln(bw, h); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(bw, "# %s\n", h); err != nil {
			return err
		}
	}
	for _, wr := range writes {
		if _, err := fmt.Fprintf(bw, "%d %d %d 0x%02X\n", wr.TimeUS, wr.Chip, wr.Reg, wr.Val); err != nil {
			return err
		}
	}
	return bw.Flush()
}
