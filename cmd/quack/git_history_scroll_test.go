package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestHistoryWideGraph(t *testing.T) {
	root, _ := gitFixture(t)
	const count = 300
	var src strings.Builder
	src.WriteString("commit refs/heads/test/main\nmark :1\ncommitter Quack <test@example.org> 1700000000 +0000\ndata 4\nbase\n\n")
	for i := 0; i < count; i++ {
		fmt.Fprintf(&src, "commit refs/heads/topic-%03d\ncommitter Quack <test@example.org> %d +0000\ndata 3\ntip\nfrom :1\n\n", i, 1700000001+i)
	}
	_, err := gitRun(context.Background(), root, src.String(), "fast-import", "--quiet")
	must(t, err)
	a := historyApp(t, root)
	a.toggleHistory()
	waitHistory(t, a)
	h := a.history
	if h.columns != historyPage {
		t.Fatal("first page", h.columns)
	}
	h.row = historyPage - 4
	a.pollHistory()
	waitHistory(t, a)
	if h.columns != count || len(h.rows) != count+1 {
		t.Fatal("lost branch tips", h.columns, len(h.rows))
	}
	base := h.rows[count]
	for i := 0; i < count; i++ {
		row := h.rows[i]
		if row.lane != i || len(row.parents) != 1 || row.parents[0] != i {
			t.Fatalf("tip %d in lane %d, parents %v", i, row.lane, row.parents)
		}
		bit := uint32(1) << (i % 32)
		if i > 0 && base.paths(i/32).joins&bit == 0 {
			t.Fatalf("lane %d did not join the common base", i)
		}
		if i+1 < count && h.rows[i+1].paths(i/32).through&bit == 0 {
			t.Fatalf("missing continuation in lane %d", i)
		}
	}
}

func TestHistoryMetadataRow(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.Width = 320
	a.history = &gitHistory{columns: 7, rows: []historyCommit{{refs: []historyRef{{name: "topic"}}}}}
	s := a.sidebarList()
	mid := s.origin() + s.stride/2
	x := a.historyLayout(0).labels[0].x
	if a.historyColumns() < 4 || a.historyHitAt(0, x, mid).ref != -1 || a.historyHitAt(0, x, s.historyMetaLine(0)).ref != 0 {
		t.Fatal("expected four visible lanes and a branch target only on the metadata line")
	}
}

// The selected row grows to fit its subject. Every hit, scroll limit and
// reveal has to agree on where the rows after it start.
func TestHistorySelectedSubject(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.Width, a.h = 320, 460
	h := &gitHistory{columns: 1, rows: make([]historyCommit, 40)}
	for i := range h.rows {
		h.rows[i] = historyCommit{id: strings.Repeat("a", 40), subject: strings.Repeat("subject ", 20)}
	}
	h.rows[4].subject = "Short"
	a.history = h
	for _, sel := range []int{0, 3, 4, 39} {
		h.selected, h.row = sel, 0
		s := a.sidebarList()
		extra := historyWrap
		if sel == 4 {
			extra = 0
		}
		if s.extra != extra || s.limit() != len(h.rows)*s.stride+extra+2*s.pad-s.height {
			t.Fatal("wrong height with row", sel, "selected", s.extra, s.limit())
		}
		next := s.origin()
		for i := 0; i < 8; i++ {
			height := s.stride
			if i == sel {
				height += extra
			}
			if s.index(next) != i || s.index(next+height-1) != i {
				t.Fatal("row", i, "misses its own area with row", sel, "selected")
			}
			next += height
		}
		a.revealRow(s, 39, 0)
		if s.destination() != float64(s.limit()-s.pad) && s.destination() != float64(s.limit()) {
			t.Fatal("last row is cut off", s.destination(), s.limit())
		}
		a.stopScroll()
	}
}

func TestDesktopHistoryDetails(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.Width, a.h = 320, 1000
	a.ui = a.small
	a.history = &gitHistory{columns: 1, rows: []historyCommit{
		{subject: "Short"}, {subject: strings.Repeat("a longer title ", 4)},
	}}
	s := a.sidebarList()
	x := a.historyLayout(1).hash
	if !a.historyHitAt(1, x, s.historyMetaLine(1)).hash || a.historyHitAt(1, x, s.historyMetaLine(1)-historyWrap).hash {
		t.Fatal("only the metadata on the third line should copy a hash")
	}
	a.history.selected = 1
	if a.sidebarList().rowTop(2) != s.rowTop(2) {
		t.Fatal("selecting a long subject moved the next commit")
	}
	a.h, a.history.selected = 640, 0
	if a.historyHitAt(1, x, a.sidebarList().historyMetaLine(1)).hash {
		t.Fatal("the second line of the subject should not copy a hidden hash")
	}
}

