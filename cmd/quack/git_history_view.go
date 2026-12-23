package main

import (
	"image"
	"math"
	"math/bits"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/vector"
)

func (a *app) historyAt(x, y int) int {
	if a.history == nil || a.inspection() != nil || x < 0 || x >= a.Width-splitGrab || a.wantsResults() {
		return -1
	}
	s := a.sidebarList()
	if y < max(s.top(), s.origin()) || y >= s.top()+s.height || a.sidebarTrack(s).has(x, y) {
		return -1
	}
	if i := s.index(y); i >= 0 && i < s.count {
		return i
	}
	return -1
}

func (a *app) toggleCommitDensity() {
	h := a.history
	a.stopScroll()
	a.dismissCommitHint()
	a.compactCommits = !a.compactCommits
	s := a.sidebarList()
	s.bound()
	if h.selected >= 0 && h.selected < len(h.rows) {
		a.revealRow(s, h.selected, 0)
	}
	a.paint = true
}

func (a *app) historyKey(e event) {
	if v := a.inspection(); v != nil {
		a.inspectorKey(v, e)
		return
	}
	h := a.history
	if len(h.rows) == 0 {
		return
	}
	previous := h.selected
	switch e.key {
	case "Left", "Right":
		x := a.historyScroll()
		if x.limit() > 0 {
			step := 1
			if e.key == "Left" {
				step = -1
			}
			a.scrollPage(x, step)
		}
		return
	case "Up":
		h.selected--
	case "Down":
		h.selected++
	case "PageUp", "PageDown":
		h.selected += e.pageDirection() * a.sidebarList().pageStep()
	case "Home":
		h.selected = 0
	case "End":
		h.selected = len(h.rows) - 1
	case "Return", "Keypad Enter":
		a.chooseHistory(h.selected, -1, false)
		if a.revision != nil {
			a.focus = "code"
		}
		return
	default:
		return
	}
	h.selected = clamp(h.selected, 0, len(h.rows)-1)
	// Arrows preview file revisions. Repository rows wait for inspection.
	// Reveal last because opening a tab stops scrolling.
	if h.file != "" && h.selected != previous {
		// Dismiss the previous row's tooltip until the pointer moves.
		if a.historyAt(a.mx, a.my) >= 0 {
			a.mx, a.my = -1, -1
		}
		a.chooseHistory(h.selected, -1, false)
	}
	// Selecting a long subject expands it and can collapse the previous row.
	// Use the new geometry, including room for an offscreen fork's track.
	s := a.sidebarList()
	if h.rows[h.selected].lanes() > a.historyColumns() && !a.historyLanes(s) {
		s.height -= historyTrackHeight
	}
	a.revealRow(s, h.selected, 0)
	if x := a.historyScroll(); x.limit() > 0 {
		a.revealRow(x, h.rows[h.selected].lane, 0)
	}
}

type historyLabel struct {
	x, w int
	text string
}

const historyBadgePad = 4

func (a *app) historyBadge(x, mid, width int, bg, tint ink, highlighted bool) {
	fill := bg.mix(tint, 35)
	if highlighted {
		fill = bg.mix(tint, 65)
	}
	a.rounded(box{x, mid - 9, width, 18}, 4, fill)
}

func (h *gitHistory) currentBranch(ref historyRef) bool {
	return ref.name == h.branch && !ref.remote
}

type historyLayout struct {
	start, avatar, hash, subject int
	labels                       [2]historyLabel
	more                         historyLabel
}

// Let straight stretches use the space reserved for other lanes.
// A curve spans row boundaries, so both neighbors must also be clear.
func (a *app) historyTextColumns(i int) int {
	h := a.history
	if h.graph != nil {
		return 0 // filtered history has no graph
	}
	for j := max(0, i-1); j <= min(len(h.rows)-1, i+1); j++ {
		row := &h.rows[j]
		if row.lane != 0 || row.through != 0 || row.joins != 0 || len(row.extra) > 0 {
			return a.historyColumns()
		}
		if len(row.parents) > 1 || len(row.parents) == 1 && row.parents[0] != 0 {
			return a.historyColumns()
		}
	}
	return 1
}

