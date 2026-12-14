package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nick318/meerkat/internal/dbclient"
	"github.com/nick318/meerkat/internal/resultsgrid"
	"github.com/nick318/meerkat/internal/uikit"
)

const (
	twoLines = "12 Dove Lane\nYork"
	// Longer than any lane is wide: a lane stops at 320 pixels.
	longLine = "a note that runs on well past the edge of the lane it sits in, and then some way further than that"
)

// withBigValues is withEditableResult over rows whose values the cells
// cut: one of two lines, one of a single long line.
func withBigValues(s *Shell) *QueryTab {
	tab := withEditableResult(s)
	tab.data = resultsgrid.NewGridData(
		[]string{"id", "email", "name"},
		[][]dbclient.Value{
			{dbclient.ValueInt(1), dbclient.ValueText("ada@example.com"), dbclient.ValueText(twoLines)},
			{dbclient.ValueInt(2), dbclient.ValueText("grace@example.com"), dbclient.ValueText(longLine)},
			{dbclient.ValueInt(3), dbclient.ValueText("edsger@example.com"), dbclient.ValueNull{}},
		},
	)
	tab.edit.base = tab.data
	return tab
}

func cardTester(t *testing.T, s *Shell) *ui.Tester {
	t.Helper()
	if err := uikit.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) { s.View(c) }, 1360, 880)
	tt.Frame()
	return tt
}

func TestAValueTheCellCutsIsEditedInTheCard(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	for _, at := range []struct {
		cell resultsgrid.Cell
		text string
	}{
		{resultsgrid.NewCell(0, 2), twoLines},
		{resultsgrid.NewCell(1, 2), longLine},
	} {
		tab.selection.Focus(at.cell)
		s.editCell()
		if tab.edit.cell != nil {
			t.Fatalf("%v: ⏎ opened the one-line field over a value it cannot show", at.cell)
		}
		if s.peek == nil || s.peek.edit == nil {
			t.Fatalf("%v: ⏎ opened no editor in the card", at.cell)
		}
		if got := s.peek.edit.text; got != at.text {
			t.Fatalf("%v: the card opened on %q", at.cell, got)
		}
		s.cancelPeek()
		if s.peek != nil {
			t.Fatalf("%v: ⎋ over an untouched draft left the card up", at.cell)
		}
	}

	// A value the cell shows whole still edits where it stands.
	tab.selection.Focus(resultsgrid.NewCell(1, 1))
	s.editCell()
	if tab.edit.cell == nil || s.peek != nil {
		t.Fatal("⏎ on a short value did not open the field over the cell")
	}
}

func TestTheCardTypesLineBreaksAndKeepsOnCmdEnter(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tt := cardTester(t, s)
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.editCell()
	tt.Frame()
	mustFind(t, tt, "⌘⏎ keeps · ⎋ puts back · ⌥⌘N NULL", "editing")

	// ⏎ is a line break here, not "keep" and not "close".
	tt.Key(0, ui.KeyEnter)
	tt.Type("UK")
	tt.Frame()
	if s.peek == nil || s.peek.edit == nil {
		t.Fatal("⏎ closed the editor")
	}
	want := twoLines + "\nUK"
	if got := s.peek.edit.text; got != want {
		t.Fatalf("the draft is %q, want %q", got, want)
	}
	if tab.staged() != 0 {
		t.Fatal("a draft was staged before it was kept")
	}
	mustFind(t, tt, "edited · not kept yet")

	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if s.peek != nil {
		t.Fatal("⌘⏎ left the card up")
	}
	if tab.staged() != 1 || !tab.data.Rows[0][2].Equal(dbclient.ValueText(want)) {
		t.Fatalf("staged = %d, painted %v", tab.staged(), tab.data.Rows[0][2])
	}
}

