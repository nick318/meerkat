package resultsgrid

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/nick318/meerkat/internal/dbclient"
)

func TestADraggedWidthFollowsThePointersTravelBetweenTheBounds(t *testing.T) {
	cases := []struct {
		start, anchor, at, want float32
	}{
		// The travel, not the position: a press off the edge's centre does
		// not jump the lane.
		{120, 300, 300, 120},
		{120, 300, 360, 180},
		{120, 300, 250, 70},
		// Held at the floor and at the ceiling.
		{120, 300, 0, minResizeWidth},
		{120, 300, 9000, maxResizeWidth},
		// Past the cap a measured lane stops at: a hand may go further.
		{maxColumnWidth, 0, 200, maxColumnWidth + 200},
	}
	for _, c := range cases {
		if got := draggedWidth(c.start, c.anchor, c.at); got != c.want {
			t.Errorf("draggedWidth(%v, %v, %v) = %v, want %v", c.start, c.anchor, c.at, got, c.want)
		}
	}
}

func TestTheLastLaneIsAsWideAsThePaneLeavesIt(t *testing.T) {
	data := NewGridData(
		[]string{"id", "name"},
		[][]dbclient.Value{{dbclient.ValueInt(1), dbclient.ValueText("ada")}},
	)
	if got := data.laidWidth(0, 1000); got != data.widths[0] {
		t.Errorf("an inner lane is %v wide on screen, want its own %v", got, data.widths[0])
	}
	left, _, _ := data.LaneSpan(1)
	if got, want := data.laidWidth(1, 1000), 1000-left; got != want {
		t.Errorf("the last lane is %v wide in a 1000px pane, want the slack %v", got, want)
	}
	// A pane narrower than the content leaves the last lane its own width.
	if got := data.laidWidth(1, 60); got != data.widths[1] {
		t.Errorf("the last lane is %v wide in a narrow pane, want its own %v", got, data.widths[1])
	}
	if got := data.laidWidth(2, 1000); got != 0 {
		t.Errorf("a lane that is not there is %v wide", got)
	}
}

func TestAResizedLaneKeepsItsWidthUnderTheSameColumns(t *testing.T) {
	rows := [][]dbclient.Value{{dbclient.ValueInt(1), dbclient.ValueText("ada")}}
	first := NewGridData([]string{"id", "name"}, rows)
	measured := first.widths[0]
	first.setWidth(1, 500)

	// The same columns: the lane sized by hand carries, the other is
	// measured again.
	wider := [][]dbclient.Value{{dbclient.ValueInt(1234567890123), dbclient.ValueText("ada")}}
	again := NewGridData([]string{"id", "name"}, wider).KeepWidths(first)
	if again.widths[1] != 500 {
		t.Errorf("the resized lane came back %v wide, want 500", again.widths[1])
	}
	if again.widths[0] == measured {
		t.Errorf("the untouched lane kept %v, want it measured from the new rows", measured)
	}
	// And it carries again from there, though the measure under it moved.
	third := NewGridData([]string{"id", "name"}, rows).KeepWidths(again)
	if third.widths[1] != 500 {
		t.Errorf("the resized lane came back %v wide the second time, want 500", third.widths[1])
	}

	// Other columns: a width is a statement about a column, so none carry.
	other := NewGridData([]string{"id", "email"}, rows).KeepWidths(first)
	if other.widths[1] == 500 {
		t.Error("a width carried over to a result with other columns")
	}
	if got := NewGridData([]string{"id", "name"}, rows).KeepWidths(nil); got == nil {
		t.Error("KeepWidths(nil) answered nil")
	}
}

func TestAResizeReachesTheResultUnderStagedEdits(t *testing.T) {
	base := NewGridData(
		[]string{"id", "name"},
		[][]dbclient.Value{{dbclient.ValueInt(1), dbclient.ValueText("ada")}},
	)
	shown := base.WithRows(base.Rows)
	shown.setWidth(1, 400)
	if base.widths[1] != 400 {
		t.Errorf("the result under the edits is %v wide, want the 400 the painted one was given", base.widths[1])
	}
	shown.fit(1)
	if base.widths[1] != base.fitted[1] {
		t.Errorf("fit left %v, want the measure %v", base.widths[1], base.fitted[1])
	}
}

// longHarness is a grid whose second lane holds a value far longer than a
// measured lane shows.
func longHarness() (*harness, string) {
	long := strings.Repeat("abcdefghij", 12)
	h := &harness{
		data: NewGridData(
			[]string{"id", "body", "tail"},
			[][]dbclient.Value{
				{dbclient.ValueInt(1), dbclient.ValueText(long), dbclient.ValueText("x")},
				{dbclient.ValueInt(2), dbclient.ValueText("short"), dbclient.ValueText("y")},
			},
		),
		state: NewGridState(),
	}
	return h, long
}

// laneEdge is the window x of a lane's right edge, unscrolled.
func (h *harness) laneEdge(column int) float32 {
	left, width, _ := h.data.LaneSpan(column)
	return left + width
}

// painted is the text the grid paints that starts with `prefix`.
func painted(tt *ui.Tester, prefix string) string {
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, prefix) {
			return text
		}
	}
	return ""
}

