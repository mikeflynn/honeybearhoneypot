package honeypot

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTrimLines(t *testing.T) {
	cases := []struct {
		in    string
		limit int
		want  string
	}{
		{"a\nb\nc", 5, "a\nb\nc"},
		{"a\nb\nc", 3, "a\nb\nc"},
		{"a\nb\nc", 2, "b\nc"},
		{"a\nb\nc\n", 2, "c\n"},
		{"abc", 1, "abc"},
		{"", 3, ""},
		{"a\nb", 0, ""},
	}
	for _, c := range cases {
		if got := trimLines(c.in, c.limit); got != c.want {
			t.Errorf("trimLines(%q, %d) = %q, want %q", c.in, c.limit, got, c.want)
		}
	}
}

func TestAppendOutputIsBounded(t *testing.T) {
	m := &model{height: 40}
	for i := range 5000 {
		m.appendOutput(fmt.Sprintf("line %d\n", i))
	}
	if n := strings.Count(m.output, "\n"); n > maxOutputLines {
		t.Fatalf("output kept %d lines, want <= %d", n, maxOutputLines)
	}
	if !strings.HasSuffix(m.output, "line 4999\n") {
		t.Fatalf("most recent output was dropped: %q", m.output[len(m.output)-20:])
	}

	// Tall terminals keep at least two screens of scrollback.
	tall := &model{height: 400}
	for i := range 5000 {
		tall.appendOutput(fmt.Sprintf("line %d\n", i))
	}
	// 800 lines where the last (after the trailing '\n') is empty => 799 newlines.
	if n := strings.Count(tall.output, "\n"); n != 799 {
		t.Fatalf("tall terminal kept %d newlines, want 799", n)
	}
}

func TestAppendOutputBoundsLongLines(t *testing.T) {
	m := &model{width: 80, height: 24}
	huge := strings.Repeat("x", 10*maxOutputBytes) // one line, no newlines
	m.appendOutput("before\n")
	m.appendOutput(huge)
	if len(m.output) > maxOutputBytes {
		t.Fatalf("output is %d bytes, want <= %d", len(m.output), maxOutputBytes)
	}
	if !strings.HasSuffix(m.output, "xxxx") {
		t.Fatalf("most recent output was dropped")
	}
}

func TestTrimBytesDoesNotSplitEscapes(t *testing.T) {
	const csi = "\x1b[38;5;246m"
	const reset = "\x1b[0m"
	const osc = "\x1b]8;;http://x\x1b\\"
	s := "aaaa" + csi + "bbbb" + osc + "cc" + reset

	// [start, end) byte ranges of each escape sequence in s.
	type span struct{ start, end int }
	var seqs []span
	for _, seq := range []string{csi, osc, reset} {
		i := strings.Index(s, seq)
		seqs = append(seqs, span{i, i + len(seq)})
	}

	for limit := 1; limit <= len(s); limit++ {
		got := trimBytes(s, limit)
		if len(got) > limit {
			t.Fatalf("limit %d: got %d bytes", limit, len(got))
		}
		if !strings.HasSuffix(s, got) {
			t.Fatalf("limit %d: %q is not a suffix", limit, got)
		}
		cut := len(s) - len(got)
		for _, sp := range seqs {
			if cut > sp.start && cut < sp.end {
				t.Fatalf("limit %d: cut %d is inside escape [%d,%d): %q", limit, cut, sp.start, sp.end, got)
			}
		}
	}
}

func TestTrimBytesKeepsValidUTF8(t *testing.T) {
	s := strings.Repeat("🍯", 100)
	for limit := 1; limit <= len(s); limit++ {
		got := trimBytes(s, limit)
		if !utf8.ValidString(got) {
			t.Fatalf("limit %d: invalid utf8 %q", limit, got)
		}
	}
}