// Share label geometry between painting and hit testing. Overflow goes
// through the same branch picker as the rest of a shared commit row.
func (a *app) historyLayout(i int) historyLayout {
	h := a.history
	c := &h.rows[i]
	l := historyLayout{hash: historyGraphX + a.historyTextColumns(i)*historyStride + 5}
	l.start = l.hash
	if a.prefs.GitAvatars != avatarOff {
		l.avatar = l.hash
		l.hash += avatarSize + 5
	}
	x := l.hash + 68
	end := a.Width - scrollW - 3
	n := len(c.refs)
	more := func(count int) historyLabel {
		text := "+" + strconv.Itoa(count)
		return historyLabel{x, a.width(&a.small, text) + 6, text}
	}
	for i, ref := range c.refs {
		space := end - x
		if i >= len(l.labels) || space < 26 {
			break
		}
		if i+1 < len(c.refs) {
			space -= more(n - 1).w
		}
		if space < 24 {
			break
		}
		name := a.fitName(&a.small, ref.name, min(124, max(24, space-38))-2*historyBadgePad)
		w := a.width(&a.small, name) + 2*historyBadgePad
		l.labels[i] = historyLabel{x, w, name}
		x += w + 4
		n--
	}
	if n > 0 {
		l.more = more(n)
		x += l.more.w
	}
	if len(c.refs) > 0 {
		x += 5
	}
	l.subject = x
	return l
}

type historyHit struct {
	commit     *historyCommit
	ref        int
	hash, more bool
}

const (
	historyRowHeight = 42 // the subject above its details
	historyWrap      = 17 // a second subject line
	historyFullRow   = historyRowHeight + historyWrap
	historyMeta      = 12 // center of the details, from the row's bottom edge
	historyPill      = 16
)

func (a *app) historyFont(c *historyCommit) *face {
	if a.currentHistory(c) {
		return &a.caption
	}
	return &a.ui
}

// The subject, split where it wraps.
func (a *app) historySubject(i int) (first, rest string) {
	c := &a.history.rows[i]
	return a.commitLine(c.subject, a.historyRoom(i), a.historyFont(c))
}

// The selected row grows to fit its details below a long subject.
func (a *app) historyExtra() int {
	h := a.history
	if h.selected < 0 || h.selected >= len(h.rows) {
		return 0
	}
	if _, rest := a.historySubject(h.selected); rest == "" {
		return 0
	}
	return historyWrap
}

// A long subject takes the details' line in the other rows, so the list
// stays compact without cutting titles off. Branch names always show.
func (a *app) historyDetails(s scrollList, i int) bool {
	if s.rowHeight(i) < historyRowHeight {
		return false
	}
	if s.stride >= historyFullRow || i == a.history.selected || len(a.history.rows[i].refs) > 0 {
		return true
	}
	_, rest := a.historySubject(i)
	return rest == ""
}

// The commit in use, or the revision shown in a file's history.
func (a *app) currentHistory(c *historyCommit) bool {
	if a.history.file != "" {
		return a.revision != nil && c.id == a.revision.commit.id
	}
	return c.id == a.history.head
}

// Always leave room for the scrollbar so its appearance can't reflow a row.
func (a *app) historyRoom(i int) int {
	return a.Width - scrollW - 6 - historyGraphX - a.historyTextColumns(i)*historyStride - 5
}

// Center of the hash, branch and author line.
func (s scrollList) historyMetaLine(i int) int {
	return s.origin() + s.rowTop(i+1) - historyMeta - s.historyPadding()
}

func (s scrollList) historyPadding() int {
	if s.stride >= historyFullRow {
		return (s.stride - historyFullRow) / 2
	}
	return max(0, (s.stride-historyRowHeight)/2)
}

// Only the metadata line contains branch and hash targets.
func (a *app) historyHitAt(i, x, y int) historyHit {
	s := a.sidebarList()
	if abs(y-s.historyMetaLine(i)) > historyPill/2 || !a.historyDetails(s, i) {
		return historyHit{commit: &a.history.rows[i], ref: -1}
	}
	return a.historyTarget(i, x)
}