func TestDraggingALanesEdgeResizesItAndTheCellShowsMore(t *testing.T) {
	h, long := longHarness()
	tt := ui.NewTester(h.view, 1200, 300)
	tt.Frame()
	if h.data.widths[1] != maxColumnWidth {
		t.Fatalf("the long lane opened %v wide, want the cap %v", h.data.widths[1], maxColumnWidth)
	}
	before := painted(tt, "abcdefghij")
	if before == "" || before == long {
		t.Fatalf("the capped lane paints %q, want a cut of the value", before)
	}

	edge := h.laneEdge(1)
	// A pixel off the hairline, to show the press does not jump the lane.
	tt.Press(edge+2, HeaderHeight/2)
	tt.Frame()
	if h.state.pointer.resize == nil {
		t.Fatal("a press on a lane's edge did not start a resize")
	}
	if tt.Cursor() != ui.CursorResizeColumn {
		t.Errorf("cursor %v over a held edge, want the column resize", tt.Cursor())
	}
	tt.Move(edge+2+200, HeaderHeight/2)
	tt.Frame()
	// Twice, and far off the header: the width must follow the pointer's
	// travel and not creep as the handle moves under it.
	tt.Move(edge+2+300, 250)
	tt.Frame()
	if got, want := h.data.widths[1], maxColumnWidth+300; absF(got-want) > 0.01 {
		t.Fatalf("the lane is %v wide after a 300px drag, want %v", got, want)
	}
	after := painted(tt, "abcdefghij")
	if len(after) <= len(before) {
		t.Errorf("the wider lane paints %d characters, the capped one painted %d", len(after), len(before))
	}
	if !h.data.ShowsWhole(1, long[:60]) {
		t.Error("a value the wider lane shows whole still reads as cut")
	}
	tt.Release(edge+2+300, 250)
	tt.Frame()
	if h.state.pointer.resize != nil {
		t.Fatal("the release did not end the resize")
	}
	// The next lane starts where the resized one ends.
	if left, _, _ := h.data.LaneSpan(2); left != h.laneEdge(1) {
		t.Errorf("the next lane starts at %v, want %v", left, h.laneEdge(1))
	}
	// Neither the press nor the release was a click on a header or a cell.
	if len(h.hits) != 0 {
		t.Errorf("a resize reported hits: %v", h.hits)
	}
	savePNG(t, tt, "resize.png")

	// Narrower than the measure as well, down to the floor.
	edge = h.laneEdge(1)
	tt.Press(edge, HeaderHeight/2)
	tt.Frame()
	tt.Move(0, HeaderHeight/2)
	tt.Frame()
	tt.Release(0, HeaderHeight/2)
	tt.Frame()
	if got := h.data.widths[1]; got != minResizeWidth {
		t.Fatalf("the lane is %v wide dragged to the left edge, want the floor %v", got, minResizeWidth)
	}
	savePNG(t, tt, "resize-narrow.png")

	// A double click puts the lane back to what it measured.
	edge = h.laneEdge(1)
	tt.Press(edge, HeaderHeight/2)
	tt.Release(edge, HeaderHeight/2)
	tt.Press(edge, HeaderHeight/2)
	tt.Release(edge, HeaderHeight/2)
	tt.Frame()
	if got := h.data.widths[1]; got != maxColumnWidth {
		t.Fatalf("the lane is %v wide after a double click on its edge, want the measured %v", got, maxColumnWidth)
	}
	if len(h.hits) != 0 {
		t.Errorf("a double click on an edge reported hits: %v", h.hits)
	}
}

func TestAnEdgeIsResizedWhereItIsOnScreenAfterAScroll(t *testing.T) {
	h := newHarness(20, 12)
	tt := ui.NewTester(h.view, 600, 300)
	tt.Frame()
	h.state.Reveal(NewCell(0, 8), h.data)
	tt.Frame()
	travelled := h.state.scroll.State.X
	if travelled <= 0 {
		t.Fatal("revealing lane 8 did not scroll the pane")
	}
	was := h.data.widths[7]
	edge := h.laneEdge(7) - travelled
	tt.Press(edge, HeaderHeight/2)
	tt.Frame()
	tt.Move(edge+50, HeaderHeight/2)
	tt.Frame()
	tt.Release(edge+50, HeaderHeight/2)
	tt.Frame()
	// The pointer's place is the handle's own and where the frame put it,
	// added back: a rounding apart, never a pixel.
	if got := h.data.widths[7]; absF(got-(was+50)) > 0.01 {
		t.Fatalf("lane 7 is %v wide after a 50px drag in a scrolled pane, want %v", got, was+50)
	}
	for ix, width := range h.data.widths {
		if ix != 7 && width != h.data.fitted[ix] {
			t.Errorf("lane %d moved to %v", ix, width)
		}
	}
}

func TestTheLastLanesEdgeIsAtThePanesEdge(t *testing.T) {
	h := newHarness(5, 3)
	tt := ui.NewTester(h.view, 900, 300)
	tt.Frame()
	left, _, _ := h.data.LaneSpan(2)
	// The last lane takes the slack, so its edge is the pane's.
	tt.Press(900-2, HeaderHeight/2)
	tt.Frame()
	if h.state.pointer.resize == nil || h.state.pointer.resize.column != 2 {
		t.Fatalf("a press at the pane's edge started %+v, want a resize of the last lane", h.state.pointer.resize)
	}
	tt.Move(900-2+80, HeaderHeight/2)
	tt.Frame()
	tt.Release(900-2+80, HeaderHeight/2)
	tt.Frame()
	if got, want := h.data.widths[2], 900-left+80; absF(got-want) > 0.01 {
		t.Fatalf("the last lane is %v wide, want what was painted and 80 more: %v", got, want)
	}
	if h.state.scroll.MaxOffset().X <= 0 {
		t.Error("a last lane dragged past the pane does not scroll sideways")
	}
}
