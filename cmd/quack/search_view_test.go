package main

import (
	"strings"
	"testing"
	"unicode"
)

func TestSearchExcerptContext(t *testing.T) {
	// Uppercase marks the highlighted occurrence in a 24-column row.
	for _, tc := range []struct{ line, want string }{
		{"open HIT then hit elsewhere", "open HIT then hit elsew…"},
		{"open hit then HIT elsewhere", "open hit then HIT elsew…"},
		{"src/go/mod/trees/HIT.message(info)", "…trees/HIT.message(info)"},
		{"tools/libs/HIT_remote.go the ssh form", "…libs/HIT_remote.go the…"},
		{"…foo bar HIT ends", "…foo bar HIT ends"},
	} {
		p := painter{palette: &themes[0], scale: 1, clip: box{w: 240, h: 24}}
		v := result{preview: strings.ToLower(tc.line), previewAt: strings.Index(tc.line, "HIT"), length: 3}
		p.ui.glyphs = make(map[rune]glyph)
		for _, r := range v.preview + "…" {
			p.ui.glyphs[r] = glyph{at: box{x: int(r), w: 8, h: 10}, advance: 8}
		}
		p.strong.glyphs = p.ui.glyphs
		p.drawExcerpt(v, 0, 8, 24*8)
		var got []rune
		for _, q := range p.list {
			r := rune(q.u)
			if q.color == p.searchHit {
				r = unicode.ToUpper(r)
			}
			got = append(got, r)
		}
		if string(got) != tc.want {
			t.Errorf("%q: got %q, want %q", tc.line, string(got), tc.want)
		}
	}
}
