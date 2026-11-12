package skeleton

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestVarint(t *testing.T) {
	r := &reader{buf: []byte{0xac, 0x02, 0x05, 0x7f}}
	if v := r.varint(false); v != 300 {
		t.Fatalf("unsigned = %d, want 300", v)
	}
	if v := r.varint(true); v != -3 {
		t.Fatalf("zigzag = %d, want -3", v)
	}
	if v := r.varint(false); v != 127 || r.err != nil {
		t.Fatalf("single byte = %d (%v)", v, r.err)
	}
	r.varint(false)
	if r.err == nil {
		t.Fatal("reading past the end did not fail")
	}
}

func TestPageUV(t *testing.T) {
	atlas := &Atlas{Width: 100, Height: 100}
	// A 6×5 image packed as 4×2 after stripping 1 px left and 2 px bottom:
	// its packed top-left is image pixel (1, 1).
	region := Region{X: 10, Y: 20, Width: 4, Height: 2, OffsetX: 1, OffsetY: 2, OriginalWidth: 6, OriginalHeight: 5}
	for _, tc := range []struct {
		degrees int
		u, v    float64
		x, y    float64
	}{
		{0, 1.0 / 6, 1.0 / 5, 10, 20},
		{0, 5.0 / 6, 3.0 / 5, 14, 22},
		// Rotated, the packed rectangle is 2×4 and the image's top-left
		// lands at its bottom-left.
		{90, 1.0 / 6, 1.0 / 5, 10, 24},
		{90, 5.0 / 6, 1.0 / 5, 10, 20},
		{180, 1.0 / 6, 1.0 / 5, 14, 22},
		{270, 1.0 / 6, 1.0 / 5, 12, 20},
	} {
		region.Degrees = tc.degrees
		u, v := atlas.PageUV(region, tc.u, tc.v)
		if !near(u*100, tc.x) || !near(v*100, tc.y) {
			t.Errorf("%d°: (%.3f, %.3f) → (%.3f, %.3f), want (%.3f, %.3f)", tc.degrees, tc.u, tc.v, u*100, v*100, tc.x, tc.y)
		}
	}
}

func TestParseAtlas(t *testing.T) {
	atlas, err := ParseAtlas("\npage.webp\nsize:256,128\nfilter:Linear,Linear\nhead\nbounds:1,2,30,40\noffsets:3,4,36,48\nrotate:90\nhand\nbounds:50,60,7,8\n")
	if err != nil {
		t.Fatal(err)
	}
	if atlas.Page != "page.webp" || atlas.Width != 256 || atlas.Height != 128 || atlas.Premultiplied {
		t.Fatalf("page = %+v", atlas)
	}
	if got := atlas.Regions["head"]; got != (Region{"head", 1, 2, 30, 40, 3, 4, 36, 48, 90}) {
		t.Errorf("head = %+v", got)
	}
	if got := atlas.Regions["hand"]; got.OriginalWidth != 7 || got.OriginalHeight != 8 || got.Degrees != 0 {
		t.Errorf("hand = %+v", got)
	}
}

func TestCurve(t *testing.T) {
	c := Curve{width: 1, Times: []float64{0, 1, 2}, Values: []float64{0, 10, 30}, kinds: []byte{curveBezier, curveStepped}}
	// Control points on the straight line make the Bézier linear.
	c.bezier = [][][bezierSamples]point{{sampleBezier(point{0, 0}, point{1.0 / 3, 10.0 / 3}, point{2.0 / 3, 20.0 / 3}, point{1, 10})}, nil}
	for _, tc := range []struct{ t, want float64 }{{0, 0}, {0.25, 2.5}, {0.95, 9.5}, {1, 10}, {1.9, 10}, {2, 30}, {5, 30}} {
		k := c.key(tc.t)
		if got := c.value(k, 0, tc.t); !near(got, tc.want) {
			t.Errorf("value(%.2f) = %.4f, want %.4f", tc.t, got, tc.want)
		}
	}
	if k := c.key(-0.1); k != -1 {
		t.Errorf("key before the first key = %d", k)
	}
}

func chain() *Data {
	return &Data{
		Bones: []BoneData{
			{Name: "root", Parent: -1, ScaleX: 1, ScaleY: 1},
			{Name: "upper", Parent: 0, ScaleX: 1, ScaleY: 1, Length: 100},
			{Name: "lower", Parent: 1, X: 100, ScaleX: 1, ScaleY: 1, Length: 100},
			{Name: "target", Parent: 0, X: 120, Y: 80, ScaleX: 1, ScaleY: 1},
		},
	}
}

