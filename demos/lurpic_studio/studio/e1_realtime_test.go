package studio

import (
	"image"
	"testing"
	"time"

	"codeburg.org/lexbit/lurpicui/demos/lurpic_studio/state"
	"codeburg.org/lexbit/lurpicui/facet"
	"codeburg.org/lexbit/lurpicui/gfx"
	"codeburg.org/lexbit/lurpicui/internal/testkit"
	"codeburg.org/lexbit/lurpicui/store"
	"codeburg.org/lexbit/lurpicui/theme"
)

// newE1Harness builds the E1 facet over the seed and runs one frame.
func newE1Harness(t *testing.T) (*Realtime, *testkit.Harness) {
	scope := store.NewScope()
	t.Helper()
	appState := state.NewAppState(scope, seedRows(t))
	e := NewRealtimeFacet(scope, appState, testkit.TestTextService(t, testkit.TestFontRegistry(t)), theme.DefaultResolvedContext())
	h := testkit.NewStandardHarness(t, scope, 640, 480, e)
	h.RunFrame()
	return e, h
}

// linePoints returns the projected data points of the active line series
// across both its single-point (DrawPoints) and polyline (DrawPolyline) forms.
// The windowed chart shows one point for a lone in-window row. It reads the
// retained projection output of the most recent frame (RX-1 P5).
func linePoints(t *testing.T, h *testkit.Harness, e *Realtime) []gfx.Point {
	t.Helper()
	cmds := h.Runtime().LastOutputCommands(e.Canvas().Line().Base().ID())
	if len(cmds) == 0 {
		return nil
	}
	for _, c := range cmds {
		switch cmd := c.(type) {
		case gfx.DrawPolyline:
			return cmd.Points
		case gfx.DrawPoints:
			return cmd.Points
		}
	}
	return nil
}

func projectedPointCount(t *testing.T, h *testkit.Harness, e *Realtime) int {
	return len(linePoints(t, h, e))
}

// TestRealtime_tickRechartsWithoutRelayout asserts the FR-rt isolation
// property end-to-end: a feed tick appends a row inside the live window, the
// windowed chart re-projects it, and the frame ran no layout pass (the tick
// dirties projection only — the canvas and shell are not re-laid-out).
// The feed-legend List legitimately re-lays when its bucket items change
// (RX-1 F-dirtylayout-routing), so the assertion scopes FR-rt to the chart
// canvas: the canvas re-projects with DirtyProjection and never DirtyLayout.
func TestRealtime_tickRechartsWithoutRelayout(t *testing.T) {
	e, h := newE1Harness(t)
	before := e.appState.Rows.Len()
	pointsBefore := projectedPointCount(t, h, e)

	sink := NewDirtySink(10)
	h.Runtime().EnableDiagnostics(sink)
	e.Feed().OnTick(100 * time.Millisecond)
	h.RunUntilEventually(func() bool { return e.appState.Rows.Len() == before+1 }, 60, 10*time.Second)

	if got := projectedPointCount(t, h, e); got != pointsBefore+1 {
		t.Fatalf("line points = %d, want %d (chart re-projected the new row)", got, pointsBefore+1)
	}
	// FR-rt: in every tick wave the chart canvas re-projected (DirtyProjection)
	// and was never re-laid-out.
	canvasID := e.Canvas().Base().ID()
	sawCanvas := false
	for _, snap := range sink.Snapshots() {
		flags, present := snap.Dirty[canvasID]
		if !present {
			continue
		}
		sawCanvas = true
		if flags&facet.DirtyLayout != 0 {
			t.Fatalf("tick re-laid-out the chart canvas (flags=%v); FR-rt violated", flags)
		}
		if flags&facet.DirtyProjection == 0 {
			t.Fatalf("tick did not re-project the chart canvas (flags=%v)", flags)
		}
	}
	if !sawCanvas {
		t.Fatal("no tick wave included the chart canvas")
	}
}

