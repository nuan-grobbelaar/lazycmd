package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"lazycmd/internal/config"
)

// manyGroups is n commands spread over three groups.
func manyGroups(n int) []config.Group {
	titles := []string{"Alpha", "Beta", "Gamma"}
	groups := make([]config.Group, len(titles))
	for i, t := range titles {
		groups[i].Title = t
	}
	for i := 0; i < n; i++ {
		g := i * len(titles) / n
		name := fmt.Sprintf("cmd%02d", i)
		groups[g].Commands = append(groups[g].Commands, config.ResolvedCommand{ID: "global:" + name, Name: name})
	}
	return groups
}

func sized(t *testing.T, m Model, w, h int) Model {
	t.Helper()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return updated.(Model)
}

func scrollModel(t *testing.T, n, h int) Model {
	t.Helper()
	return sized(t, New(manyGroups(n), nil, t.TempDir(), t.TempDir()), 100, h)
}

func scrollPress(t *testing.T, m Model, key string) Model {
	t.Helper()
	var msg tea.KeyMsg
	switch key {
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case "pgup":
		msg = tea.KeyMsg{Type: tea.KeyPgUp}
	case "pgdown":
		msg = tea.KeyMsg{Type: tea.KeyPgDown}
	case "home":
		msg = tea.KeyMsg{Type: tea.KeyHome}
	case "end":
		msg = tea.KeyMsg{Type: tea.KeyEnd}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	m, _ = sendKey(t, m, msg)
	return m
}

func plainView(m Model) string { return ansi.Strip(m.View()) }

func TestListScrollKeepsCursorVisible(t *testing.T) {
	m := scrollModel(t, 40, 20)
	for step := 0; step < 45; step++ {
		label := m.rows[m.cursor].label
		if !strings.Contains(plainView(m), "▸ "+label) {
			t.Fatalf("step %d: selected %q not visible", step, label)
		}
		m = scrollPress(t, m, "down")
	}
	for step := 0; step < 45; step++ {
		label := m.rows[m.cursor].label
		if !strings.Contains(plainView(m), "▸ "+label) {
			t.Fatalf("up step %d: selected %q not visible", step, label)
		}
		m = scrollPress(t, m, "up")
	}
}

func TestListWindowStaysPutInsideWindow(t *testing.T) {
	m := scrollModel(t, 40, 20)
	for i := 0; i < 25; i++ {
		m = scrollPress(t, m, "down")
	}
	off := m.listOffset
	if off == 0 {
		t.Fatal("expected the window to have scrolled")
	}
	for i := 0; i < 3; i++ {
		m = scrollPress(t, m, "up")
		if m.listOffset != off {
			t.Fatalf("offset moved from %d to %d while cursor stayed in window", off, m.listOffset)
		}
	}
	for i := 0; i < 3; i++ {
		m = scrollPress(t, m, "down")
		if m.listOffset != off {
			t.Fatalf("offset moved from %d to %d on the way back down", off, m.listOffset)
		}
	}
}

func TestListScrollUpShowsGroupHeader(t *testing.T) {
	m := scrollModel(t, 40, 20)
	m = scrollPress(t, m, "end")
	// Walk up until the cursor lands on the first command of a group.
	for i := 0; i < 40; i++ {
		m = scrollPress(t, m, "up")
		if m.cursor > 0 && m.rows[m.cursor-1].isHeader && m.cursor != firstSelectable(m.rows) {
			hdr := strings.ToUpper(m.rows[m.cursor-1].label)
			if !strings.Contains(plainView(m), hdr) {
				t.Fatalf("header %q not visible with cursor on %q", hdr, m.rows[m.cursor].label)
			}
			return
		}
	}
	t.Fatal("never reached a group's first command")
}

func TestListFilterLinePinned(t *testing.T) {
	m := scrollModel(t, 40, 20)
	m = scrollPress(t, m, "/")
	m = scrollPress(t, m, "c")
	m = scrollPress(t, m, "m")
	for i := 0; i < 20; i++ {
		m, _ = sendKey(t, m, tea.KeyMsg{Type: tea.KeyDown}) // still filtering: ignored
	}
	m.filtering = false
	for i := 0; i < 25; i++ {
		m = scrollPress(t, m, "down")
	}
	if m.listOffset == 0 {
		t.Fatal("expected scrolling")
	}
	lines := strings.Split(plainView(m), "\n")
	if !strings.Contains(lines[2], "/ cm") {
		t.Fatalf("filter line not pinned at top: %q", lines[2])
	}
	if !strings.Contains(plainView(m), "▸ "+m.rows[m.cursor].label) {
		t.Fatal("cursor not visible under the filter line")
	}
}

func TestListResizeKeepsCursorAndClampsOffset(t *testing.T) {
	m := scrollModel(t, 40, 20)
	for i := 0; i < 30; i++ {
		m = scrollPress(t, m, "down")
	}
	m = sized(t, m, 100, 60)
	if m.listOffset != 0 {
		t.Fatalf("everything fits but offset = %d", m.listOffset)
	}
	m = sized(t, m, 100, 15)
	if !strings.Contains(plainView(m), "▸ "+m.rows[m.cursor].label) {
		t.Fatal("cursor not visible after shrinking")
	}
	m = sized(t, m, 100, 60)
	if m.listOffset != 0 {
		t.Fatalf("offset = %d after growing back", m.listOffset)
	}
}

func TestListPagingAndJumps(t *testing.T) {
	m := scrollModel(t, 40, 20)
	first, last := firstSelectable(m.rows), lastSelectable(m.rows)
	if m.cursor != first {
		t.Fatalf("start cursor %d, want %d", m.cursor, first)
	}
	h := m.listHeight()
	m = scrollPress(t, m, "pgdown")
	want := first
	for i := 0; i < h; i++ {
		want++
		for m.rows[want].isHeader {
			want++
		}
	}
	if m.cursor != want {
		t.Fatalf("pgdown cursor %d, want %d", m.cursor, want)
	}
	m = scrollPress(t, m, "pgup")
	if m.cursor != first {
		t.Fatalf("pgup cursor %d, want %d", m.cursor, first)
	}
	m = scrollPress(t, m, "pgup")
	if m.cursor != first {
		t.Fatalf("pgup clamp cursor %d", m.cursor)
	}
	for _, k := range []string{"end", "G"} {
		m = scrollPress(t, m, "home")
		m = scrollPress(t, m, k)
		if m.cursor != last {
			t.Fatalf("%s cursor %d, want %d", k, m.cursor, last)
		}
		m = scrollPress(t, m, "pgdown")
		if m.cursor != last {
			t.Fatalf("pgdown clamp cursor %d", m.cursor)
		}
		for _, k2 := range []string{"home", "g"} {
			m = scrollPress(t, m, k2)
			if m.cursor != first {
				t.Fatalf("%s cursor %d, want %d", k2, m.cursor, first)
			}
			m = scrollPress(t, m, k)
		}
	}
}

func TestListTitleScrollHint(t *testing.T) {
	title := func(m Model) string { return strings.Split(plainView(m), "\n")[1] }
	m := scrollModel(t, 40, 20)
	if !strings.Contains(title(m), "[1] Commands ↓") {
		t.Fatalf("top: %q", title(m))
	}
	for i := 0; i < 15; i++ {
		m = scrollPress(t, m, "down")
	}
	if !strings.Contains(title(m), "[1] Commands ↕") {
		t.Fatalf("middle: %q", title(m))
	}
	m = scrollPress(t, m, "end")
	if !strings.Contains(title(m), "[1] Commands ↑") {
		t.Fatalf("bottom: %q", title(m))
	}
	m = sized(t, m, 100, 80)
	if strings.ContainsAny(title(m), "↑↓↕") {
		t.Fatalf("fits: %q", title(m))
	}
}

func TestListFilterLineAppearingKeepsCursorVisible(t *testing.T) {
	m := scrollModel(t, 40, 20)
	m = scrollPress(t, m, "end")
	m = scrollPress(t, m, "/")
	if !strings.Contains(plainView(m), "▸ "+m.rows[m.cursor].label) {
		t.Fatal("cursor not visible after / opened the filter line")
	}
	m, _ = sendKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // empty query: the line goes away
	view := plainView(m)
	if !strings.Contains(view, "▸ "+m.rows[m.cursor].label) {
		t.Fatal("cursor not visible after enter closed the filter line")
	}
	// The list is longer than the window, so no blank gap at the bottom.
	lines, _, _ := m.listLines(m.listWidth())
	if m.listOffset+m.listHeight() > len(lines) {
		t.Fatalf("offset %d leaves a gap (height %d, %d lines)", m.listOffset, m.listHeight(), len(lines))
	}
	if m.listOffset != len(lines)-m.listHeight() {
		t.Fatalf("offset %d, want window flush with the end (%d)", m.listOffset, len(lines)-m.listHeight())
	}
}

func TestListTinyHeightDoesNotPanic(t *testing.T) {
	for _, h := range []int{3, 5, 6, 7} {
		m := scrollModel(t, 40, h)
		for _, k := range []string{"down", "end", "pgup", "pgdown", "home", "/", "x"} {
			m = scrollPress(t, m, k)
			_ = m.View()
		}
		m, _ = sendKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		_ = m.View()
	}
	m := scrollModel(t, 40, 5)
	if m.listHeight() != 0 {
		t.Skipf("height %d, not the zero-row case", m.listHeight())
	}
	start := m.cursor
	m = scrollPress(t, m, "pgdown")
	if m.cursor == start {
		t.Fatal("pgdown did not move with a zero-height list")
	}
}

func TestListReloadWhileScrolled(t *testing.T) {
	m := scrollModel(t, 40, 20)
	for i := 0; i < 25; i++ {
		m = scrollPress(t, m, "down")
	}
	off, id := m.listOffset, currentID(m)
	if off == 0 {
		t.Fatal("expected scrolling")
	}
	m = m.applyLoaded(&Loaded{Groups: manyGroups(40)})
	if m.listOffset != off || currentID(m) != id {
		t.Fatalf("reload moved offset %d->%d or cursor %q->%q", off, m.listOffset, id, currentID(m))
	}

	// Commands vanish above the cursor: it must stay on screen.
	groups := manyGroups(40)
	groups[0].Commands = groups[0].Commands[8:]
	groups[1].Commands = groups[1].Commands[3:]
	m = m.applyLoaded(&Loaded{Groups: groups})
	if currentID(m) != id {
		t.Fatalf("cursor %q, want %q", currentID(m), id)
	}
	if !strings.Contains(plainView(m), "▸ "+m.rows[m.cursor].label) {
		t.Fatal("cursor not visible after reload removed commands above it")
	}
	lines, _, _ := m.listLines(m.listWidth())
	if m.listOffset > len(lines)-m.listHeight() {
		t.Fatalf("offset %d not clamped", m.listOffset)
	}
}
