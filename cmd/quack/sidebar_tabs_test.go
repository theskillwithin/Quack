package main

import (
	"strings"
	"testing"
)

func TestDefaultSidebar(t *testing.T) {
	a := scrollApp()
	a.win, a.Width, a.git.branch = &window{}, wideSidebar, "main"
	fit := func(w, want int) {
		t.Helper()
		a.w = w
		a.fitSidebar()
		if a.Width != want {
			t.Fatal("window", w, "sidebar", a.Width, "want", want)
		}
		if a.sidebarTabs().w == 0 {
			t.Fatal("lost the view tabs at", w)
		}
	}
	narrow := a.defaultSidebar(880)
	if narrow >= wideSidebar {
		t.Fatal("the default sidebar ignores the window", narrow)
	}
	fit(1240, wideSidebar)
	fit(1600, 400)
	fit(1920, 416)
	fit(2560, 416)
	fit(1240, wideSidebar)
	fit(880, narrow)
	fit(880, narrow)
	fit(1240, wideSidebar)

	// Passing through a tiny window doesn't count as choosing its width.
	a.w = 500
	a.fitSidebar()
	if a.Width != 200 {
		t.Fatal("no room left to edit", a.Width)
	}
	fit(1240, wideSidebar)

	// A dragged width stays put in any window that has room for it.
	fit(880, narrow)
	a.drag, a.Width = "split", wideSidebar
	fit(880, wideSidebar)
	a.drag = ""
	fit(880, wideSidebar)
	a.Width = 350
	fit(1240, 350)
	fit(1920, 350)
	fit(880, 350)
}

// Without room for the preview, the selected match grows instead. Rows
// after it keep their own click areas.
func TestShortSearchRow(t *testing.T) {
	a := scrollApp()
	prepareStatusPainter(a)
	a.ui, a.strong, a.files = a.small, a.small, a.small
	a.Width, a.search.text = 280, "match"
	a.results = []result{{path: "a", group: true}}
	for i := 1; i < 12; i++ {
		a.results = append(a.results, result{path: "a", line: i, preview: strings.Repeat("some words ", 9) + "match and more", previewAt: 99, length: 5})
	}
	a.results[3] = result{path: "a", line: 3, preview: "match", length: 5}
	for _, step := range []struct{ h, sel, extra int }{{500, 0, 0}, {500, 2, searchDetailLine}, {500, 3, 0}, {900, 2, 0}} {
		a.h, a.resultSelect = step.h, step.sel
		s := a.sidebarList()
		if s.extra != step.extra {
			t.Fatal("height", step.h, "row", step.sel, "grew", s.extra)
		}
		if _, detail := a.searchDetail(); (detail > 0) != (step.h == 900) {
			t.Fatal("preview at height", step.h, detail)
		}
		for i := 0; i < 5; i++ {
			top := s.origin() + s.rowTop(i)
			if s.index(top) != i || s.index(top+s.rowHeight(i)-1) != i {
				t.Fatal("row", i, "misses its own area")
			}
		}
	}
}
