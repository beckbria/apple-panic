package assets

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

//go:embed title_bin.gz
var embeddedTitleBinGZ []byte

// LoadTitleBinary decompresses the embedded classic asset binary payload.
func LoadTitleBinary() ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(embeddedTitleBinGZ))
	if err != nil {
		return nil, fmt.Errorf("gunzip embedded title.bin: %w", err)
	}
	defer r.Close()
	return io.ReadAll(r)
}

// Apple II NTSC Hi-Res artifact colors.
var (
	colPurple = color.NRGBA{R: 0xFF, G: 0x44, B: 0xFD, A: 0xFF}
	colGreen  = color.NRGBA{R: 0x14, G: 0xF5, B: 0x3C, A: 0xFF}
	colBlue   = color.NRGBA{R: 0x14, G: 0xCF, B: 0xF5, A: 0xFF}
	colOrange = color.NRGBA{R: 0xFF, G: 0x6A, B: 0x3C, A: 0xFF}
	colWhite  = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	colBlack  = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xFF}
)

func hgrLineOffset(y int) int {
	return ((y & 7) << 10) | (((y >> 3) & 7) << 7) | ((y >> 6) * 40)
}

// renderHGRRegion decodes a rectangular region [x0..x0+w) x [y0..y0+h) (in 280x192
// base pixels) from an 8KB Apple II Hi-Res buffer into a 2x-scaled (2w x 2h) image.
// If transparentBlack is true, unlit pixels become transparent instead of opaque black.
func renderHGRRegion(hgr []byte, x0, y0, w, h int, transparentBlack bool) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w*2, h*2))
	var bits [280]byte
	var hibits [280]byte

	for row := 0; row < h; row++ {
		y := y0 + row
		if y < 0 || y >= 192 {
			continue
		}
		base := hgrLineOffset(y)
		for bx := 0; bx < 40; bx++ {
			v := hgr[base+bx]
			hb := (v >> 7) & 1
			for bit := 0; bit < 7; bit++ {
				px := bx*7 + bit
				bits[px] = (v >> bit) & 1
				hibits[px] = hb
			}
		}
		for dx := 0; dx < w; dx++ {
			x := x0 + dx
			if x < 0 || x >= 280 {
				continue
			}
			bCur := bits[x]
			var bPrev, bNext byte
			if x > 0 {
				bPrev = bits[x-1]
			}
			if x < 279 {
				bNext = bits[x+1]
			}
			hb := hibits[x]
			var c color.NRGBA
			lit := false
			if bCur == 1 {
				lit = true
				if bPrev == 1 || bNext == 1 {
					c = colWhite
				} else if hb == 0 {
					if x%2 == 0 {
						c = colPurple
					} else {
						c = colGreen
					}
				} else {
					if x%2 == 0 {
						c = colBlue
					} else {
						c = colOrange
					}
				}
			} else if bPrev == 1 && bNext == 1 && hibits[x-1] == hibits[x+1] {
				lit = true
				if hibits[x-1] == 0 {
					if (x-1)%2 == 0 {
						c = colPurple
					} else {
						c = colGreen
					}
				} else {
					if (x-1)%2 == 0 {
						c = colBlue
					} else {
						c = colOrange
					}
				}
			} else if !transparentBlack {
				c = colBlack
			}
			if lit || !transparentBlack {
				out.SetNRGBA(2*dx, 2*row, c)
				out.SetNRGBA(2*dx+1, 2*row, c)
				out.SetNRGBA(2*dx, 2*row+1, c)
				out.SetNRGBA(2*dx+1, 2*row+1, c)
			}
		}
	}
	return out
}

// addSpriteOutline adds a 1-subpixel opaque black silhouette halo around lit pixels
// so sprites stand out crisply over purple ladders.
func addSpriteOutline(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(b)
	copy(dst.Pix, src.Pix)
	dirs := [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if src.NRGBAAt(x, y).A != 0 {
				continue
			}
			for _, d := range dirs {
				nx, ny := x+d[0], y+d[1]
				if nx >= 0 && nx < w && ny >= 0 && ny < h && src.NRGBAAt(nx, ny).A != 0 {
					dst.SetNRGBA(x, y, colBlack)
					break
				}
			}
		}
	}
	return dst
}

