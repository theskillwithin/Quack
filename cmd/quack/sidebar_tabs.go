package main

type sidebarView int

const (
	filesView sidebarView = iota
	searchView
	changesView
	historyView
)

const (
	wideSidebar   = 320 // default width for a laptop
	sideTabsWidth = 206 // four readable tabs
)

// Keep the original search field when there is no local Git history or
// too little room for four labels beside the logo or native controls.
func (a *app) sidebarTabs() box {
	if a.git.branch == "" || a.remote != nil {
		return box{}
	}
	left := a.titleInset()
	width := a.Width - left - splitGrab
	if width < sideTabsWidth {
		return box{}
	}
	return box{left, 0, width, a.barHeight()}
}

func (a *app) sidebarView() sidebarView {
	switch {
	case a.quick:
		return filesView
	case a.search.text != "" || a.focus == "search" && !a.searchOnOpen:
		return searchView
	case a.history != nil:
		return historyView
	case a.gitView != nil:
		return changesView
	}
	return filesView
}

// Keep a quarter of a large desktop for excerpts and commit subjects.
// Stop growing once the file list would mostly gain blank space.
func (a *app) defaultSidebar(w int) int {
	width := clamp(w/4, wideSidebar, 416)
	if w < 1000 {
		// Keep the four view tabs while sharing the loss with the editor.
		width = max(a.titleInset()+sideTabsWidth+splitGrab, wideSidebar-(1000-w)/2)
	}
	return min(width, sidebarLimit(w))
}

// Always leave room to edit beside the sidebar.
func sidebarLimit(w int) int { return max(150, w-300) }

// Follow the window until someone drags the divider to another width.
func (a *app) fitSidebar() {
	last := wideSidebar // a new session starts here
	if a.fitWidth > 0 {
		last = a.defaultSidebar(a.fitWidth)
	}
	if a.Width == last && a.fitWidth != a.w && a.drag != "split" {
		a.Width = a.defaultSidebar(a.w)
	}
	a.fitWidth = a.w
	a.Width = clamp(a.Width, 150, sidebarLimit(a.w))
}

// Leave a little more space for Changes than Files. Drawing and hit
// testing share the same boundaries, independent of the current view.
func sidebarTab(row box, view sidebarView) box {
	edges := [...]int{0, 18, 42, 73, 100}
	left := row.w * edges[view] / 100
	return box{row.x + left, row.y, row.w*edges[view+1]/100 - left, row.h}
}

func (a *app) drawSidebarTabs(row box) {
	current := a.sidebarView()
	a.fill(row.x, row.h-1, a.Width-row.x, 1, a.border)
	a.fill(a.Width-1, 0, 1, row.h, a.border.mix(a.fg, 32))
	for i, label := range [...]string{"Files", "Search", "Changes", "History"} {
		view := sidebarView(i)
		b := sidebarTab(row, view)
		font := &a.small
		color := a.dim
		if view == current {
			if a.width(&a.caption, label) <= b.w-6 {
				font = &a.caption
			}
			color = a.blue
			a.fill(b.x, 0, b.w, b.h-2, a.blue.opacity(17))
			a.fill(b.x, b.h-2, b.w, 2, color)
		} else if b.has(a.mx, a.my) && a.sidebarHover() {
			a.fill(b.x, 0, b.w, b.h-1, a.hover)
			color = a.fg
		}
		a.label(font, b.x+(b.w-a.width(font, label))/2, b.h/2+4, label, color)
	}
}

func (a *app) switchSidebar(view sidebarView) {
	if view == searchView {
		a.closeHistory()
		a.closeGitView()
		if a.quick {
			a.clearSearch()
		}
		a.focus = "search"
		a.searchOnOpen = false
		a.search.selectAll()
		return
	}
	a.clearSearch()
	a.focus = "tree"
	switch view {
	case filesView:
		a.closeHistory()
		a.closeGitView()
	case changesView:
		if a.gitView == nil {
			a.toggleGitView()
		}
	case historyView:
		if a.history == nil {
			a.toggleHistory()
		} else if a.inspection() != nil {
			a.leaveInspection()
		}
	}
}