func (a *app) historyTarget(i, x int) historyHit {
	c := &a.history.rows[i]
	l := a.historyLayout(i)
	ref := -1
	for j, label := range l.labels {
		if x >= label.x && x < label.x+label.w {
			ref = j
		}
	}
	return historyHit{c, ref, x >= l.hash-2 && x < l.hash+65, l.more.w > 0 && x >= l.more.x && x < l.subject}
}

func (a *app) laneColor(i int) ink {
	colors := [...]ink{a.blue, a.teal, a.purple, a.gold, a.green, a.red}
	return colors[i%len(colors)]
}

func (s scale) historyPen() int { return int(math.Round(1.8 * float64(s))) }

type historyCurve struct{ dx, height int }

// Trace both sides of one cubic Bézier. Vertical tangents at the dot
// centers and a constant normal offset keep the stroke smooth through
// the diagonal. Rasterize each physical size once in the glyph atlas.
func (c historyCurve) mask(pen int) *image.Alpha {
	w, h := abs(c.dx)+pen, c.height
	img := image.NewAlpha(image.Rect(0, 0, w, h))
	path := vector.NewRasterizer(w, h)
	const bend = .62
	half := float64(pen) / 2
	for _, side := range []int{-1, 1} {
		for i := 0; i <= h; i++ {
			t := float64(i) / float64(h)
			if side > 0 {
				t = 1 - t
			}
			u := 1 - t
			x := float64(max(0, -c.dx)) + half + float64(c.dx)*t*t*(3-2*t)
			y := float64(h) * t * (3*u*u*bend + 3*u*t*(1-bend) + t*t)
			dx := float64(c.dx) * 2 * t * u
			dy := float64(h) * (bend*(t*t+u*u) + 2*t*u*(1-2*bend))
			k := float64(side) * half / math.Hypot(dx, dy)
			px, py := float32(x+k*dy), float32(y-k*dx)
			if side < 0 && i == 0 {
				path.MoveTo(px, py)
			} else {
				path.LineTo(px, py)
			}
		}
	}
	path.ClosePath()
	path.Draw(img, img.Bounds(), image.Opaque, image.Point{})
	return img
}

func (p *painter) historyEdge(from, to, top, bottom int, tint ink) {
	pen := p.historyPen()
	if from == to {
		p.emit(from-pen/2, top, pen, bottom-top, -1, 0, tint)
		return
	}
	// A merge may span thousands of pixels. Keep the two bends at
	// the commit centers and extend only the horizontal middle so no
	// mask depends on the full width of a large repository graph.
	limit := 2 * p.px(4*historyStride)
	c := historyCurve{clamp(to-from, -limit, limit), bottom - top}
	b, ok := p.historyBends[c]
	if !ok {
		if p.historyBends == nil {
			p.historyBends = make(map[historyCurve]box)
		}
		b = p.cacheMask(c.mask(pen))
		p.historyBends[c] = b
	}
	left := min(from, to) - pen/2
	if extra := abs(to-from) - limit; extra > 0 {
		half := b.w / 2
		p.emit(left, top, half, b.h, b.x, b.y, tint)
		p.emit(left+half, top+(b.h-pen)/2, extra, pen, -1, 0, tint)
		p.emit(left+half+extra, top, b.w-half, b.h, b.x+half, b.y, tint)
		return
	}
	p.emit(left, top, b.w, b.h, b.x, b.y, tint)
}

