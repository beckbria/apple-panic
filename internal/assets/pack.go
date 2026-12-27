package assets

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	// BaseWidth and BaseHeight define the canonical logical screen space
	// matching the Apple II 280x192 Hi-Res coordinate system.
	BaseWidth  = 280
	BaseHeight = 192
)

// Animation describes a sprite animation with arbitrary resolution, frame count,
// and playback framerate so classic 2-frame sprites can be replaced seamlessly
// with high-resolution, high-framerate sprite sheets.
type Animation struct {
	Frames        []*ebiten.Image
	FPS           float64 // Playback rate in frames/second when time-driven
	LogicalWidth  float64 // Target draw width in 280x192 base units
	LogicalHeight float64 // Target draw height in 280x192 base units
}

// FrameAt returns the animation frame for elapsed seconds t.
func (a *Animation) FrameAt(t float64) *ebiten.Image {
	if a == nil || len(a.Frames) == 0 {
		return nil
	}
	if len(a.Frames) == 1 || a.FPS <= 0 {
		return a.Frames[0]
	}
	idx := int(t*a.FPS) % len(a.Frames)
	if idx < 0 {
		idx += len(a.Frames)
	}
	return a.Frames[idx]
}

// FrameByStep returns frame step % len(Frames) for step-synchronized classic animations,
// or time-driven FrameAt(t) if the animation has >2 frames (HD high-FPS pack).
func (a *Animation) FrameByStep(step int, t float64) *ebiten.Image {
	if a == nil || len(a.Frames) == 0 {
		return nil
	}
	if len(a.Frames) > 2 && a.FPS > 0 {
		return a.FrameAt(t)
	}
	idx := step % len(a.Frames)
	if idx < 0 {
		idx += len(a.Frames)
	}
	return a.Frames[idx]
}

// TitleArcStep represents one keyframe of the tumbling apple on the title screen.
type TitleArcStep struct {
	X        float64 // Base 280-px X coordinate
	Y        float64 // Base 192-px Y coordinate
	FrameIdx int     // Index into TitleTumblingApple frames
}

// Pack holds all visual assets needed to render the game at ScaleFactor * (280x192).
type Pack struct {
	ScaleFactor float64 // Pixels per base unit (2.0 = 560x384 classic NTSC; 4.0 = 1120x768 HD, etc.)

	Animations map[string]*Animation

	// Stationary digging body + pivoting pickaxe (dig) / shovel (fill) sprites for 60 FPS arcs
	PlayerDigBodyRight *ebiten.Image // 21 x 16 logical
	PlayerDigBodyLeft  *ebiten.Image // 21 x 16 logical
	PickaxeRight       *ebiten.Image // 14 x 8 logical (28 x 16 subpixels, pivot at (4, 7.5))
	PickaxeLeft        *ebiten.Image // 14 x 8 logical (28 x 16 subpixels, pivot at (24, 7.5))
	ShovelRight        *ebiten.Image // 14 x 7 logical (28 x 14 subpixels, pivot at (4, 7))
	ShovelLeft         *ebiten.Image // 14 x 7 logical (28 x 14 subpixels, pivot at (24, 7))

	// Smooth multi-frame limb-animated climbing & running cycles for 60 FPS mode
	PlayerClimbFrames    []*ebiten.Image // 16 frames, 21 x 16 logical
	PlayerRunRightFrames []*ebiten.Image // 16 frames, 21 x 16 logical
	PlayerRunLeftFrames  []*ebiten.Image // 16 frames, 21 x 16 logical

	// Environment & HUD textures
	BrickGirder   *ebiten.Image   // 280 x 6 logical
	GroundFloor   *ebiten.Image   // 280 x 2 logical
	LadderRail2   *ebiten.Image   // 14 x 2 logical (2-row upright rails)
	LadderRung2   *ebiten.Image   // 14 x 2 logical (2-row horizontal rung + rails)
	HoleStages    []*ebiten.Image // Stage 1..N progressive hole cutouts (14 x 6 logical)
	HUDBanner     *ebiten.Image   // 280 x 8 logical static bottom labels (SC-, BONUS-, HI-)
	LifeIcon      *ebiten.Image   // 7 x 8 logical stick-figure reserve life icon
	Digits        [11]*ebiten.Image // 0..9 + 10=blank (7 x 8 logical)

	// Title screen choreography assets
	TitleBackdrop      *ebiten.Image
	TitleAppleLogo     *ebiten.Image
	TitleSparkle       *ebiten.Image
	TitleMan           *ebiten.Image
	TitlePanicLetters  [5]*ebiten.Image
	TitleTumblingApple []*ebiten.Image
	TitleArc           []TitleArcStep
}

// CanvasSize returns the pixel dimensions of the render target for this Pack.
func (p *Pack) CanvasSize() (int, int) {
	sf := p.ScaleFactor
	if sf <= 0 {
		sf = 2.0
	}
	return int(BaseWidth * sf), int(BaseHeight * sf)
}