// buildDigArcSprites composes shovel-free stationary player bodies from the classic
// dig frames plus crisp left/right pivoting pickaxe (dig) and shovel (fill) sprites.
func buildDigArcSprites(digR0, digR1, digL0, digL1 *image.NRGBA) (bodyR, bodyL, pickR, pickL, shovelR, shovelL *ebiten.Image) {
	copyRegion := func(dst, src *image.NRGBA, x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if c := src.NRGBAAt(x, y); c.A != 0 {
					dst.SetNRGBA(x, y, c)
				}
			}
		}
	}
	mirrorAndOutline := func(rawR *image.NRGBA) (*ebiten.Image, *ebiten.Image) {
		b := rawR.Bounds()
		w, h := b.Dx(), b.Dy()
		rawL := image.NewNRGBA(b)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				rawL.SetNRGBA(w-1-x, y, rawR.NRGBAAt(x, y))
			}
		}
		return ebiten.NewImageFromImage(addSpriteOutline(rawR)), ebiten.NewImageFromImage(addSpriteOutline(rawL))
	}
	fillWhite := func(dst *image.NRGBA, x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				dst.SetNRGBA(x, y, colWhite)
			}
		}
	}

	// Stationary right-facing body: head/neck from digR0 (rows 0..4), torso (cols 0..5, rows 5..9), legs from digR1 (rows 10..15).
	rawBodyR := image.NewNRGBA(digR0.Bounds())
	copyRegion(rawBodyR, digR0, 0, 0, 42, 10)
	copyRegion(rawBodyR, digR1, 0, 10, 12, 20)
	copyRegion(rawBodyR, digR1, 0, 20, 42, 32)
	bodyR = ebiten.NewImageFromImage(addSpriteOutline(rawBodyR))

	// Stationary left-facing body: head from digL0 (rows 0..3), neck/torso from digL1 (cols 8..13, rows 4..9), legs from digL1 (rows 10..15).
	rawBodyL := image.NewNRGBA(digL0.Bounds())
	copyRegion(rawBodyL, digL0, 0, 0, 42, 8)
	copyRegion(rawBodyL, digL1, 16, 8, 42, 20)
	copyRegion(rawBodyL, digL1, 0, 20, 42, 32)
	bodyL = ebiten.NewImageFromImage(addSpriteOutline(rawBodyL))

	// Right-pointing arm + pickaxe handle + curved double-pointed pick head (28x16 subpixels, pivot at (4, 7.5)).
	rawPickR := image.NewNRGBA(image.Rect(0, 0, 28, 16))
	fillWhite(rawPickR, 4, 6, 11, 9)   // Arm & hands gripping handle
	fillWhite(rawPickR, 11, 6, 24, 8)  // Handle extending through head eye
	fillWhite(rawPickR, 20, 4, 23, 11) // Central pickaxe head collar
	fillWhite(rawPickR, 19, 3, 22, 4)  // Upper curved pick blade
	fillWhite(rawPickR, 18, 2, 20, 3)  // Upper pick tip
	fillWhite(rawPickR, 19, 11, 22, 12) // Lower curved pick blade
	fillWhite(rawPickR, 18, 12, 20, 13) // Lower pick tip
	pickR, pickL = mirrorAndOutline(rawPickR)

	// Right-pointing arm + shovel shaft + spade blade in 2x subpixels (28x14, pivot at (4, 7)).
	// Arm extends back to x=2 with an open proximal edge so it stays seamlessly joined to the
	// torso while thrusting forward during the low ground-to-hole filling motion.
	rawShovelR := image.NewNRGBA(image.Rect(0, 0, 28, 14))
	fillWhite(rawShovelR, 2, 6, 11, 9)   // Arm & hands gripping shaft
	fillWhite(rawShovelR, 11, 6, 19, 8)  // Shovel shaft
	fillWhite(rawShovelR, 19, 4, 23, 10) // Spade blade
	fillWhite(rawShovelR, 23, 5, 25, 9)  // Tapered blade tip
	shovelOutR := addSpriteOutline(rawShovelR)
	for y := 6; y < 9; y++ {
		shovelOutR.SetNRGBA(1, y, color.NRGBA{})
	}
	shovelOutL := image.NewNRGBA(shovelOutR.Bounds())
	for y := 0; y < 14; y++ {
		for x := 0; x < 28; x++ {
			shovelOutL.SetNRGBA(27-x, y, shovelOutR.NRGBAAt(x, y))
		}
	}
	shovelR = ebiten.NewImageFromImage(shovelOutR)
	shovelL = ebiten.NewImageFromImage(shovelOutL)

	return bodyR, bodyL, pickR, pickL, shovelR, shovelL
}