func tip(p *Pose, i int) (float64, float64) {
	b := &p.bones[i]
	l := p.data.Bones[i].Length
	return b.worldX + b.a*l, b.worldY + b.c*l
}

func TestTwoBoneIKReachesTarget(t *testing.T) {
	d := chain()
	d.IK = []IKData{{Name: "arm", Bones: []int{1, 2}, Target: 3, Mix: 1, Bend: 1}}
	p, err := NewPose(d)
	if err != nil {
		t.Fatal(err)
	}
	p.Update()
	if x, y := tip(p, 2); math.Abs(x-120) > 1e-3 || math.Abs(y-80) > 1e-3 {
		t.Fatalf("tip = (%.3f, %.3f), want (120, 80)", x, y)
	}
	// A positive bend turns the lower bone counter-clockwise, which puts
	// the elbow on the clockwise side of the shoulder→target line.
	if b := &p.bones[2]; (120*b.worldY - 80*b.worldX) >= 0 {
		t.Errorf("elbow (%.1f, %.1f) bends the wrong way", b.worldX, b.worldY)
	}
}

func TestOneBoneIKAimsAndStretches(t *testing.T) {
	d := chain()
	d.IK = []IKData{{Name: "aim", Bones: []int{1}, Target: 3, Mix: 1, Stretch: true}}
	d.Bones[3].X, d.Bones[3].Y = 0, 300
	p, err := NewPose(d)
	if err != nil {
		t.Fatal(err)
	}
	p.Update()
	if x, y := tip(p, 1); math.Abs(x) > 1e-3 || math.Abs(y-300) > 1e-3 {
		t.Fatalf("tip = (%.3f, %.3f), want (0, 300)", x, y)
	}
	// The child follows the constrained bone because it is placed again after the constraint.
	if b := &p.bones[2]; math.Abs(b.worldX) > 1e-3 || math.Abs(b.worldY-300) > 1e-3 {
		t.Errorf("child origin = (%.3f, %.3f), want (0, 300)", b.worldX, b.worldY)
	}
}

func TestInheritNoRotation(t *testing.T) {
	d := chain()
	d.Bones[1].Rotation = 90
	d.Bones[1].ScaleX, d.Bones[1].ScaleY = 2, 2
	d.Bones[2].Inherit = InheritNoRotationOrReflection
	p, err := NewPose(d)
	if err != nil {
		t.Fatal(err)
	}
	p.Update()
	b := &p.bones[2]
	// Scale is inherited, the parent's quarter turn is not.
	if !near(b.a, 2) || !near(b.c, 0) || !near(b.b, 0) || !near(b.d, 2) {
		t.Errorf("world matrix = [%.3f %.3f; %.3f %.3f]", b.a, b.b, b.c, b.d)
	}
	if !near(b.worldX, 0) || !near(b.worldY, 200) {
		t.Errorf("origin = (%.3f, %.3f), want (0, 200)", b.worldX, b.worldY)
	}
}

func TestTransformConstraintCopiesWorldRotation(t *testing.T) {
	d := chain()
	d.Bones[3].Rotation = 30
	d.Transforms = []TransformData{{Name: "follow", Bones: []int{1}, Target: 3, MixRotate: 1, OffsetRotation: 15}}
	p, err := NewPose(d)
	if err != nil {
		t.Fatal(err)
	}
	p.Update()
	b := &p.bones[1]
	if got := math.Atan2(b.c, b.a) * radToDeg; !near(got, 45) {
		t.Errorf("rotation = %.4f, want 45", got)
	}
	if !near(b.applied.rotation, 45) {
		t.Errorf("applied rotation = %.4f, want 45", b.applied.rotation)
	}
}

func TestRejectsUnsupportedFeatures(t *testing.T) {
	d := chain()
	d.Bones[2].Inherit = InheritNoScale
	if _, err := NewPose(d); err == nil {
		t.Error("NoScale inheritance was accepted")
	}
	if _, err := Read([]byte{0, 0, 0, 0, 0, 0, 0, 0, 7, '3', '.', '8', '.', '9', '9'}); err == nil {
		t.Error("a 3.8 skeleton was accepted")
	}
}
