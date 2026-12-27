package ui

import (
	"testing"

	"apple-panic/internal/levels"
)

func TestGameOverDialogTextFitsWithinInnerBorder(t *testing.T) {
	const (
		sw          = 1120.0
		sh          = 768.0
		innerInset  = 7.0 // 6px inner border offset + 1px stroke
		minPadX     = 16.0
		minPadY     = 12.0
		glyphMetric = 8.0
	)

	cases := []struct {
		name  string
		score int
		level int
	}{
		{name: "typical", score: 31080, level: 9},
		{name: "max_level_high_score", score: 999999, level: levels.MaxLevel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dlg := gameOverDialogLayout(sw, sh, tc.score, tc.level, levels.MaxLevel)
			innerLeft := dlg.X + innerInset
			innerRight := dlg.X + dlg.W - innerInset
			innerTop := dlg.Y + innerInset
			innerBottom := dlg.Y + dlg.H - innerInset

			var prevBottom float64
			for i, line := range dlg.Lines {
				lineW := float64(len(line.Text)) * glyphMetric * line.Scale
				left := sw/2 - lineW/2
				right := left + lineW + line.Scale // includes 1-unit drop shadow
				top := line.Y
				bottom := line.Y + glyphMetric*line.Scale

				if left < innerLeft+minPadX || right > innerRight-minPadX {
					t.Errorf("line %d (%q) horizontal bounds [%.1f, %.1f] do not fit within padded inner rect [%.1f, %.1f]",
						i, line.Text, left, right, innerLeft+minPadX, innerRight-minPadX)
				}
				if top < innerTop+minPadY || bottom > innerBottom-minPadY {
					t.Errorf("line %d (%q) vertical bounds [%.1f, %.1f] do not fit within padded inner rect [%.1f, %.1f]",
						i, line.Text, top, bottom, innerTop+minPadY, innerBottom-minPadY)
				}
				if i > 0 && top <= prevBottom {
					t.Errorf("line %d (%q) top %.1f overlaps or touches previous line bottom %.1f",
						i, line.Text, top, prevBottom)
				}
				prevBottom = bottom
			}
		})
	}
}