func TestHistoryTextClearsForks(t *testing.T) {
	a := scrollApp()
	a.Width = 320
	a.history = &gitHistory{columns: 7, rows: make([]historyCommit, 5)}
	a.history.rows[2].parents = []int{0, 3}
	for i, want := range []int{1, 4, 4, 4, 1} {
		if got := a.historyTextColumns(i); got != want {
			t.Fatalf("row %d reserves %d lanes, want %d", i, got, want)
		}
	}
}

func TestHistoryGraphScroll(t *testing.T) {
	a := scrollApp()
	a.Width, a.h, a.focus = 444, 560, "tree"
	prepareStatusPainter(a)
	h := &gitHistory{columns: 300, rows: make([]historyCommit, 300), query: &input{}}
	a.history = h
	for i := range h.rows {
		h.rows[i].lane = i
	}
	h.rows[0].refs = []historyRef{{name: "topic"}}
	before := a.historyLayout(0)
	s := a.historyScroll()
	rows := a.sidebarList()
	track, thumb := a.historyTrack(rows, s)
	y := thumb.y + thumb.h/2
	if a.historyAt(thumb.x, y) != -1 || rows.top()+rows.height != track.y {
		t.Fatal("track overlaps a commit")
	}
	a.mouse(event{kind: evDown, x: thumb.x + 1, y: y, button: 1})
	a.mouse(event{kind: evMouse, x: track.x + track.w, y: y})
	a.mouse(event{kind: evUp, x: track.x + track.w, y: y, button: 1})
	if s.offset() != s.limit() || h.row != 0 || a.drag != "" || h.inspect != nil {
		t.Fatal("drag did not reach the last lane", h.col, h.row, a.drag)
	}
	if a.historyLayout(0) != before || a.historyTarget(0, before.labels[0].x).ref != 0 || !a.historyTarget(0, before.hash).hash {
		t.Fatal("commit text or hit regions moved with the graph")
	}
	press(a, "Home", 0)
	if s.destination() != 0 {
		t.Fatal("Home did not reveal first lane")
	}
	press(a, "End", 0)
	if s.destination() != float64(s.limit()) || h.selected != 299 {
		t.Fatal("End did not reveal last lane")
	}
	press(a, "Left", 0)
	if s.destination() != float64(s.limit()-historyStride) {
		t.Fatal("Left should move by one lane")
	}
	a.stopScroll()
	h.col, h.row = 0, 0
	a.prefs.ScrollSpeed = 0
	now := time.Now()
	a.scrollAt(event{x: 45, y: rows.top() + 10, dx: 1, continuous: true}, now)
	if s.offset() != wheelPixels || h.row != 0 || a.doc().col != 0 {
		t.Fatal("trackpad moved another view", h.col, h.row)
	}
	a.scrollAt(event{x: 45, y: rows.top() + 10, dy: -1, shift: true, continuous: true}, now.Add(time.Second))
	if s.offset() != 2*wheelPixels || h.row != 0 {
		t.Fatal("Shift+wheel missed graph", h.col, h.row)
	}
	a.scrollAt(event{x: 45, y: rows.top() + 10, dy: -1, continuous: true}, now.Add(2*time.Second))
	if rows.offset() != wheelPixels || s.offset() != 2*wheelPixels {
		t.Fatal("vertical gesture moved the graph")
	}
	a.Width = 9000
	resized := a.historyScroll()
	resized.bound()
	if h.col != 0 || resized.limit() != 0 || a.sidebarList().height != rows.height+historyTrackHeight {
		t.Fatal("resizing to fit kept the scroll offset or track")
	}
}