// drawThickSegment stamps a crisp white capsule/thick pixel segment onto an NRGBA sprite canvas.
func drawThickSegment(dst *image.NRGBA, x0, y0, x1, y1, halfW, halfH float64, c color.NRGBA) {
	b := dst.Bounds()
	dx, dy := x1-x0, y1-y0
	dist := math.Hypot(dx, dy)
	steps := int(math.Ceil(dist*2.0)) + 1
	for s := 0; s <= steps; s++ {
		t := 0.0
		if steps > 0 {
			t = float64(s) / float64(steps)
		}
		cx := x0 + dx*t
		cy := y0 + dy*t
		minX := int(math.Floor(cx - halfW + 0.5))
		maxX := int(math.Floor(cx + halfW + 0.5))
		minY := int(math.Floor(cy - halfH + 0.5))
		maxY := int(math.Floor(cy + halfH + 0.5))
		for y := minY; y <= maxY; y++ {
			if y < b.Min.Y || y >= b.Max.Y {
				continue
			}
			for x := minX; x <= maxX; x++ {
				if x < b.Min.X || x >= b.Max.X {
					continue
				}
				dst.SetNRGBA(x, y, c)
			}
		}
	}
}

// buildClimbFrames synthesizes a 16-frame climbing cycle built from the classic
// back-of-head and torso pixels with smoothly animated arms and legs reaching
// and pulling 180 degrees out of phase along the ladder rails.
func buildClimbFrames(climb0Raw *image.NRGBA) []*ebiten.Image {
	const numFrames = 16
	frames := make([]*ebiten.Image, numFrames)

	for i := 0; i < numFrames; i++ {
		phase := float64(i) / float64(numFrames)
		raw := image.NewNRGBA(climb0Raw.Bounds())

		// Copy stationary classic back-of-head (rows 0..4, cols 4..8) and torso (rows 5..9, cols 5..7).
		for y := 0; y < 10; y++ {
			for x := 8; x < 18; x++ {
				if c := climb0Raw.NRGBAAt(x, y); c.A != 0 {
					raw.SetNRGBA(x, y, c)
				}
			}
		}
		for y := 10; y < 20; y++ {
			for x := 10; x < 16; x++ {
				if c := climb0Raw.NRGBAAt(x, y); c.A != 0 {
					raw.SetNRGBA(x, y, c)
				}
			}
		}

		// Right side elevation eR in [0=down, 1=up]; left side is 180° out of phase (1 - eR).
		eR := 0.5 * (1.0 - math.Cos(2.0*math.Pi*phase))
		eL := 1.0 - eR

		drawSide := func(e float64, mirror bool) {
			mx := func(x float64) float64 {
				if mirror {
					return 25.0 - x
				}
				return x
			}

			// Arm: shoulder (15.5, 11) -> elbow -> hand reaching smoothly along ladder rail (x ~ 21.5).
			// Subtle outward elbow arc when passing through mid-stroke makes the reach clearly legible.
			reachOut := math.Sin(math.Pi * e)
			elbowX := 21.0 + 1.5*reachOut
			elbowY := 12.5 - 3.5*e
			handX := 21.5
			handY := 18.5 * (1.0 - e) // 18.5 (low grip) -> 0.5 (high overhead grip)
			drawThickSegment(raw, mx(15.5), 11.0, mx(elbowX), elbowY, 1.3, 1.1, colWhite)
			drawThickSegment(raw, mx(elbowX), elbowY, mx(handX), handY, 1.4, 1.1, colWhite)

			// Leg: hip (15.0, 19) -> knee swinging out & up -> foot lifting from y=30.5 to y=24.5.
			kneeX := 15.0 + 6.5*e
			kneeY := 24.0 - 5.0*e
			footX := 15.0 + 6.5*e
			footY := 30.5 - 6.0*e
			drawThickSegment(raw, mx(15.0), 19.0, mx(kneeX), kneeY, 1.4, 1.2, colWhite)
			drawThickSegment(raw, mx(kneeX), kneeY, mx(footX), footY, 1.4, 1.2, colWhite)
		}

		drawSide(eR, false)
		drawSide(eL, true)

		frames[i] = ebiten.NewImageFromImage(addSpriteOutline(raw))
	}
	return frames
}