// TestRealtime_liveTailPauseAndJumpToLive drives the live-tail loop through
// the real gestures (FR-window): a pan/zoom gesture sets Paused so the feed's
// AnchorLiveWindow freezes the window while rows keep appending; jump-to-live
// resets the domain and resumes the slide.
func TestRealtime_liveTailPauseAndJumpToLive(t *testing.T) {
	e, h := newE1Harness(t)
	plot := e.Canvas().PlotRect()
	if plot.IsEmpty() {
		t.Fatal("chart plot is empty; cannot drive a pan gesture")
	}
	midY := plot.Min.Y + plot.Height()*0.5

	// A wheel zoom (a zoom gesture) must pause the live tail — without it the
	// next tick's AnchorLiveWindow would overwrite the zoom.
	zoomX := plot.Min.X + plot.Width()*0.5
	testkit.DriveScroll(h, zoomX, midY, 0, -40)
	if !e.appState.Paused.Get() {
		t.Fatal("wheel zoom did not set Paused (FR-window)")
	}
	windowBefore := e.appState.LiveWindow.Get()
	rowsBefore := e.appState.Rows.Len()

	e.Feed().OnTick(100 * time.Millisecond)
	h.RunUntilEventually(func() bool { return e.appState.Rows.Len() == rowsBefore+1 }, 60, 10*time.Second)
	if w := e.appState.LiveWindow.Get(); w != windowBefore {
		t.Fatalf("paused live window moved after a wheel zoom: %v -> %v", windowBefore, w)
	}

	// Jump to live: reset the domain to [now-W, now] and clear the pause.
	hi := float64(e.appState.Rows.All()[e.appState.Rows.Len()-1].Time.Unix())
	e.Canvas().ResetDomain([2]float64{hi - e.appState.WindowSeconds.Get(), hi})
	if e.appState.Paused.Get() {
		t.Fatal("jump-to-live did not clear Paused")
	}
	if w := e.appState.LiveWindow.Get(); w[1] != hi {
		t.Fatalf("jump-to-live domain = %v, want hi %v", w, hi)
	}

	// A pan gesture also pauses (FR-window). A drag must move beyond the
	// drag threshold to count as a pan.
	testkit.DriveDragFromTo(h, plot.Min.X+plot.Width()*0.2, midY, plot.Min.X+plot.Width()*0.4, midY)
	if !e.appState.Paused.Get() {
		t.Fatal("pan drag did not set Paused (FR-window)")
	}
	e.Canvas().ResetDomain([2]float64{hi - e.appState.WindowSeconds.Get(), hi})
}

// TestRealtime_selectionClickDoesNotPause asserts the FR-window over-trigger
// guard: a plain left-click that selects a point (chart → grid brush) must NOT
// pause the live tail — only a pan/zoom gesture may.
func TestRealtime_selectionClickDoesNotPause(t *testing.T) {
	e, h := newE1Harness(t)
	e.appState.Paused.Set(false)
	plot := e.Canvas().PlotRect()
	if plot.IsEmpty() {
		t.Fatal("chart plot is empty; cannot drive a selection click")
	}
	// Click on the plot center (no drag movement): a selection candidate.
	testkit.DriveClickAt(h, plot.Min.X+plot.Width()*0.5, plot.Min.Y+plot.Height()*0.5)
	if e.appState.Paused.Get() {
		t.Fatal("a plain selection click paused the live tail (over-trigger)")
	}
}

// TestRealtime_chartTypeGoldens pins the four series variants and proves they
// are mutually byte-distinct (NFR-determinism).
func TestRealtime_chartTypeGoldens(t *testing.T) {
	types := []string{"line", "area", "point", "bar"}
	images := map[string]*image.RGBA{}
	for _, ct := range types {
		scope := store.NewScope()
		probe := NewVizProbe(scope, seedRows(t), testkit.TestTextService(t, testkit.TestFontRegistry(t)), theme.DefaultResolvedContext())
		probe.ChartTypeStore().Set(ct)
		h := testkit.NewStandardHarness(t, scope, 640, 360, probe)
		h.RunFrame()
		testkit.AssertGolden(t, h.Surface(), "e1_"+ct)
		images[ct] = h.Surface().Capture()
	}
	for i := 0; i < len(types); i++ {
		for j := i + 1; j < len(types); j++ {
			if surfacesEqual(images[types[i]], images[types[j]]) {
				t.Fatalf("chart types %s and %s produced identical renders; variants do not discriminate", types[i], types[j])
			}
		}
	}
}

// TestRealtime_dialReshapeChangesChartType drives the E1 chart-reshape dial
// (the §3.3 placement: turn_dial · chart reshape · discrete positions):
// turning the dial to a new discrete position writes ChartType and the
// canvas re-projects the matching series. The dial's own pointer/keyboard
// mechanics are proven by marks/selection/turn_dial_test.go; this test owns
// the E1 wiring — dial store → ChartType → canvas series.
func TestRealtime_dialReshapeChangesChartType(t *testing.T) {
	e, h := newE1Harness(t)
	dial := e.Reshape()

	dial.Store().Set(float64(ChartBar))
	h.RunFrame()
	if got := e.ChartType().Get(); got != ChartBar.String() {
		t.Fatalf("dial position 3 set chart type %q, want %q", got, ChartBar.String())
	}
	if got := e.Canvas().ChartTypeStore().Get(); got != ChartBar.String() {
		t.Fatalf("canvas chart type = %q, want %q", got, ChartBar.String())
	}
	if e.Canvas().Bar().Base().LayoutRole().ArrangedBounds.IsEmpty() {
		t.Fatal("bar series is not arranged after the reshape")
	}

	// The reverse direction: a chart-type write from the controls radio
	// group turns the dial to the matching position (echo-guarded).
	e.ChartType().Set(ChartLine.String())
	h.RunFrame()
	if got := dial.Store().Get(); got != float64(ChartLine) {
		t.Fatalf("chart-type write turned dial to %v, want %v", got, float64(ChartLine))
	}
}

