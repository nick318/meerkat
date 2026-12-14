// The value card as an editor: where a value of several lines, or one
// longer than its lane, is edited.
//
// The field over a cell is one line. It cannot break a line, a paste into
// it drops every line break, and it is as wide as the lane — so a
// pretty-printed `json`, an address or a paragraph of `text` has no
// editor there. The card already shows such a value whole; here it takes
// the edit as well.
//
// Three ways in, and they are the three places the user can be:
//
//   - **⏎ or a double click on a cell the lane cuts** opens the card as an
//     editor straight away ([Shell.editCell]). A value the cell shows
//     whole still edits where it stands.
//   - **⇧⏎ in the cell's field** carries what the field holds into the
//     card ([Shell.editorToCard]), for a value that outgrew the field
//     while it was being typed.
//   - **⏎ in a card that is only reading** turns it into an editor
//     ([Shell.peekEnter]), when the cell takes an edit.
//
// ⌘⏎ keeps and ⎋ puts back, the field's two answers on the chords a text
// area leaves free: ⏎ is a line break here. What is kept is **staged**,
// through [Shell.stageCell] — the card writes nothing to the server, as
// the field does not.
//
// **⎋ over a changed draft asks once.** A long edit lost to a stray key
// is the cost a one-line field never had, so the first ⎋ says what the
// second will do and the second does it. A keystroke in between is the
// user carrying on.
//
// **Leaving keeps.** A tab switch, the palette or a close that takes the
// card off the screen stages a changed draft, as a click elsewhere keeps
// the field's ([Shell.dropPeek]): leaving is not ⎋, and what is staged is
// then something every way out asks about.

package main

import (
	"strings"
	"unicode/utf8"

	"github.com/nick318/meerkat/internal/dbclient"
	"github.com/nick318/meerkat/internal/resultsgrid"
)

// editsInCard says a cell's value is edited in the card rather than in a
// field over the cell: the cell cuts it, so the field would too.
func editsInCard(tab *QueryTab, cell resultsgrid.Cell) bool {
	e := tab.edit
	ref := e.edits.Ref(cell.Row)
	if e.edits.IsDefault(ref, cell.Column) {
		return false
	}
	current, _ := e.edits.Value(ref, cell.Column, e.base.Rows)
	return !tab.data.ShowsWhole(cell.Column, editText(current))
}

// peekEditLineChars is the longest line the card will edit.
//
// The text area lays out the paragraphs in view and no others, so what a
// keystroke costs follows the **line** the caret is in, not the value: a
// megabyte in twenty thousand lines types at 20 ms a key, and a hundred
// kilobytes in one line at over 200 — a `jsonb` the server sent on one
// line. At this length a key is still under 40 ms. Past it the card
// reads the value and says why it does not edit it; a typed character
// still replaces it from the grid, and ⌥⌘N still clears it.
const peekEditLineChars int = 32_000

// cardEdits says the card's editor can hold `text` and stay live: see
// [peekEditLineChars].
func cardEdits(text string) bool {
	if len(text) <= peekEditLineChars {
		return true
	}
	for line := range strings.SplitSeq(text, "\n") {
		if len(line) > peekEditLineChars && utf8.RuneCountInString(line) > peekEditLineChars {
			return false
		}
	}
	return true
}

// openCardEditor opens the card as an editor on a cell that takes an
// edit. `carried` is a draft begun in the cell's field; nil starts from
// what the cell holds. False when the editor did not open: something
// else has the keys, or a line of the value is too long to edit here.
func (s *Shell) openCardEditor(tab *QueryTab, rule dbclient.Editability, cell resultsgrid.Cell, carried *string) bool {
	// Each of those is already the thing taking keys while it is up.
	if s.palette != nil || s.confirm != nil {
		return false
	}
	e := tab.edit
	ref := e.edits.Ref(cell.Row)
	current, _ := e.edits.Value(ref, cell.Column, e.base.Rows)
	initial := ""
	if !e.edits.IsDefault(ref, cell.Column) {
		initial = editText(current)
	}
	text := initial
	if carried != nil {
		text = *carried
	}
	if !cardEdits(text) {
		return false
	}
	s.peekSerial++
	e.cell = nil
	s.columnFind = nil
	s.peek = &Peek{
		tab:  tab.id,
		cell: cell,
		edit: &PeekEdit{
			text:    text,
			initial: initial,
			was:     current,
			column:  rule.Target.Columns[rule.Columns[cell.Column].Attnum],
			serial:  s.peekSerial,
		},
	}
	s.peek.edit.focus.Focus()
	return true
}