// buildRunFrames synthesizes smooth 16-frame right- and left-facing running cycles
// built from the classic head/neck/torso pixels with smoothly striding arms and legs.
func buildRunFrames(runR0Raw, runL0Raw *image.NRGBA) (rightFrames, leftFrames []*ebiten.Image) {
	const numFrames = 16
	rightFrames = make([]*ebiten.Image, numFrames)
	leftFrames = make([]*ebiten.Image, numFrames)

	for i := 0; i < numFrames; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(numFrames)
		rawR := image.NewNRGBA(runR0Raw.Bounds())

		// Copy stationary classic head (rows 0..3, cols 4..8), neck (row 4, col 6), torso (rows 5..9, cols 4..7).
		for y := 0; y < 10; y++ {
			for x := 8; x < 18; x++ {
				if c := runR0Raw.NRGBAAt(x, y); c.A != 0 {
					rawR.SetNRGBA(x, y, c)
				}
			}
		}
		for y := 10; y < 20; y++ {
			for x := 8; x < 16; x++ {
				if c := runR0Raw.NRGBAAt(x, y); c.A != 0 {
					rawR.SetNRGBA(x, y, c)
				}
			}
		}

		drawLeg := func(a float64) {
			// Hip at (12.0, 19.0); smooth natural running stride from back kick to front plant.
			kneeX := 12.0 + 4.5*math.Cos(a)
			kneeY := 23.5 - 1.5*math.Sin(a)
			footX := 12.0 + 7.2*math.Cos(a-0.35)
			footY := 30.5
			if s := math.Sin(a); s < 0 {
				// Recovery swing lifts foot smoothly off the floor.
				footY = 30.5 + 4.5*s
			}
			drawThickSegment(rawR, 12.0, 19.0, kneeX, kneeY, 1.4, 1.2, colWhite)
			drawThickSegment(rawR, kneeX, kneeY, footX, footY, 1.4, 1.2, colWhite)
			// Forward-pointing toe on foot
			drawThickSegment(rawR, footX, footY, footX+2.0, footY, 1.0, 0.9, colWhite)
		}

		drawArm := func(a float64) {
			// Shoulder at (12.0, 11.0); arms swing smoothly in opposition to legs.
			elbowX := 12.0 + 4.2*math.Cos(a)
			elbowY := 14.0 - 0.8*math.Cos(a)
			handX := elbowX + 3.2*math.Cos(a) + 1.4
			handY := elbowY - 3.2*math.Cos(a)
			drawThickSegment(rawR, 12.0, 11.0, elbowX, elbowY, 1.2, 1.1, colWhite)
			drawThickSegment(rawR, elbowX, elbowY, handX, handY, 1.2, 1.1, colWhite)
		}

		// Back leg & arm, then front leg & arm (180° out of phase).
		drawLeg(theta + math.Pi)
		drawLeg(theta)
		drawArm(theta)
		drawArm(theta + math.Pi)

		rightFrames[i] = ebiten.NewImageFromImage(addSpriteOutline(rawR))

		// Mirror horizontally across the 14-base-px player center (x' = 27 - x) so left-facing
		// aligns pixel-for-pixel with classic runL0 (head cols 5..9, neck col 7).
		rawL := image.NewNRGBA(runL0Raw.Bounds())
		for y := 0; y < 32; y++ {
			for x := 0; x < 28; x++ {
				if c := rawR.NRGBAAt(x, y); c.A != 0 {
					mx := 27 - x
					if mx >= 0 && mx < 42 {
						rawL.SetNRGBA(mx, y, c)
					}
				}
			}
		}
		// Preserve runL0's classic green neck pixel at row 4, col 7 (subpixels x=14..15, y=8..9).
		for y := 8; y < 10; y++ {
			for x := 14; x < 16; x++ {
				if c := runL0Raw.NRGBAAt(x, y); c.A != 0 {
					rawL.SetNRGBA(x, y, c)
				}
			}
		}
		leftFrames[i] = ebiten.NewImageFromImage(addSpriteOutline(rawL))
	}
	return rightFrames, leftFrames
}