// DrawLogical draws img into dst scaled to (logicalW, logicalH) at (logicalX, logicalY)
// in the 280x192 base coordinate space.
func (p *Pack) DrawLogical(dst, img *ebiten.Image, logicalX, logicalY, logicalW, logicalH float64) {
	if img == nil {
		return
	}
	b := img.Bounds()
	iw, ih := float64(b.Dx()), float64(b.Dy())
	if iw == 0 || ih == 0 {
		return
	}
	sf := p.ScaleFactor
	if sf <= 0 {
		sf = 2.0
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Scale((logicalW*sf)/iw, (logicalH*sf)/ih)
	op.GeoM.Translate(logicalX*sf, logicalY*sf)
	dst.DrawImage(img, &op)
}

// DrawAnimation renders the active frame of animKey at (logicalX, logicalY).
func (p *Pack) DrawAnimation(dst *ebiten.Image, animKey string, step int, elapsedSec, logicalX, logicalY float64) {
	anim, ok := p.Animations[animKey]
	if !ok || anim == nil {
		return
	}
	frame := anim.FrameByStep(step, elapsedSec)
	p.DrawLogical(dst, frame, logicalX, logicalY, anim.LogicalWidth, anim.LogicalHeight)
}

// DrawPlayerDigArc renders the stationary digging/filling player body with either a
// pickaxe (when isDigging is true) or shovel (when filling) pivoting smoothly in an arc
// at height in [0.0 (lowest / in hole), 1.0 (highest / overhead)].
func (p *Pack) DrawPlayerDigArc(dst *ebiten.Image, facingRight, isDigging bool, logicalX, logicalY, height float64) {
	if height < 0 {
		height = 0
	} else if height > 1 {
		height = 1
	}
	sf := p.ScaleFactor
	if sf <= 0 {
		sf = 2.0
	}

	var angleLow, angleHigh float64
	var body, tool *ebiten.Image
	if facingRight {
		body = p.PlayerDigBodyRight
	} else {
		body = p.PlayerDigBodyLeft
	}
	if isDigging {
		angleLow = 0.77   // ~+44° (lower pick point striking into brick)
		angleHigh = -0.61 // ~-35° (pickaxe raised overhead)
		if facingRight {
			tool = p.PickaxeRight
		} else {
			tool = p.PickaxeLeft
		}
	} else {
		// Low ground-to-hole shoveling arc: scoop from an unseen pile near the ground
		// beside the player's feet (+62°), then thrust forward & lift gently (+18°) into the hole.
		angleLow = 1.08  // ~+62° (blade low near ground by feet)
		angleHigh = 0.31 // ~+18° (low forward toss over the hole, staying below shoulder height)
		if facingRight {
			tool = p.ShovelRight
		} else {
			tool = p.ShovelLeft
		}
	}
	angle := angleLow + (angleHigh-angleLow)*height

	if body != nil {
		p.DrawLogical(dst, body, logicalX, logicalY, 21, 16)
	}
	if tool == nil {
		return
	}

	tb := tool.Bounds()
	var pivotSrcX, pivotDstX, pivotSrcY, pivotDstY, rot float64
	if isDigging {
		pivotSrcY = 7.5
		pivotDstY = logicalY + 6.5
		if facingRight {
			pivotSrcX = 4.0
			pivotDstX = logicalX + 5.0
			rot = angle
		} else {
			pivotSrcX = float64(tb.Dx()) - 4.0
			pivotDstX = logicalX + 8.5
			rot = -angle
		}
	} else {
		// Forward-and-back thrust at waist/hip height while scooping from ground to hole.
		pivotSrcY = float64(tb.Dy()) / 2.0
		pivotDstY = logicalY + 8.0 - 0.5*height
		thrust := 1.5 * height
		if facingRight {
			pivotSrcX = 4.0
			pivotDstX = logicalX + 4.5 + thrust
			rot = angle
		} else {
			pivotSrcX = float64(tb.Dx()) - 4.0
			pivotDstX = logicalX + 9.0 - thrust
			rot = -angle
		}
	}

	var op ebiten.DrawImageOptions
	op.GeoM.Translate(-pivotSrcX, -pivotSrcY)
	op.GeoM.Scale(sf/2.0, sf/2.0)
	op.GeoM.Rotate(rot)
	op.GeoM.Translate(pivotDstX*sf, pivotDstY*sf)
	dst.DrawImage(tool, &op)
}

func frameAtPhase(frames []*ebiten.Image, phase float64) *ebiten.Image {
	n := len(frames)
	if n == 0 {
		return nil
	}
	p := phase - float64(int(phase))
	if p < 0 {
		p += 1.0
	}
	idx := int(p*float64(n)) % n
	if idx < 0 {
		idx += n
	}
	return frames[idx]
}

// DrawPlayerClimb renders the smooth limb-animated climbing sprite at phase in [0, 1).
func (p *Pack) DrawPlayerClimb(dst *ebiten.Image, logicalX, logicalY, phase float64) {
	if frame := frameAtPhase(p.PlayerClimbFrames, phase); frame != nil {
		p.DrawLogical(dst, frame, logicalX, logicalY, 21, 16)
	}
}

// DrawPlayerRun renders the smooth multi-frame running sprite at phase in [0, 1).
func (p *Pack) DrawPlayerRun(dst *ebiten.Image, facingRight bool, logicalX, logicalY, phase float64) {
	frames := p.PlayerRunLeftFrames
	if facingRight {
		frames = p.PlayerRunRightFrames
	}
	if frame := frameAtPhase(frames, phase); frame != nil {
		p.DrawLogical(dst, frame, logicalX, logicalY, 21, 16)
	}
}

// ExternalManifest describes an optional JSON manifest for replacing classic assets
// with HD / high-FPS PNG sprite strips in a directory.
type ExternalManifest struct {
	ScaleFactor float64                         `json:"scale_factor"`
	Animations  map[string]ExternalAnimSpec     `json:"animations"`
	Sprites     map[string]string               `json:"sprites"`
	HoleStages  []string                        `json:"hole_stages"`
}

// ExternalAnimSpec describes a horizontal PNG sprite strip override.
type ExternalAnimSpec struct {
	File          string  `json:"file"`
	FrameCount    int     `json:"frame_count"`
	FPS           float64 `json:"fps"`
	LogicalWidth  float64 `json:"logical_width"`
	LogicalHeight float64 `json:"logical_height"`
}

// ApplyExternalOverrides overlays any custom HD PNG sprites/animations defined in
// filepath.Join(dir, "manifest.json") onto an existing Pack.
func (p *Pack) ApplyExternalOverrides(dir string) error {
	manifestPath := filepath.Join(dir, "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var mf ExternalManifest
	if err := json.Unmarshal(data, &mf); err != nil {
		return fmt.Errorf("parse %s: %w", manifestPath, err)
	}
	if mf.ScaleFactor > 0 {
		p.ScaleFactor = mf.ScaleFactor
	}
	loadImg := func(rel string) (*ebiten.Image, error) {
		f, err := os.Open(filepath.Join(dir, rel))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		im, _, err := image.Decode(f)
		if err != nil {
			return nil, err
		}
		return ebiten.NewImageFromImage(im), nil
	}

	for key, spec := range mf.Animations {
		sheet, err := loadImg(spec.File)
		if err != nil {
			return fmt.Errorf("animation %s: %w", key, err)
		}
		count := spec.FrameCount
		if count < 1 {
			count = 1
		}
		sb := sheet.Bounds()
		fw := sb.Dx() / count
		fh := sb.Dy()
		frames := make([]*ebiten.Image, count)
		for i := 0; i < count; i++ {
			sub := sheet.SubImage(image.Rect(i*fw, 0, (i+1)*fw, fh)).(*ebiten.Image)
			frames[i] = sub
		}
		lw, lh := spec.LogicalWidth, spec.LogicalHeight
		if orig, ok := p.Animations[key]; ok && orig != nil {
			if lw <= 0 {
				lw = orig.LogicalWidth
			}
			if lh <= 0 {
				lh = orig.LogicalHeight
			}
		}
		p.Animations[key] = &Animation{
			Frames:        frames,
			FPS:           spec.FPS,
			LogicalWidth:  lw,
			LogicalHeight: lh,
		}
	}

	if path, ok := mf.Sprites["brick_girder"]; ok {
		if im, err := loadImg(path); err == nil {
			p.BrickGirder = im
		}
	}
	if path, ok := mf.Sprites["ground_floor"]; ok {
		if im, err := loadImg(path); err == nil {
			p.GroundFloor = im
		}
	}
	if path, ok := mf.Sprites["ladder_rail"]; ok {
		if im, err := loadImg(path); err == nil {
			p.LadderRail2 = im
		}
	}
	if path, ok := mf.Sprites["ladder_rung"]; ok {
		if im, err := loadImg(path); err == nil {
			p.LadderRung2 = im
		}
	}
	if path, ok := mf.Sprites["life_icon"]; ok {
		if im, err := loadImg(path); err == nil {
			p.LifeIcon = im
		}
	}
	if path, ok := mf.Sprites["title_backdrop"]; ok {
		if im, err := loadImg(path); err == nil {
			p.TitleBackdrop = im
		}
	}

	if len(mf.HoleStages) > 0 {
		stages := make([]*ebiten.Image, 0, len(mf.HoleStages))
		for _, rel := range mf.HoleStages {
			im, err := loadImg(rel)
			if err != nil {
				return fmt.Errorf("hole stage %s: %w", rel, err)
			}
			stages = append(stages, im)
		}
		p.HoleStages = stages
	}
	return nil
}