func (a *app) drawHistoryGraph(i, mid, stride int) {
	h := a.history
	c := &h.rows[i]
	x := func(lane int) int { return historyGraphX + lane*historyStride - a.shiftX.logical }
	first := max(0, a.shiftX.logical/historyStride-1)
	last := first + a.historyColumns() + 3
	top, bottom := a.drawY(mid), a.drawY(mid+stride)
	var next *historyCommit
	if i+1 < len(h.rows) {
		next = &h.rows[i+1]
	}
	edge := func(from, lane int) {
		to := lane
		if next != nil && next.paths(lane/32).joins&(1<<(lane%32)) != 0 {
			to = next.lane
		}
		if max(from, to) < first || min(from, to) > last {
			return
		}
		a.historyEdge(a.drawX(x(from)), a.drawX(x(to)), top, bottom, a.laneColor(lane))
	}
	// Include joins from outside the viewport. Ordinary vertical lines
	// can only contribute inside the visible range.
	for word := 0; word <= len(c.extra); word++ {
		through := c.paths(word).through
		if word < first/32 || word > last/32 {
			if next == nil {
				continue
			}
			through &= next.paths(word).joins
		}
		for ; through != 0; through &= through - 1 {
			lane := word*32 + bits.TrailingZeros32(through)
			edge(lane, lane)
		}
	}
	for _, lane := range c.parents {
		edge(c.lane, lane)
	}
	if c.lane < first || c.lane > last {
		return
	}
	cx, color := x(c.lane), a.laneColor(c.lane)
	if c.id == h.head {
		a.rounded(box{cx - 6, mid - 6, 12, 12}, 6, color)
		a.rounded(box{cx - 4, mid - 4, 8, 8}, 4, a.active)
	}
	a.rounded(box{cx - 3, mid - 3, 6, 6}, 3, color)
}

func (h *gitHistory) countLabel() string {
	label := "Commits"
	if h.total == 1 {
		label = "1 commit"
	} else if h.total >= 0 {
		label = strconv.Itoa(h.total) + " commits"
	}
	if h.graph != nil {
		if h.loading {
			label = "Searching…"
		} else if len(h.rows) == 1 && h.next == nil {
			label = "1 match"
		} else {
			label = strconv.Itoa(len(h.rows)) + " matches"
			if h.next != nil {
				label = strconv.Itoa(len(h.rows)) + "+ matches"
			}
		}
	}
	return label
}

func (a *app) drawHistoryHeader(s scrollList) {
	h := a.history
	a.fill(0, s.header, a.Width-1, s.inset, a.pane.mix(a.fg, 13))
	right := a.Width - 10
	title := "HEAD → " + h.branch
	if strings.HasPrefix(h.branch, "HEAD ") {
		title = h.branch
	}
	if h.file != "" {
		title = h.file
	}
	if h.base != nil {
		title = "Base · " + h.base.label()
	}
	label := h.countLabel()
	end := a.text(12, s.header+19, label, a.fg)
	if space := right - end - 10; a.width(&a.small, title) > space {
		if h.file == "" && h.base == nil {
			title = strings.TrimPrefix(h.branch, "HEAD ")
		}
		title = a.fitName(&a.small, title, space)
	}
	a.note(right-a.width(&a.small, title), s.header+18, title, a.dim)
}