func TestHistorySharedRefWidth(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.Width = 444
	c := historyCommit{refs: make([]historyRef, 300)}
	for i := range c.refs {
		c.refs[i].name = fmt.Sprintf("topic-%03d", i)
	}
	a.history = &gitHistory{columns: 1, rows: []historyCommit{c}}
	l := a.historyLayout(0)
	end := l.more.x + a.width(&a.small, l.more.text)
	if l.more.text != "+298" || end >= l.subject || !a.historyTarget(0, end-1).more || a.historyTarget(0, l.subject).more || a.historyScroll().limit() != 0 {
		t.Fatal("branch count overlaps subject or is not clickable", l)
	}
}

func TestHistoryGraphClipsLanes(t *testing.T) {
	a := scrollApp()
	a.Width, a.h = 444, 560
	prepareStatusPainter(a)
	var graph historyGraph
	h := &gitHistory{columns: 300, rows: make([]historyCommit, 301)}
	a.history = h
	for i := range h.rows {
		h.rows[i].id = fmt.Sprint(i)
		if i < 300 {
			graph.connect(&h.rows[i], "300")
		} else {
			graph.connect(&h.rows[i], "")
		}
	}
	if len(graph) != 0 {
		t.Fatal("empty columns retained past common ancestor")
	}
	s := a.historyScroll()
	a.clip = box{historyGraphX - 7, 0, s.height + 3, a.h}
	// Pan beyond the first two 32-bit words. Each continuing branch
	// still occupies one column and no offscreen dot stacks at the edge.
	h.col = 70
	a.shiftX = s.shift(a.scale)
	a.drawHistoryGraph(250, 40, 22)
	if len(a.list) != a.historyColumns() {
		t.Fatalf("got %d lines for %d columns", len(a.list), a.historyColumns())
	}
	for i, q := range a.list {
		if int(q.x) != historyGraphX+i*historyStride-1 || q.color != a.laneColor(70+i) {
			t.Fatalf("lane %d drawn at wrong position or color: %+v", 70+i, q)
		}
	}
}

func TestHistoryRevealsExpandedRow(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.Width, a.h, a.focus = 320, 460, "tree"
	h := &gitHistory{columns: 1, rows: make([]historyCommit, 30)}
	a.history = h
	h.rows[len(h.rows)-1].subject = strings.Repeat("long subject ", 8)
	a.historyKey(event{key: "End"})
	s := a.sidebarList()
	bottom := s.rowTop(h.selected+1) + s.pad
	if visible := int(s.destination()) + s.height; bottom > visible {
		t.Fatalf("expanded selection clipped by %d pixels", bottom-visible)
	}
}

func TestHistoryGraphAtBottom(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.Width, a.h = 320, 460
	h := &gitHistory{columns: 7, rows: make([]historyCommit, 30)}
	a.history = h
	s := a.sidebarList()
	// Expose just the top of the fork so the track covers that row.
	a.h += s.origin() + 8*s.stride + 1 - (s.top() + s.height)
	s = a.sidebarList()
	h.rows[8].lane = 5
	rows := a.sidebarList()
	if rows.height != s.height-historyTrackHeight || !a.historyLanes(rows) {
		t.Fatal("graph scrollbar disappeared after reserving its own space")
	}
}

func TestCompactCommitSelection(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.Width, a.h = 320, 1000
	a.ui = a.small
	h := &gitHistory{rows: make([]historyCommit, 80), columns: 1, selected: 2}
	a.history = h
	for i := range h.rows {
		h.rows[i].subject = strings.Repeat("subject ", 12)
	}
	full := a.sidebarList()
	a.toggleCommitDensity()
	list := a.sidebarList()
	if list.pageRows() < 2*full.pageRows() || list.rowHeight(2) != historyFullRow {
		t.Fatal("compact rows should double the visible history and keep the selection readable")
	}
	x := a.historyLayout(2).hash
	if !a.historyHitAt(2, x, list.historyMetaLine(2)).hash || a.historyHitAt(3, x, list.historyMetaLine(3)).hash {
		t.Fatal("only the visible hash should be clickable")
	}
	a.historyKey(event{key: "Down"})
	if h.selected != 3 || a.sidebarList().rowHeight(3) != historyFullRow {
		t.Fatal("compact selection did not follow the keyboard")
	}
	a.toggleCommitDensity()
	if a.sidebarList().stride != full.stride || h.selected != 3 {
		t.Fatal("restoring details lost the selection")
	}
}