// LoadClassicPack builds the default Asset Pack from the embedded classic
// binary, extracting all sprites, environment tiles, HUD glyphs, and
// the animated title sequence.
func LoadClassicPack() (*Pack, error) {
	tb, err := LoadTitleBinary()
	if err != nil {
		return nil, err
	}

	// Relocate embedded binary sections into gameplay memory layout.
	var memGame [65536]byte
	copy(memGame[0x26FD:], tb)
	copy(memGame[0x0400:0x0500], memGame[0x2700:0x2800])
	copy(memGame[0x0800:0x2000], memGame[0x4800:0x6000])

	// Relocate embedded binary sections into title-screen memory layout.
	var memTitle [65536]byte
	copy(memTitle[0x26FD:], tb)
	copy(memTitle[0x0400:0x0500], memTitle[0x2700:0x2800])
	copy(memTitle[0x0800:0x2000], memTitle[0x2800:0x4000])

	p := &Pack{
		ScaleFactor: 2.0,
		Animations:  make(map[string]*Animation),
	}

	// 1. Decode Player Sprites (10 frames, 21x16 base, col=0, shift=0).
	decodePlayerRaw := func(baseAddr int) *image.NRGBA {
		var hgr [0x2000]byte
		for r := 0; r < 16; r++ {
			lo := hgrLineOffset(r)
			for k := 0; k < 3; k++ {
				hgr[lo+k] = memGame[baseAddr+r*3+k]
			}
		}
		return renderHGRRegion(hgr[:], 0, 0, 21, 16, true)
	}
	decodePlayerFrame := func(baseAddr int) *ebiten.Image {
		return ebiten.NewImageFromImage(addSpriteOutline(decodePlayerRaw(baseAddr)))
	}

	runR0Raw := decodePlayerRaw(0x6000)
	runR0 := ebiten.NewImageFromImage(addSpriteOutline(runR0Raw))
	runR1 := decodePlayerFrame(0x6180)
	runL0Raw := decodePlayerRaw(0x6300)
	runL0 := ebiten.NewImageFromImage(addSpriteOutline(runL0Raw))
	runL1 := decodePlayerFrame(0x6480)
	climb0Raw := decodePlayerRaw(0x6600)
	climb0 := ebiten.NewImageFromImage(addSpriteOutline(climb0Raw))
	climb1 := decodePlayerFrame(0x6780)
	digR0Raw := decodePlayerRaw(0x6900) // shovel down
	digR1Raw := decodePlayerRaw(0x6A80) // shovel up
	digL0Raw := decodePlayerRaw(0x6C00) // shovel down
	digL1Raw := decodePlayerRaw(0x6D80) // shovel up
	digR0 := ebiten.NewImageFromImage(addSpriteOutline(digR0Raw))
	digR1 := ebiten.NewImageFromImage(addSpriteOutline(digR1Raw))
	digL0 := ebiten.NewImageFromImage(addSpriteOutline(digL0Raw))
	digL1 := ebiten.NewImageFromImage(addSpriteOutline(digL1Raw))

	p.PlayerDigBodyRight, p.PlayerDigBodyLeft, p.PickaxeRight, p.PickaxeLeft, p.ShovelRight, p.ShovelLeft = buildDigArcSprites(digR0Raw, digR1Raw, digL0Raw, digL1Raw)
	p.PlayerClimbFrames = buildClimbFrames(climb0Raw)
	p.PlayerRunRightFrames, p.PlayerRunLeftFrames = buildRunFrames(runR0Raw, runL0Raw)

	p.Animations["player_idle_right"] = &Animation{Frames: []*ebiten.Image{runR0}, FPS: 0, LogicalWidth: 21, LogicalHeight: 16}
	p.Animations["player_idle_left"] = &Animation{Frames: []*ebiten.Image{runL0}, FPS: 0, LogicalWidth: 21, LogicalHeight: 16}
	p.Animations["player_run_right"] = &Animation{Frames: []*ebiten.Image{runR0, runR1}, FPS: 10, LogicalWidth: 21, LogicalHeight: 16}
	p.Animations["player_run_left"] = &Animation{Frames: []*ebiten.Image{runL0, runL1}, FPS: 10, LogicalWidth: 21, LogicalHeight: 16}
	p.Animations["player_climb"] = &Animation{Frames: []*ebiten.Image{climb0, climb1}, FPS: 8, LogicalWidth: 21, LogicalHeight: 16}
	p.Animations["player_fall"] = &Animation{Frames: []*ebiten.Image{climb0, climb1}, FPS: 12, LogicalWidth: 21, LogicalHeight: 16}
	// Dig/fill frames alternate between shovel-down (frame 0) and shovel-up (frame 1).
	p.Animations["player_dig_right"] = &Animation{Frames: []*ebiten.Image{digR0, digR1}, FPS: 6, LogicalWidth: 21, LogicalHeight: 16}
	p.Animations["player_dig_left"] = &Animation{Frames: []*ebiten.Image{digL0, digL1}, FPS: 6, LogicalWidth: 21, LogicalHeight: 16}

	// 2. Decode Monster Sprites (21x10 base, col=0, shift=0 for authentic NTSC colors).
	decodeMonsterFrame := func(pageAddr int) *ebiten.Image {
		var hgr [0x2000]byte
		for r := 0; r < 10; r++ {
			lo := hgrLineOffset(r)
			for k := 0; k < 3; k++ {
				hgr[lo+k] = memGame[pageAddr+r*3+k]
			}
		}
		im := addSpriteOutline(renderHGRRegion(hgr[:], 0, 0, 21, 10, true))
		return ebiten.NewImageFromImage(im)
	}

	apple0, apple1 := decodeMonsterFrame(0x1000), decodeMonsterFrame(0x1100)
	bug0, bug1 := decodeMonsterFrame(0x1200), decodeMonsterFrame(0x1300)
	mask0, mask1 := decodeMonsterFrame(0x1400), decodeMonsterFrame(0x1500)

	p.Animations["apple_walk"] = &Animation{Frames: []*ebiten.Image{apple0, apple1}, FPS: 7, LogicalWidth: 21, LogicalHeight: 10}
	p.Animations["butterfly_walk"] = &Animation{Frames: []*ebiten.Image{bug0, bug1}, FPS: 7, LogicalWidth: 21, LogicalHeight: 10}
	p.Animations["mask_walk"] = &Animation{Frames: []*ebiten.Image{mask0, mask1}, FPS: 7, LogicalWidth: 21, LogicalHeight: 10}

	// 3. Brick Girder (280x6) & Solid Ground Floor (280x2).
	{
		var hgr [0x2000]byte
		for _, y := range []int{0, 1} {
			lo := hgrLineOffset(y)
			for c := 0; c < 40; c += 2 {
				hgr[lo+c] = 0x2A
				hgr[lo+c+1] = 0x54
			}
		}
		for _, y := range []int{3, 4, 5} {
			lo := hgrLineOffset(y)
			for c := 0; c < 38; c += 2 {
				hgr[lo+c] = 0x2A
				hgr[lo+c+1] = 0x15
			}
			hgr[lo+38] = 0x2A
			hgr[lo+39] = 0x55
		}
		p.BrickGirder = ebiten.NewImageFromImage(renderHGRRegion(hgr[:], 0, 0, 280, 6, false))
	}
	{
		var hgr [0x2000]byte
		for _, y := range []int{0, 1} {
			lo := hgrLineOffset(y)
			for c := 0; c < 40; c += 2 {
				hgr[lo+c] = 0xAA
				hgr[lo+c+1] = 0xD5
			}
		}
		p.GroundFloor = ebiten.NewImageFromImage(renderHGRRegion(hgr[:], 0, 0, 280, 2, false))
	}

	// 4. Ladder Segments (rails and rungs decoded at col=1, shift=1 for true purple NTSC phase).
	decodeLadderPart := func(oraTable int) *ebiten.Image {
		var hgr [0x2000]byte
		const col = 1
		const dd = 1 * 4 // bit-shift 1 matches logical X=4
		for r := 0; r < 2; r++ {
			lo := hgrLineOffset(r)
			for k := 0; k < 3; k++ {
				hgr[lo+col+k] = memGame[oraTable+dd+k]
			}
		}
		// Logical X=4 starts at pixel 2*4 = 8, width 14 pixels.
		im := renderHGRRegion(hgr[:], 8, 0, 14, 2, true)
		return ebiten.NewImageFromImage(im)
	}
	p.LadderRail2 = decodeLadderPart(0x6F40)
	p.LadderRung2 = decodeLadderPart(0x6F80)

	// 5. Progressive Hole Cutout Stages 1..5 (from partial divot to full open pit).
	stageOffsets := []int{0x12, 0x0F, 0x0C, 0x09, 0x00}
	p.HoleStages = make([]*ebiten.Image, len(stageOffsets))
	for idx, stOff := range stageOffsets {
		im := image.NewNRGBA(image.Rect(0, 0, 14*2, 6*2))
		for r := 0; r < 6; r++ {
			b0 := memGame[0x0800+stOff+r*3]
			b1 := memGame[0x0800+stOff+r*3+1]
			for px := 0; px < 14; px++ {
				var maskBit byte
				if px < 7 {
					maskBit = (b0 >> px) & 1
				} else {
					maskBit = (b1 >> (px - 7)) & 1
				}
				if maskBit == 0 {
					im.SetNRGBA(2*px, 2*r, colBlack)
					im.SetNRGBA(2*px+1, 2*r, colBlack)
					im.SetNRGBA(2*px, 2*r+1, colBlack)
					im.SetNRGBA(2*px+1, 2*r+1, colBlack)
				}
			}
		}
		p.HoleStages[idx] = ebiten.NewImageFromImage(im)
	}

	// 6. HUD Static Banner (8 rows * 40 bytes) & 7x8 HUD Glyphs (digits 0..9, blank, life icon).
	{
		var hgr [0x2000]byte
		for r := 0; r < 8; r++ {
			lo := hgrLineOffset(r)
			for c := 0; c < 40; c++ {
				hgr[lo+c] = memGame[0x0A00+r*0x40+c]
			}
		}
		p.HUDBanner = ebiten.NewImageFromImage(renderHGRRegion(hgr[:], 0, 0, 280, 8, false))
	}
	decodeGlyph := func(glyphIdx int) *ebiten.Image {
		// Render crisp white/green-tinted classic 7x8 glyph at 2x scale (14x16).
		var hgr [0x2000]byte
		for r := 0; r < 8; r++ {
			hgr[hgrLineOffset(r)] = memGame[0x7003+glyphIdx*8+r]
		}
		return ebiten.NewImageFromImage(renderHGRRegion(hgr[:], 0, 0, 7, 8, false))
	}
	for g := 0; g <= 10; g++ {
		p.Digits[g] = decodeGlyph(g)
	}
	p.LifeIcon = decodeGlyph(11)

	// 7. Extract Title Screen Backdrop & Choreography Assets from memTitle!
	extractTitleAssets(p, &memTitle)

	return p, nil
}

