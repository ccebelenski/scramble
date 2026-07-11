package snd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Write is a single timestamped AY register write parsed from a .ayl log
// (DESIGN.md §7.3). TimeUS is microseconds since command injection.
type Write struct {
	TimeUS uint64
	Chip   uint8 // 0 or 1
	Reg    uint8 // 0..15
	Val    uint8
}

// Script is a parsed .ayl effect log: the header key=value pairs (from the
// leading "# ..." comment convention) plus the time-ordered register writes.
type Script struct {
	Header map[string]string
	Writes []Write
}

// EndUS returns the timestamp of the last write, or 0 if the script is empty.
func (s *Script) EndUS() uint64 {
	if len(s.Writes) == 0 {
		return 0
	}
	return s.Writes[len(s.Writes)-1].TimeUS
}

// ParseAYL parses a .ayl register log. Format (DESIGN.md §7.3):
//
//	# scramble cmd=0x04 name=bomb-drop ...   (comment/header lines)
//	# columns: time_us chip reg value
//	0        0 7 0x38
//	1667     0 0 0xA0
//
// Blank lines and '#' comment lines are ignored, except that key=value tokens in
// comment lines are collected into Header. Data lines are four whitespace-
// separated fields: time_us, chip, reg, value. Numeric fields accept decimal or
// 0x-prefixed hex. Writes are stably sorted by timestamp (preserving intra-
// timestamp order, which is significant, e.g. period low before high).
func ParseAYL(r io.Reader) (*Script, error) {
	s := &Script{Header: map[string]string{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		if strings.HasPrefix(text, "#") {
			for _, tok := range strings.Fields(strings.TrimPrefix(text, "#")) {
				if k, v, ok := strings.Cut(tok, "="); ok && k != "" {
					s.Header[k] = v
				}
			}
			continue
		}
		// Strip a trailing inline comment ("value  # note") before parsing.
		if i := strings.IndexByte(text, '#'); i >= 0 {
			text = strings.TrimSpace(text[:i])
			if text == "" {
				continue
			}
		}
		fields := strings.Fields(text)
		if len(fields) != 4 {
			return nil, fmt.Errorf("line %d: want 4 fields (time_us chip reg value), got %d: %q", line, len(fields), text)
		}
		tus, err := parseUint(fields[0], 64)
		if err != nil {
			return nil, fmt.Errorf("line %d: bad time_us %q: %w", line, fields[0], err)
		}
		chip, err := parseUint(fields[1], 8)
		if err != nil || chip > 1 {
			return nil, fmt.Errorf("line %d: bad chip %q (want 0 or 1)", line, fields[1])
		}
		reg, err := parseUint(fields[2], 8)
		if err != nil || reg > 15 {
			return nil, fmt.Errorf("line %d: bad reg %q (want 0..15)", line, fields[2])
		}
		val, err := parseUint(fields[3], 16)
		if err != nil || val > 255 {
			return nil, fmt.Errorf("line %d: bad value %q (want 0..255)", line, fields[3])
		}
		s.Writes = append(s.Writes, Write{
			TimeUS: tus,
			Chip:   uint8(chip),
			Reg:    uint8(reg),
			Val:    uint8(val),
		})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(s.Writes, func(i, j int) bool {
		return s.Writes[i].TimeUS < s.Writes[j].TimeUS
	})
	return s, nil
}

// LoadAYL reads and parses a .ayl file from disk.
func LoadAYL(path string) (*Script, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseAYL(f)
}

// parseUint accepts decimal or 0x-prefixed hex (any case) and range-checks
// against bitSize.
func parseUint(s string, bitSize int) (uint64, error) {
	base := 10
	t := s
	if len(t) > 2 && (t[0:2] == "0x" || t[0:2] == "0X") {
		base = 16
		t = t[2:]
	}
	return strconv.ParseUint(t, base, bitSize)
}