// peekEditTab is the tab the card is editing in, when it still takes the
// edit: the active tab, the card's own, with the cell still editable.
func (s *Shell) peekEditTab() (*QueryTab, bool) {
	peek := s.peek
	if peek == nil {
		return nil, false
	}
	tab, rule, ok := s.activeEdit()
	if !ok || tab.id != peek.tab || !cellEditable(tab, rule, peek.cell) {
		return nil, false
	}
	return tab, true
}

// peekEnter is ⏎ in a card that is reading: the editor when the cell
// takes an edit, and the way out when it does not — which is what ⏎ in
// the grid means on either kind of cell.
func (s *Shell) peekEnter() {
	peek := s.peek
	if peek == nil || peek.edit != nil {
		return
	}
	tab, ok := s.peekEditTab()
	if !ok || !s.openCardEditor(tab, s.editRule(tab), peek.cell, nil) {
		s.closePeek()
	}
}

// editorToCard is ⇧⏎ in the cell's field: the card takes what the field
// holds, and the edit carries on there. A draft the card will not edit
// stays in the field, which is still holding it.
func (s *Shell) editorToCard() {
	tab, rule, ok := s.activeEdit()
	if !ok || tab.edit.cell == nil {
		return
	}
	ed := tab.edit.cell
	text := ed.field.Text()
	s.openCardEditor(tab, rule, ed.cell, &text)
}

// peekDraftChanged says the card holds an edit nobody has kept yet.
func (s *Shell) peekDraftChanged() bool {
	return s.peek != nil && s.peek.edit != nil && s.peek.edit.text != s.peek.edit.initial
}

// stagePeekDraft stages what the card holds; false when the cell no
// longer takes an edit, and nothing was staged.
func (s *Shell) stagePeekDraft(value dbclient.Value) bool {
	tab, ok := s.peekEditTab()
	if !ok {
		return false
	}
	s.stageCell(tab, s.peek.cell, value)
	return true
}

// keepPeek is ⌘⏎ in the card's editor: the draft is staged and the card
// goes. A cell that stopped taking edits under the card — an apply went
// out — keeps the card up instead, so the draft is not thrown away by
// the key that asked to keep it.
func (s *Shell) keepPeek() {
	if s.peek == nil || s.peek.edit == nil {
		return
	}
	if !s.stagePeekDraft(dbclient.ValueText(s.peek.edit.text)) {
		return
	}
	s.closePeek()
}

// cancelPeek is ⎋ in the card's editor, and a click outside it. An
// untouched draft goes at once; a changed one goes on the second ask.
func (s *Shell) cancelPeek() {
	peek := s.peek
	if peek == nil || peek.edit == nil {
		return
	}
	edit := peek.edit
	if edit.text == edit.initial || peekDiscardArmed(edit) {
		s.closePeek()
		return
	}
	over := edit.text
	edit.armed = &over
	// A click on the scrim took the focus off the text area; the user
	// was told to press a key, so the keys go back where they answer.
	edit.focus.Focus()
}

// peekDiscardArmed says the next ⎋ discards: one was pressed over this
// same draft. A plain function over the editor, so the rule is argued
// with in a test.
func peekDiscardArmed(edit *PeekEdit) bool {
	return edit.armed != nil && *edit.armed == edit.text
}

// dropPeek takes the card off the screen for something else — a tab
// switch, the palette, a close. A changed draft is staged first, as the
// cell's field keeps what it holds when the user clicks away.
func (s *Shell) dropPeek() {
	if s.peekDraftChanged() {
		s.stagePeekDraft(dbclient.ValueText(s.peek.edit.text))
	}
	s.peek = nil
}
