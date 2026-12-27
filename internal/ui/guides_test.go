package ui

import (
	"math"
	"slices"
	"testing"

	"apple-panic/internal/sim"
)

func TestAlignmentGuideSegmentsVisibleThroughAlignedHoles(t *testing.T) {
	single := alignmentGuideSegments([]sim.Hole{
		{FloorIdx: 2, X: 52, Stage: 5},
	}, nil)
	stacked := alignmentGuideSegments([]sim.Hole{
		{FloorIdx: 4, X: 52, Stage: 5},
		{FloorIdx: 2, X: 52, Stage: 5},
		{FloorIdx: 3, X: 52, Stage: 5},
	}, nil)

	if len(single) == 0 || len(stacked) == 0 {
		t.Fatalf("expected non-empty segments")
	}

	// Stacked open holes on floors 2, 3, and 4 should form one continuous,
	// evenly spaced dashed line passing through every open hole.
	for i, seg := range stacked {
		if seg.H != guideDashHeight {
			t.Fatalf("stacked segment %d has height %v, want %d", i, seg.H, guideDashHeight)
		}
		if seg.Y+seg.H > sim.GroundFloorY {
			t.Fatalf("stacked segment %d [%v,%v) extends past GroundFloorY (%d)", i, seg.Y, seg.Y+seg.H, sim.GroundFloorY)
		}
		if i > 0 {
			prev := stacked[i-1]
			gap := seg.Y - (prev.Y + prev.H)
			if gap != guideDashPeriod-guideDashHeight {
				t.Fatalf("expected uniform gap %d across open holes, got %v between %v and %v", guideDashPeriod-guideDashHeight, gap, prev, seg)
			}
		}
	}

	// Confirm a dash exists inside each open hole (floors 2, 3, 4).
	for _, f := range []int{2, 3, 4} {
		want := guideSegment{X: 52, Y: float64(sim.BrickFloorYs[f] + guideDashOffset), H: guideDashHeight}
		if !slices.Contains(stacked, want) {
			t.Fatalf("expected dash %v inside open hole on floor %d, got %v", want, f, stacked)
		}
	}

	// Single open hole on floor 2 should include the dash inside floor 2's hole,
	// skip solid girders on floors 3 and 4, and keep identical inter-floor dashes.
	wantTop := guideSegment{X: 52, Y: float64(sim.BrickFloorYs[2] + guideDashOffset), H: guideDashHeight}
	if !slices.Contains(single, wantTop) {
		t.Fatalf("expected dash %v inside topmost open hole on floor 2, got %v", wantTop, single)
	}
	for i, seg := range single {
		for _, f := range []int{0, 1, 3, 4} {
			fy := float64(sim.BrickFloorYs[f])
			if seg.Y < fy+brickGirderHeight && seg.Y+seg.H > fy {
				t.Fatalf("single segment %d [%v,%v) overlaps solid brick floor %d [%v,%v)", i, seg.Y, seg.Y+seg.H, f, fy, fy+brickGirderHeight)
			}
		}
	}

	// Removing the floor 3 and 4 hole dashes from stacked should match single exactly.
	var withoutLowerHoles []guideSegment
	for _, seg := range stacked {
		if seg.Y == float64(sim.BrickFloorYs[3]+guideDashOffset) || seg.Y == float64(sim.BrickFloorYs[4]+guideDashOffset) {
			continue
		}
		withoutLowerHoles = append(withoutLowerHoles, seg)
	}
	if !slices.Equal(single, withoutLowerHoles) {
		t.Fatalf("inter-floor segments should match between single and stacked:\nsingle:  %v\nstacked: %v", single, withoutLowerHoles)
	}
}

func TestAlignmentGuideSegmentsPartialHoleClippedToCutout(t *testing.T) {
	tests := []struct {
		name        string
		renderStage float64
		wantFound   bool
		wantH       float64
	}{
		{name: "very shallow smooth scoop", renderStage: 0.4, wantFound: false},
		{name: "stage 1", renderStage: 1.0, wantFound: true, wantH: 1.0},
		{name: "stage 2", renderStage: 2.0, wantFound: true, wantH: 2.0},
		{name: "stage 2.5 smooth", renderStage: 2.5, wantFound: true, wantH: 2.5},
		{name: "stage 3", renderStage: 3.0, wantFound: true, wantH: 3.0},
		{name: "stage 4", renderStage: 4.0, wantFound: true, wantH: 4.0},
		{name: "stage 5 open", renderStage: 5.0, wantFound: true, wantH: 4.0},
	}

	floor3Y := float64(sim.BrickFloorYs[3])
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			segs := alignmentGuideSegments([]sim.Hole{
				{FloorIdx: 2, X: 52, Stage: 5},
				{FloorIdx: 3, X: 52, Stage: 3},
			}, func(h sim.Hole) float64 {
				if h.FloorIdx == 3 {
					return tc.renderStage
				}
				return float64(h.Stage)
			})

			var found *guideSegment
			for i := range segs {
				s := segs[i]
				if s.Y < floor3Y+brickGirderHeight && s.Y+s.H > floor3Y {
					if found != nil {
						t.Fatalf("multiple segments inside floor 3 hole: %v and %v", *found, s)
					}
					found = &s
				}
			}

			if !tc.wantFound {
				if found != nil {
					t.Fatalf("expected no segment inside shallow floor 3 hole, got %v", *found)
				}
				return
			}
			if found == nil {
				t.Fatalf("expected segment inside floor 3 hole for renderStage=%v", tc.renderStage)
			}
			if found.Y != floor3Y+guideDashOffset {
				t.Fatalf("segment Y = %v, want %v", found.Y, floor3Y+guideDashOffset)
			}
			if math.Abs(found.H-tc.wantH) > 1e-9 {
				t.Fatalf("segment H = %v, want %v", found.H, tc.wantH)
			}
			openBot := floor3Y + holeCutoutDepth(tc.renderStage)
			if found.Y+found.H > openBot+1e-9 {
				t.Fatalf("segment bottom %v extends into undug brick past %v", found.Y+found.H, openBot)
			}
		})
	}
}

func TestAlignmentGuideSegmentsConsistentPhaseAcrossColumns(t *testing.T) {
	segs := alignmentGuideSegments([]sim.Hole{
		{FloorIdx: 1, X: 20, Stage: 5},
		{FloorIdx: 3, X: 60, Stage: 5},
	}, nil)

	var col20Bottom, col60Bottom []float64
	bottomSpanTop := float64(sim.BrickFloorYs[4] + brickGirderHeight)
	for _, s := range segs {
		if s.Y < bottomSpanTop {
			continue
		}
		switch s.X {
		case 20:
			col20Bottom = append(col20Bottom, s.Y)
		case 60:
			col60Bottom = append(col60Bottom, s.Y)
		}
	}
	if len(col20Bottom) == 0 || !slices.Equal(col20Bottom, col60Bottom) {
		t.Fatalf("expected matching dash Y positions in shared bottom span, got col20=%v col60=%v", col20Bottom, col60Bottom)
	}
}

func TestAlignmentGuideSegmentsIgnoresInvalidHoles(t *testing.T) {
	segs := alignmentGuideSegments([]sim.Hole{
		{FloorIdx: 2, X: 40, Stage: 0},
		{FloorIdx: -1, X: 42, Stage: 5},
		{FloorIdx: len(sim.BrickFloorYs), X: 44, Stage: 5},
	}, nil)
	if len(segs) != 0 {
		t.Fatalf("expected no segments for invalid/closed holes, got %v", segs)
	}
}