func TestEscapeOverAChangedDraftAsksOnce(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tt := cardTester(t, s)
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.editCell()
	tt.Frame()
	tt.Type("!")
	tt.Frame()

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.peek == nil {
		t.Fatal("one ⎋ threw a changed draft away")
	}
	mustFind(t, tt, "edited · ⎋ again discards the edit")

	// A keystroke is the user carrying on: the next ⎋ asks again.
	tt.Type("?")
	tt.Frame()
	if peekDiscardArmed(s.peek.edit) {
		t.Fatal("the discard stayed armed over a draft typed into since")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.peek == nil {
		t.Fatal("⎋ after a keystroke discarded without asking again")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.peek != nil {
		t.Fatal("the second ⎋ left the card up")
	}
	if tab.staged() != 0 {
		t.Fatal("a discarded draft was staged")
	}
}

func TestTheFieldHandsItsDraftToTheCard(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tt := cardTester(t, s)
	tab.selection.Focus(resultsgrid.NewCell(1, 1))
	s.editCell()
	tt.Frame()
	tt.Type(" and more")
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if tab.edit.cell != nil {
		t.Fatal("⇧⏎ left the field open")
	}
	if s.peek == nil || s.peek.edit == nil {
		t.Fatal("⇧⏎ in the field opened no editor in the card")
	}
	if got := s.peek.edit.text; got != "grace@example.com and more" {
		t.Fatalf("the card took %q", got)
	}
	// What the cell holds is still what ⎋ puts back.
	if !s.peekDraftChanged() {
		t.Fatal("a draft carried from the field reads as untouched")
	}
	tt.Type("!")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if !tab.data.Rows[1][1].Equal(dbclient.ValueText("grace@example.com and more!")) {
		t.Fatalf("painted %v", tab.data.Rows[1][1])
	}
}

func TestEnterInTheReadingCardEditsWhatCanBeEdited(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tt := cardTester(t, s)

	// ⇧⏎ reads; ⏎ in the card then edits.
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.peekCursor()
	tt.Frame()
	if s.peek == nil || s.peek.edit != nil {
		t.Fatal("⇧⏎ did not open the card to read")
	}
	mustFind(t, tt, "drag to mark · ⌘A all · ⏎ edits · ⎋ closes")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.peek == nil || s.peek.edit == nil {
		t.Fatal("⏎ in the card over an editable cell opened no editor")
	}
	s.cancelPeek()

	// A read-only connection takes no edit: ⏎ closes, as it always did.
	s.readOnly = true
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.peekCursor()
	tt.Frame()
	mustFind(t, tt, "drag to mark · ⌘A all · ⏎ or ⎋ closes")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.peek != nil {
		t.Fatal("⏎ in the card over a locked cell left it up")
	}
}

func TestNullFromTheCardStagesNull(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tt := cardTester(t, s)
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.editCell()
	tt.Frame()
	tt.Type("draft")
	tt.Key(ui.Cmd|ui.Alt, ui.KeyN)
	tt.Frame()
	if s.peek != nil {
		t.Fatal("⌥⌘N left the card up")
	}
	if _, null := tab.data.Rows[0][2].(dbclient.ValueNull); !null || tab.staged() != 1 {
		t.Fatalf("staged = %d, painted %v", tab.staged(), tab.data.Rows[0][2])
	}
}

func TestLeavingTheCardKeepsItsDraft(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	s.newQuery()
	tab := withBigValues(s)
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.editCell()
	s.peek.edit.text = "moved"

	// A close asks about it rather than taking it along.
	if s.guardClose(Close{Kind: CloseKindTab, Tab: tab.id}) {
		t.Fatal("the close did not ask about the card's draft")
	}
	if s.peek != nil || tab.staged() != 1 {
		t.Fatalf("staged = %d after the close asked", tab.staged())
	}
	s.confirm = nil
	s.handleAction(ShellRollbackTransaction)

	// A tab switch keeps it, as it keeps the field's.
	tab.selection.Focus(resultsgrid.NewCell(1, 2))
	s.editCell()
	s.peek.edit.text = "moved again"
	s.activate(0)
	if s.peek != nil {
		t.Fatal("the card followed the user to another tab")
	}
	if tab.staged() != 1 || !tab.data.Rows[1][2].Equal(dbclient.ValueText("moved again")) {
		t.Fatalf("staged = %d, painted %v", tab.staged(), tab.data.Rows[1][2])
	}

	// An untouched draft is nothing to keep.
	s.activate(1)
	s.handleAction(ShellRollbackTransaction)
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.editCell()
	s.activate(0)
	if tab.staged() != 0 {
		t.Fatal("an untouched draft was staged on the way out")
	}
}

func TestADoubleClickIsEnter(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tt := cardTester(t, s)
	twice := func(text string) {
		t.Helper()
		box, ok := tt.Find(text)
		if !ok {
			t.Fatalf("%q is not on screen; texts: %q", text, tt.Texts())
		}
		x, y := box.X+box.W/2, box.Y+box.H/2
		for range 2 {
			tt.Press(x, y)
			tt.Release(x, y)
		}
		tt.Frame()
	}

	twice("grace@example.com")
	if tab.edit.cell == nil || s.peek != nil {
		t.Fatal("a double click on a short value did not open the field over the cell")
	}
	// The field holds the keys the double click left it.
	tt.Type("x")
	tt.Frame()
	if got := tab.edit.cell.field.Text(); !strings.Contains(got, "x") {
		t.Fatalf("the field did not take the key: %q", got)
	}
	s.cancelCellEditor(tab.id)
	tt.Frame()

	// A cell that takes no edit opens the card, to read.
	s.readOnly = true
	tt.Frame()
	twice("edsger@example.com")
	if s.peek == nil || s.peek.edit != nil {
		t.Fatal("a double click on a locked cell did not open the card to read")
	}
}

func TestALineTooLongForTheCardIsReadNotEdited(t *testing.T) {
	// Many lines are fine however much they add up to; one line is not.
	if !cardEdits(strings.Repeat(strings.Repeat("x", 80)+"\n", 20_000)) {
		t.Fatal("a megabyte of short lines was refused")
	}
	if !cardEdits(strings.Repeat("é", peekEditLineChars)) {
		t.Fatal("a line at the limit was refused, counted in bytes")
	}
	huge := "{" + strings.Repeat(`"key": "value", `, 4_000) + "}"
	if cardEdits("short\n" + huge) {
		t.Fatal("a line past the limit was taken")
	}

	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tab.data = resultsgrid.NewGridData(
		[]string{"id", "email", "name"},
		[][]dbclient.Value{{dbclient.ValueInt(1), dbclient.ValueText("ada@example.com"), dbclient.ValueText(huge)}},
	)
	tab.edit.base = tab.data
	tt := cardTester(t, s)
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.editCell()
	tt.Frame()
	if tab.edit.cell != nil || s.peek == nil || s.peek.edit != nil {
		t.Fatal("⏎ over a line too long to edit did not open the card to read")
	}
	mustFind(t, tt, "a line is too long to edit here · ⏎ or ⎋ closes")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.peek != nil {
		t.Fatal("⏎ in that card left it up")
	}
}

func TestTheCardFooterSaysWhatHappenedToTheValue(t *testing.T) {
	over := "x"
	for want, at := range map[string]struct {
		edit    PeekEdit
		changed bool
		wasNull bool
	}{
		"editing":               {PeekEdit{text: "a", initial: "a"}, false, false},
		"edited · not kept yet": {PeekEdit{text: "b", initial: "a"}, true, false},
		"edited · was NULL":     {PeekEdit{text: "b"}, true, true},
		"was NULL · ⌘⏎ keeps an empty string": {PeekEdit{}, false, true},
		"edited · ⎋ again discards the edit":  {PeekEdit{text: "x", initial: "a", armed: &over}, true, false},
	} {
		if got := peekEditNote(&at.edit, at.changed, at.wasNull); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if got := peekEditMeta(3, &PeekEdit{text: "héllo", column: dbclient.EditColumn{Type: "text"}}); got != "row 3 · text · 5 characters" {
		t.Errorf("meta = %q", got)
	}
}

func TestTheShellRendersTheCardAsAnEditor(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withBigValues(s)
	tt := cardTester(t, s)
	tab.selection.Focus(resultsgrid.NewCell(0, 2))
	s.editCell()
	tt.Frame()
	mustFind(t, tt, "name", "editing")
	writeShellPNG(t, tt, "26-card-editor")
	tt.Type(", UK")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	mustFind(t, tt, "edited · ⎋ again discards the edit")
	writeShellPNG(t, tt, "27-card-editor-armed")
}

func TestARightClickOffersNull(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withEditableResult(s)
	tt := cardTester(t, s)
	rightClick := func(text string) {
		t.Helper()
		box, ok := tt.Find(text)
		if !ok {
			t.Fatalf("%q is not on screen; texts: %q", text, tt.Texts())
		}
		tt.RightClickAt(box.X+box.W/2, box.Y+box.H/2)
		tt.Frame()
	}

	// The menu is about the cell under the pointer, so the cursor goes
	// there, from wherever it was.
	tab.selection.Focus(resultsgrid.NewCell(0, 0))
	rightClick("Grace Hopper")
	if cursor, _ := tab.selection.Cursor(); cursor != resultsgrid.NewCell(1, 2) {
		t.Fatalf("the cursor is on %v after the right click", cursor)
	}
	if menu := tt.Menu(); len(menu) != 1 || menu[0] != "Set to NULL" {
		t.Fatalf("the menu is %q", menu)
	}
	if err := tt.ChooseMenuItem("Set to NULL"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, null := tab.data.Rows[1][2].(dbclient.ValueNull); !null || tab.staged() != 1 {
		t.Fatalf("staged = %d, painted %v", tab.staged(), tab.data.Rows[1][2])
	}
	// One cell, and no other: the row above is as it was.
	if !tab.data.Rows[0][2].Equal(dbclient.ValueText("Ada Lovelace")) {
		t.Fatalf("the row above reads %v", tab.data.Rows[0][2])
	}

	// A cell that is NULL already has nothing to set.
	if takes, why := s.cursorTakesNull(); takes || why != "" {
		t.Fatalf("a NULL cell offers NULL again (%v, %q)", takes, why)
	}
	tt.CloseMenu()

	// A column that refuses NULL greys the item and says why; choosing
	// it stages nothing.
	rightClick("ada@example.com")
	if takes, why := s.cursorTakesNull(); takes || why != "email is NOT NULL" {
		t.Fatalf("a NOT NULL column offers NULL (%v, %q)", takes, why)
	}
	if menu := tt.Menu(); len(menu) != 1 || menu[0] != "Set to NULL" {
		t.Fatalf("the menu is %q", menu)
	}
	if err := tt.ChooseMenuItem("Set to NULL"); err == nil {
		t.Fatal("the greyed item was chosen")
	}
	tt.CloseMenu()
	tt.Frame()
	if tab.staged() != 1 {
		t.Fatalf("staged = %d after the greyed item", tab.staged())
	}

	// A result that takes no edit has no menu at all.
	s.readOnly = true
	tt.Frame()
	rightClick("Ada Lovelace")
	if menu := tt.Menu(); menu != nil {
		t.Fatalf("a read-only result opened the menu %q", menu)
	}
}

func TestAColumnThatRefusesNullTakesNone(t *testing.T) {
	s := newViewTestShell(nil)
	s.newQuery()
	tab := withEditableResult(s)
	email := resultsgrid.NewCell(0, 1)

	// ⌥⌘N on the cursor's cell.
	tab.selection.Focus(email)
	s.setNull()
	if tab.staged() != 0 {
		t.Fatal("⌥⌘N staged NULL into a NOT NULL column")
	}

	// In the cell's field: the key does nothing, and the field stays.
	s.editCell()
	tab.edit.cell.field.SetText("draft@example.com")
	s.setNull()
	if tab.edit.cell == nil || tab.staged() != 0 {
		t.Fatal("⌥⌘N in the field closed it or staged NULL")
	}

	// In the card: the same, and the draft is still there.
	s.editorToCard()
	s.setNull()
	if s.peek == nil || s.peek.edit == nil || s.peek.edit.text != "draft@example.com" || tab.staged() != 0 {
		t.Fatal("⌥⌘N in the card closed it or staged NULL")
	}
	s.closePeek()

	// A boolean that refuses NULL takes two keys, not three.
	strict := dbclient.EditColumn{Name: "active", Bool: true, NotNull: true}
	if _, ok := boolKeyFor(strict, "n"); ok {
		t.Fatal("n is a key on a NOT NULL boolean")
	}
	if value, ok := boolKeyFor(strict, "t"); !ok || !value.Equal(dbclient.ValueText("true")) {
		t.Fatalf("t on a NOT NULL boolean: %v", value)
	}
	if _, ok := boolKeyFor(dbclient.EditColumn{Bool: true}, "n"); !ok {
		t.Fatal("n is no key on a boolean that takes NULL")
	}
}