func extractTitleAssets(p *Pack, memTitle *[65536]byte) {
	// Unpack the compressed Hi-Res title backdrop into hgrTitle.
	var hgrTitle [0x2000]byte
	src := 0x4070
	destIdx := 0x4600
	dest := int(memTitle[destIdx]) | (int(memTitle[destIdx+1]) << 8)
	for src < 0x4600 {
		b := memTitle[src]
		if b == 0xFE {
			break
		} else if b == 0xFF {
			src++
			destIdx += 2
			dest = int(memTitle[destIdx]) | (int(memTitle[destIdx+1]) << 8)
		} else {
			if dest >= 0x2000 && dest < 0x4000 {
				hgrTitle[dest-0x2000] = b
			}
			src++
			dest++
		}
	}
	// Clear the top header region (rows 0..63) so the publisher logo is omitted.
	for y := 0; y < 64; y++ {
		off := hgrLineOffset(y)
		clear(hgrTitle[off : off+40])
	}
	p.TitleBackdrop = ebiten.NewImageFromImage(renderHGRRegion(hgrTitle[:], 0, 0, 280, 192, false))

	// Decode a title sprite onto a clean HGR buffer at exact X alignment
	// so NTSC artifact colors (especially rainbow P-A-N-I-C and apple) are preserved.
	decodeTitleSpriteAt := func(x, sid int) (*ebiten.Image, int, int) {
		ptr := int(memTitle[0x1E00+2*sid]) | (int(memTitle[0x1E01+2*sid]) << 8)
		h := int(memTitle[ptr])
		wBytes := int(memTitle[ptr+1])
		tx := 0x1A00 + 2*x
		byteX := int(memTitle[tx])
		shift := int(memTitle[tx+1])

		buf := make([]byte, h*wBytes)
		copy(buf, memTitle[ptr+2:ptr+2+h*wBytes])
		for s := 0; s < shift; s++ {
			var carry byte
			for idx := 0; idx < len(buf); idx++ {
				b := buf[idx]
				hb := b & 0x80
				var newCarry byte
				if b&0x40 != 0 {
					newCarry = 1
				}
				buf[idx] = (((b & 0x3F) << 1) | carry) | hb
				carry = newCarry
			}
		}

		var hgr [0x2000]byte
		idx := 0
		for row := 0; row < h; row++ {
			lo := hgrLineOffset(row)
			for col := 0; col < wBytes; col++ {
				if byteX+col < 40 {
					hgr[lo+byteX+col] ^= buf[idx]
				}
				idx++
			}
		}
		x0 := byteX * 7
		wPx := wBytes * 7
		if x0+wPx > 280 {
			wPx = 280 - x0
		}
		im := renderHGRRegion(hgr[:], x0, 0, wPx, h, true)
		return ebiten.NewImageFromImage(im), x0, h
	}

	// Build both un-accented ("addie" mid-blink) and complete ("apple" after 23 XOR blinks)
	// logos at exact Apple II bit-shifts so 'p','p' descenders and 'l' ascender align pixel-perfectly!
	{
		var hgr [0x2000]byte
		xorSpr := func(y0, x, sid int) {
			ptr := int(memTitle[0x1E00+2*sid]) | (int(memTitle[0x1E01+2*sid]) << 8)
			h := int(memTitle[ptr])
			wBytes := int(memTitle[ptr+1])
			tx := 0x1A00 + 2*x
			byteX := int(memTitle[tx])
			shift := int(memTitle[tx+1])
			buf := make([]byte, h*wBytes)
			copy(buf, memTitle[ptr+2:ptr+2+h*wBytes])
			for s := 0; s < shift; s++ {
				var carry byte
				for idx := 0; idx < len(buf); idx++ {
					b := buf[idx]
					hb := b & 0x80
					var nc byte
					if b&0x40 != 0 {
						nc = 1
					}
					buf[idx] = (((b & 0x3F) << 1) | carry) | hb
					carry = nc
				}
			}
			idx := 0
			for row := 0; row < h; row++ {
				lo := hgrLineOffset(y0 + row)
				for col := 0; col < wBytes; col++ {
					if byteX+col < 40 {
						hgr[lo+byteX+col] ^= buf[idx]
					}
					idx++
				}
			}
		}
		xorSpr(0x46, 0x14, 0)
		p.TitleSparkle = ebiten.NewImageFromImage(renderHGRRegion(hgr[:], 14, 0x41, 105, 26, true))
		xorSpr(0x41, 0x4D, 1)
		xorSpr(0x55, 0x27, 1)
		xorSpr(0x55, 0x3A, 1)
		p.TitleAppleLogo = ebiten.NewImageFromImage(renderHGRRegion(hgr[:], 14, 0x41, 105, 26, true))
	}
	p.TitleMan, _, _ = decodeTitleSpriteAt(0xE6, 7)

	panicXs := [5]int{0x00, 0x1E, 0x3C, 0x5A, 0x6A}
	for i := 0; i < 5; i++ {
		p.TitlePanicLetters[i], _, _ = decodeTitleSpriteAt(panicXs[i], 2+i)
	}

	// Sprites #8..#17 are the 10 tumbling apple rotation frames.
	p.TitleTumblingApple = make([]*ebiten.Image, 10)
	for i := 0; i < 10; i++ {
		p.TitleTumblingApple[i], _, _ = decodeTitleSpriteAt(0xE6, 8+i)
	}

	// Decode the tumbling apple's parabolic bounce trajectory table.
	// Each 3-byte entry (Y, X, sid) draws frame sid, pauses, then advances to frame sid+5.
	for addr := 0x1367; addr < 0x14BF && memTitle[addr] != 0; addr += 3 {
		y := float64(memTitle[addr])
		x := float64(memTitle[addr+1])
		sid := int(memTitle[addr+2]) // 8..12
		if sid >= 8 && sid <= 12 {
			p.TitleArc = append(p.TitleArc,
				TitleArcStep{X: x, Y: y, FrameIdx: sid - 8},
				TitleArcStep{X: x, Y: y, FrameIdx: (sid + 5) - 8},
			)
		}
	}
}