func (a *app) drawHistory(s scrollList) {
	if v := a.inspection(); v != nil {
		a.drawInspector(v, s)
		return
	}
	h := a.history
	s.bound()
	if s.inset > 0 {
		a.drawHistoryHeader(s)
	}
	a.clip = box{0, s.top(), a.Width - 1, s.height}
	track := a.sidebarTrack(s)
	if track.w > 0 {
		a.clip.w = track.x
	}
	hover := -1
	if a.commitHint != nil {
		hover = a.commitHint.index
	} else if a.sidebarHover() {
		hover = a.historyAt(a.mx, a.my)
	}
	if len(h.rows) == 0 {
		label := "No commits yet"
		if h.graph != nil {
			label = "No matching commits"
		}
		if h.loading {
			label = "Loading history…"
		} else if h.err != nil {
			label = "History unavailable"
		}
		a.note(10, s.top()+20, label, a.dim)
	}
	now := time.Now().Unix()
	a.shiftY = s.shift(a.scale)
	first := s.index(s.top() - 1)
	last := min(len(h.rows), s.index(s.top()+s.height)+1)
	for i := first; i < last; i++ {
		y, height := s.origin()+s.rowTop(i), s.rowHeight(i)
		if y >= s.top()+s.height {
			break
		}
		c := &h.rows[i]
		current := a.currentHistory(c)
		bg := a.pane
		if current {
			bg = a.active
		} else if hover == i || (a.focus == "tree" || a.focus == "historyQuery") && h.selected == i {
			bg = a.hover
		}
		if bg != a.pane {
			a.fill(0, y, a.Width-1, height, bg)
		}
		if current {
			a.fill(0, y, 2, height, a.blue)
		}
		mid := s.historyMetaLine(i)
		age := historyAge(now - c.when)
		l := a.historyLayout(i)
		tint := a.laneColor(c.lane)
		if height < historyRowHeight {
			mid := y + height/2
			x := a.drawAvatar(l.start, mid, height, c.author, c.email, c.id)
			right := a.clip.w - 6 - a.width(&a.small, age)
			a.note(right, mid+4, age, a.dim)
			font := a.historyFont(c)
			a.label(font, x, mid+5, a.fitLabel(font, c.subject, right-x-10, ellipsisEnd), a.fg)
			continue
		}
		a.fill(l.start, y+height-1, a.clip.w-l.start-6, 1, a.border)
		font, room := a.historyFont(c), a.historyRoom(i)
		first, rest := a.historySubject(i)
		twoLines := height >= historyFullRow
		second := rest != "" && !twoLines && i != h.selected && len(c.refs) == 0
		if rest != "" && !second && !twoLines {
			first = c.subject // one line, cut short beside a branch name
		}
		baseline := y + historyRowHeight/2 - 4 + s.historyPadding()
		if twoLines && rest == "" {
			baseline += historyWrap / 2
		}
		a.label(font, l.start, baseline, a.fitLabel(font, first, room, ellipsisEnd), a.fg)
		if second {
			x := l.start + room - a.width(&a.small, age)
			a.note(x, mid+4, age, a.dim)
			a.label(font, l.start, mid+4, a.fitLabel(font, rest, x-12-l.start, ellipsisEnd), a.fg)
			continue
		}
		if twoLines && rest != "" {
			a.label(font, l.start, baseline+historyWrap, a.fitLabel(font, rest, room, ellipsisEnd), a.fg)
		}
		// Tint each hash enough to tell it from the author. Keep the full lane
		// color for the commit in use so a long list has one clear anchor.
		hash := a.dim.mix(tint, 96)
		if current || i == hover {
			hash = tint
		}
		if l.avatar != 0 {
			a.drawAvatar(l.avatar, mid, 22, c.author, c.email, c.id)
		}
		a.note(l.hash, mid+4, c.id[:7], hash)
		for j, b := range l.labels {
			if b.w == 0 {
				break
			}
			over := i == hover && a.mx >= b.x && a.mx < b.x+b.w && abs(a.my-mid) <= historyPill/2
			a.historyBadge(b.x, mid, b.w, bg, tint, h.currentBranch(c.refs[j]) || over)
			a.note(b.x+historyBadgePad, mid+4, b.text, tint)
		}
		if l.more.w > 0 {
			a.note(l.more.x, mid+4, l.more.text, a.dim)
		}
		end := a.clip.w - 6
		if x := end - a.width(&a.small, age); x >= l.subject {
			a.note(x, mid+4, age, a.dim)
			end = x - 8
		}
		if end-l.subject >= 12 {
			a.note(l.subject, mid+4, a.fitLabel(&a.small, c.author, end-l.subject, ellipsisEnd), a.dim)
		}
	}
	// Edges span two row backgrounds. Include the preceding center even
	// when it is offscreen so the curve enters cleanly at the clip edge.
	columns := a.historyScroll()
	if h.graph == nil {
		columns.bound()
		a.shiftX = columns.shift(a.scale)
		a.clip.x, a.clip.w = historyGraphX-7, columns.height+3
		for i := max(0, first-1); i < last; i++ {
			a.drawHistoryGraph(i, s.origin()+s.rowTop(i)+s.stride/2, s.rowHeight(i))
		}
		a.shiftX = scrollShift{}
	}
	a.shiftY = scrollShift{}
	a.clip.x, a.clip.w = 0, a.Width-1
	a.drawScrollbar(s, a.Width, a.drag == "sideScroll" || a.sidebarHover() && track.has(a.mx, a.my))
	a.full()
	if a.historyLanes(s) {
		a.drawHistoryTrack(s, columns)
	}
}