// TestRealtime_barAggregatesWindow asserts FR-viz: the bar chart aggregates the
// live window, not all retained rows. With the default 60s tail only the last
// seed row is visible (one band); widening the window to the whole seed makes
// every region band appear.
func TestRealtime_barAggregatesWindow(t *testing.T) {
	e, h := newE1Harness(t)
	e.Canvas().ChartTypeStore().Set("bar")
	h.RunFrame()
	e.flushWindowedDeriveds()
	h.RunFrame()

	visibleRegions := func() []string {
		out := make([]string, 0, 4)
		for _, region := range feedRegions {
			if !e.Canvas().Bar().BandRect(region).IsEmpty() {
				out = append(out, region)
			}
		}
		return out
	}
	// Default 60s live tail: only the last seed row (the "west" region) is in
	// the window, so exactly one band exists.
	if got := visibleRegions(); len(got) != 1 {
		t.Fatalf("default-window bar bands = %v, want exactly one (windowed aggregation)", got)
	}

	// Widen the window to the whole seed: all four regions gain bands.
	expandLiveWindow(t, e)
	settleChart(h)
	if got := visibleRegions(); len(got) != 4 {
		t.Fatalf("widened-window bar bands = %v, want all four regions", got)
	}
}

// TestRealtime_jumpToLiveButton drives the jump-to-live affordance (FR-window):
// a wheel zoom pauses the feed; clicking the jump icon button resets the
// x-domain to [now-W, now] and clears Paused.
func TestRealtime_jumpToLiveButton(t *testing.T) {
	e, h := newE1Harness(t)
	plot := e.Canvas().PlotRect()
	if plot.IsEmpty() {
		t.Fatal("chart plot is empty")
	}
	// A wheel zoom pauses the live tail.
	testkit.DriveScroll(h, plot.Min.X+plot.Width()*0.5, plot.Min.Y+plot.Height()*0.5, 0, -40)
	if !e.appState.Paused.Get() {
		t.Fatal("wheel zoom did not pause")
	}

	// Click the jump button in the bottom strip.
	jb := e.Jump().Base().LayoutRole().ArrangedBounds
	if jb.IsEmpty() {
		t.Fatal("jump-to-live button not arranged")
	}
	testkit.DriveClickAt(h, jb.Min.X+jb.Width()*0.5, jb.Min.Y+jb.Height()*0.5)
	if e.appState.Paused.Get() {
		t.Fatal("jump-to-live button did not clear Paused")
	}
	// The domain is back on the live tail: its hi is the latest row's time.
	hi := e.appState.LiveWindow.Get()[1]
	wantHi := float64(e.appState.Rows.All()[e.appState.Rows.Len()-1].Time.Unix())
	if hi != wantHi {
		t.Fatalf("jump-to-live domain hi = %v, want %v", hi, wantHi)
	}
}

// TestRealtime_tickRoleStreamsChart proves AC-1 end to end through the runtime's
// own tick mechanism, not a direct feed call: E1's tick role is armed by a
// phase-1 hook (the framework's rearmTicks pattern), and once the frame clock
// carries a real >= cadence delta, the runtime's tickFacets drives the armed
// role → feed → row append → chart re-project. This is the exact path the real
// app uses (the frame loop seeds the clock via FrameTimer.Wait; a headless
// harness must drive dt explicitly via SetFramePeriod).
func TestRealtime_tickRoleStreamsChart(t *testing.T) {
	e, h := newE1Harness(t)
	before := e.appState.Rows.Len()

	// Give every frame a delta >= the feed cadence. The runtime's tickFacets
	// resets the role after each tick, so arming is proven by the fact that
	// the frame path actually drives the feed: with the period, a frame's
	// phase-1 hook re-arms the role, tickFacets runs it with the delta, and a
	// row lands — the exact path the real app uses.
	h.SetFramePeriod(2 * DefaultFeedCadence)
	// Multiple rows can commit in one frame when the job workers run ahead of
	// the frame clock, so wait for at least one streamed row rather than exact
	// equality — a strict == before+1 spins until the wall timeout under load.
	h.RunUntilEventually(func() bool { return e.appState.Rows.Len() >= before+1 }, 60, 10*time.Second)
	if got := e.appState.Rows.Len(); got < before+1 {
		t.Fatalf("tick role did not stream a row: rows = %d, want >= %d", got, before+1)
	}

	// The windowed chart re-projected the streamed rows: one point per row in
	// the live window (at least the last seed row plus one streamed row).
	want := len(e.appState.VisibleRows.Get())
	if got := projectedPointCount(t, h, e); got != want || got < 2 {
		t.Fatalf("windowed line points = %d, want %d (>= 2 after streamed rows)", got, want)
	}
}
