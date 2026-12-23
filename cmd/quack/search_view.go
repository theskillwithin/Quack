package main

import (
	"path/filepath"
	"strconv"
	"strings"
)

func (a *app) drawSearchResult(view *resultList, i, mid int) {
	v := view.results[i]
	right := a.clip.w - 8
	baseline := mid + a.fileBaseline
	if view.quickResults && v.preview != "" {
		a.label(&a.files, 14, baseline, a.fitName(&a.files, v.preview, right-14), a.fg)
		return
	}
	if !view.quickResults && !v.group {
		left := 36
		if v.line > 0 {
			number := strconv.Itoa(v.line)
			width := a.width(&a.small, number)
			left = max(43, width+18)
			a.note(left-11-width, mid+4, number, a.dim)
		}
		a.drawExcerpt(v, left, mid+5, right)
		return
	}

	a.fileIcon(12, mid, v.path)
	color := a.fg
	if v.group {
		end := i + 1
		for end < len(view.results) && !view.results[end].group {
			end++
		}
		count := strconv.Itoa(end - i - 1)
		right -= a.width(&a.small, count)
		a.note(right, mid+4, count, a.dim)
		right -= 12
	} else {
		color, _ = a.treeColors(entry{name: v.path}, a.git.mark(v.path).kind)
	}

	const left = 36
	font := &a.files
	if v.group {
		font, baseline = &a.strong, mid+5
	}
	name := a.fitName(font, filepath.Base(v.path), right-left)
	// A repeated directory must never hide the distinguishing part of a filename.
	room := right - left - a.width(font, name) - 10
	if dir := filepath.Dir(v.path); dir != "." && room >= 40 {
		if a.width(&a.small, dir) > room {
			leaf := filepath.Base(dir)
			if leaf != dir {
				dir = "…" + string(filepath.Separator) + leaf
			}
			dir = a.fitName(&a.small, dir, room)
		}
		a.note(right-a.width(&a.small, dir), mid+4, dir, a.dim)
	}
	if view.quickResults && view.resultQuery != "" && subsequence(strings.ToLower(name), view.resultQuery) {
		a.drawQuickName(name, view.resultQuery, left, baseline, color)
	} else {
		a.label(font, left, baseline, name, color)
	}
}

// Quick Open accepts letters in order, even across gaps. Keep each display
// unit intact when the matching letter has combining marks or an emoji.
func (p *painter) drawQuickName(name, query string, x, baseline int, color ink) {
	start, last := 0, color
	for i := 0; i < len(name) && len(query) > 0; {
		n := nextUnit(name[i:])
		tint := color
		for _, r := range strings.ToLower(name[i : i+n]) {
			if rest, ok := strings.CutPrefix(query, string(r)); ok {
				query, tint = rest, p.searchHit
			}
		}
		// Draw letters of one color together to keep their spacing.
		if tint != last {
			x = p.label(&p.files, x, baseline, name[start:i], last)
			start, last = i, tint
		}
		i += n
		if len(query) == 0 {
			x = p.label(&p.files, x, baseline, name[start:i], last)
			start, last = i, color
		}
	}
	p.label(&p.files, x, baseline, name[start:], last)
}

// Lead with a word or two for orientation, then spend the rest of the row
// on what follows the hit.
func (p *painter) drawExcerpt(v result, x, baseline, right int) {
	before, hit, after := v.excerptParts()
	hit = p.fitName(&p.strong, hit, right-x)
	room := right - x - p.width(&p.strong, hit)
	left := max(room*2/5, room-p.width(&p.ui, after))
	// Show a short line from its start rather than drop a few letters.
	if w := p.width(&p.ui, before); w <= room*3/5 {
		left = max(left, w)
	}
	before = p.excerptPrefix(before, left)
	x = p.label(&p.ui, x, baseline, before, p.dim)
	x = p.label(&p.strong, x, baseline, hit, p.searchHit)
	p.label(&p.ui, x, baseline, p.fitLabel(&p.ui, after, right-x, ellipsisEnd), p.dim)
}

func (p *painter) excerptPrefix(before string, left int) string {
	before = p.fitLabel(&p.ui, before, left, ellipsisStart)
	// Start a clipped edge on a complete word when the row holds one.
	if strings.HasPrefix(before, "…") {
		if word := strings.IndexByte(before, ' '); word >= 0 && strings.TrimSpace(before[word:]) != "" {
			return "… " + strings.TrimLeft(before[word:], " ")
		}
		// In a path or an expression, start after the next separator.
		rest := strings.TrimPrefix(before, "…")
		if at := strings.IndexAny(rest, "/\\.,:;=(){}[]<>'\"`|"); at >= 0 && at+1 < len(rest) {
			return "…" + rest[at+1:]
		}
	}
	return before
}

func (v result) excerptParts() (string, string, string) {
	start := v.previewAt
	end := start + clamp(v.length, 0, len(v.preview)-start)
	before := v.preview[:start]
	if v.clipped {
		before = "…" + before
	}
	return before, v.preview[start:end], v.preview[end:]
}

// A fixed-height detail keeps the selected hit in context without moving
// the rows under the pointer as the selection changes.
const searchDetailHeight = 66

func (a *app) searchDetail() (result, int) {
	view := a.sidebarResults()
	if view == nil || view.quickResults || a.Width < 240 || a.contentBottom()-a.barHeight() < 460 ||
		view.resultSelect < 0 || view.resultSelect >= len(view.results) {
		return result{}, 0
	}
	v := view.results[view.resultSelect]
	if v.line == 0 {
		return result{}, 0
	}
	// Take the leftover space so the last result above isn't cut in half.
	row := a.searchRow()
	rows := a.contentBottom() - searchControlsHeight - searchDetailHeight - row.y - row.h - a.syncHeight() - treePad
	return v, searchDetailHeight + max(0, rows)%a.sidebarStride()
}

func (a *app) drawSearchDetail(v result, y, height int) {
	a.clip = box{0, y, a.Width - 1, height}
	a.fill(0, y, a.Width-1, height, a.top)
	a.fill(0, y, a.Width-1, 1, a.border)
	y += (height - searchDetailHeight) / 2
	room := a.Width - 24
	location := v.path + ":" + strconv.Itoa(v.line)
	a.note(12, y+17, a.fitName(&a.small, location, room), a.blue)
	before, hit, after := v.excerptParts()
	hit = a.fitName(&a.strong, hit, room)
	// Try to keep the rest of a matched identifier on the same line.
	suffix, _, _ := strings.Cut(after, " ")
	left := room - a.width(&a.strong, hit)
	before = a.excerptPrefix(before, max(left/2, left-a.width(&a.ui, suffix)))
	x := a.text(12, y+37, before, a.fg)
	x = a.label(&a.strong, x, y+37, hit, a.searchHit)
	if x < a.Width-30 {
		first, rest := a.commitLine(after, a.Width-12-x, &a.ui)
		a.text(x, y+37, first, a.fg)
		after = rest
	}
	a.text(12, y+55, a.fitLabel(&a.ui, strings.TrimLeft(after, " "), room, ellipsisEnd), a.fg)
	a.full()
}
