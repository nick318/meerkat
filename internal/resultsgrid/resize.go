package resultsgrid

// Resizing a lane by hand.
//
// A lane opens at the width its values measured, capped at
// maxColumnWidth, and that cap is right for a result nobody has looked at
// yet: one wide column must not take the pane. It is wrong the moment the
// user knows which column they are reading. So every lane's right edge in
// the header is a handle, and a drag on it sets the lane's width — past
// the cap as well as under the measure.
//
// **The width is the lane's, and everything reads it from one place.**
// `GridData.widths` is what the header and the rows lay out by, what
// [CellText] is cut to, what [GridData.ShowsWhole] answers from and what
// the pointer's cell is worked out from, so a drag changes all of them at
// once and a wider lane shows more of the value in it.
//
// The handle is the pane divider's: a 7px hitbox straddling the hairline,
// painting nothing until hovered or dragged, the resize cursor naming the
// gesture, and a double click putting the lane back to the width it
// measured.

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/nick318/meerkat/internal/theme"
)

// resizeHitbox is the width of a lane's resize handle. The hairline under
// it is 1px, which nobody can hit; the handle overhangs it by three pixels
// each way.
const resizeHitbox float32 = 7.

// resizeLine is the rule a handle paints while hovered or dragged.
const resizeLine float32 = 2.

// minResizeWidth is as narrow as a lane can be dragged: the cell's padding
// and room for a character and the ellipsis. Narrower, and the lane is a
// stripe with a handle nobody can find again.
const minResizeWidth float32 = 40.

// maxResizeWidth bounds a drag the other way. A cell shapes as many
// characters as its lane can show, so this is also the bound on what one
// cell costs a frame — a few hundred characters, whatever the value holds.
const maxResizeWidth float32 = 2400.

// laneResize is a resize drag in flight. It is the mouse's own state
// between one frame and the next, so it lives in [pointer]. `anchor` is
// where the pointer went down and `start` the lane's width at that moment,
// so the width follows the pointer's travel rather than jumping to it.
// `was` is the width the lane held before the press, which is not `start`
// for the last lane: that one is painted wider than it is.
type laneResize struct {
	column int
	start  float32
	anchor float32
	was    float32
}

// draggedWidth is the whole of the drag policy: the width the pointer's
// travel from the press asks for, held between the two bounds.
func draggedWidth(start, anchor, at float32) float32 {
	return clampF(start+at-anchor, minResizeWidth, maxResizeWidth)
}

// laidWidth is how wide a lane is on screen in a pane `viewport` wide.
// Every lane is its own width but the last, which takes whatever the pane
// has left — so a drag on the last lane starts from what is painted, not
// from a floor the user cannot see.
func (d *GridData) laidWidth(column int, viewport float32) float32 {
	if column < 0 || column >= len(d.widths) {
		return 0
	}
	width := d.widths[column]
	if column != len(d.widths)-1 {
		return width
	}
	left, _, _ := d.LaneSpan(column)
	return maxF(width, viewport-left)
}

// setWidth gives a lane a width. It writes into the slice every copy of
// this result shares ([GridData.WithRows]), so the result under staged
// edits and the one the grid paints stay one set of lanes.
func (d *GridData) setWidth(column int, width float32) {
	if column < 0 || column >= len(d.widths) {
		return
	}
	d.widths[column] = clampF(width, minResizeWidth, maxResizeWidth)
}

// fit puts a lane back to the width its values measured.
func (d *GridData) fit(column int) {
	if column < 0 || column >= len(d.widths) || column >= len(d.fitted) {
		return
	}
	d.widths[column] = d.fitted[column]
}

// KeepWidths carries the lanes the user sized by hand in `prev` over to
// this result, and answers this result.
//
// A re-run or a page turn answers with new rows under the same columns,
// and a lane that snapped back to its measure on every ⌘⏎ would be a lane
// the user sizes again on every ⌘⏎. **Only the same columns in the same
// order count**: a width is a statement about a column, and a result with
// other columns has none of them. A lane nobody touched is measured again
// from the new rows, as it always was.
func (d *GridData) KeepWidths(prev *GridData) *GridData {
	if prev == nil || len(d.Columns) == 0 || !slices.Equal(d.Columns, prev.Columns) {
		return d
	}
	for ix := range d.widths {
		if ix >= len(prev.widths) || ix >= len(prev.fitted) {
			break
		}
		if prev.widths[ix] != prev.fitted[ix] {
			d.widths[ix] = prev.widths[ix]
		}
	}
	return d
}

// resizeHandles builds one handle over each lane's right edge, as
// children of the header row.
//
// Go port: an absolute child of an element that follows a scroller
// (`ScrollWith`) does not move with it, so each handle is placed where its
// edge is on screen: the edge in the content, less how far the content has
// travelled. mygo's pointer capture gives the handle that took the press
// every move and the release, wherever the pointer goes, and holds its
// cursor for the press. An event's position is relative to the handle's
// own box, which moves with the edge it resizes — so `left`, where this
// frame put the box, is added back, and the drag reads the pointer's
// travel in the header's own frame, which stays put.
func resizeHandles(c *ui.Context, data *GridData, state *GridState, colors *theme.ThemeColors) {
	p := &state.pointer
	columns := state.columnsHandle()
	travelled := columns.Offset().X
	viewport := columns.Bounds.W
	last := len(data.widths) - 1
	edge := gutterWidth
	for ix := range data.widths {
		width := data.laidWidth(ix, viewport)
		edge += width
		// The last lane ends where the content does, and nothing past it
		// is on screen: its handle sits inside the edge, not across it.
		left := edge - travelled - resizeHitbox/2.
		justify := ui.Center
		if ix == last {
			left = edge - travelled - resizeHitbox
			justify = ui.End
		}
		dragging := p.resize != nil && p.resize.column == ix
		handle := ui.Row(c.Key("resize-" + strconv.Itoa(ix))).
			Absolute().
			Top(0).
			Left(left).
			Width(resizeHitbox).
			FillHeight().
			AlignItems(ui.Stretch).
			Justify(justify).
			Cursor(ui.CursorResizeColumn)
		hovered := handle.Hovered()
		handle.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				// Claimed either way: a press here is never also a click
				// on the header under it, which would mark the column.
				if ev.Clicks >= 2 {
					p.resize = nil
					data.fit(ix)
					return true
				}
				p.resize = &laneResize{column: ix, start: width, anchor: left + ev.X, was: data.widths[ix]}
				return true
			case ui.InputPointerMove:
				drag := p.resize
				if drag == nil || drag.column != ix {
					return false
				}
				// A button that came up somewhere nothing here heard about
				// ends the drag, rather than leaving the lane glued to the
				// pointer.
				if ev.Button != 0 {
					p.resize = nil
					return false
				}
				data.setWidth(ix, draggedWidth(drag.start, drag.anchor, left+ev.X))
				return true
			case ui.InputPointerUp:
				drag := p.resize
				if ev.Button != 0 || drag == nil || drag.column != ix {
					return false
				}
				p.resize = nil
				// The system took the press: nothing was let go of, so
				// nothing was chosen.
				if ev.Canceled {
					data.setWidth(ix, drag.was)
				}
				return true
			}
			return false
		})
		handle.Children(func() {
			line := ui.Box(c).Width(resizeLine).FillHeight()
			if dragging {
				line.Background(colors.AccentDeep.Color())
			} else if hovered {
				line.Background(colors.Accent.Color())
			}
		})
	}
}
