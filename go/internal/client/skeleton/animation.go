package skeleton

import (
	"sort"
)

// Bone properties a timeline can key.
type BoneProperty int

const (
	Rotate BoneProperty = iota
	Translate
	TranslateX
	TranslateY
	Scale
	ScaleX
	ScaleY
	Shear
	ShearX
	ShearY
)

// width is how many values one key of the property holds.
func (p BoneProperty) width() int {
	switch p {
	case Translate, Scale, Shear:
		return 2
	}
	return 1
}

const (
	curveLinear  = 0
	curveStepped = 1
	curveBezier  = 2
)

// bezierSamples is how many interior points approximate a Bézier segment.
// Playback interpolates linearly between them, as the editor does.
const bezierSamples = 9

type point struct{ x, y float64 }

// Curve holds keyed values and how to interpolate between consecutive keys.
type Curve struct {
	Times  []float64
	Values []float64 // len(Times) * width
	width  int
	kinds  []byte                   // per segment
	bezier [][][bezierSamples]point // per segment, per value; nil unless Bézier
}

// key returns the index of the last key at or before t, or -1 before the first key.
func (c *Curve) key(t float64) int {
	return sort.Search(len(c.Times), func(i int) bool { return c.Times[i] > t }) - 1
}

// value interpolates value v of segment i (i is from key) at time t.
func (c *Curve) value(i, v int, t float64) float64 {
	y0 := c.Values[i*c.width+v]
	if i+1 >= len(c.Times) {
		return y0
	}
	x0, x1 := c.Times[i], c.Times[i+1]
	y1 := c.Values[(i+1)*c.width+v]
	switch c.kinds[i] {
	case curveStepped:
		return y0
	case curveBezier:
		return polyline(c.bezier[i][v], point{x0, y0}, point{x1, y1}, t)
	}
	return y0 + (t-x0)/(x1-x0)*(y1-y0)
}

// polyline evaluates the piecewise-linear path start → samples → end at x = t.
func polyline(samples [bezierSamples]point, start, end point, t float64) float64 {
	prev := start
	for _, p := range samples {
		if p.x >= t {
			return lerpAt(prev, p, t)
		}
		prev = p
	}
	return lerpAt(prev, end, t)
}

func lerpAt(a, b point, t float64) float64 {
	if b.x == a.x {
		return b.y
	}
	return a.y + (t-a.x)/(b.x-a.x)*(b.y-a.y)
}

// sampleBezier evaluates the cubic through p0, c1, c2, p1 at evenly spaced
// parameters strictly between the ends.
func sampleBezier(p0, c1, c2, p1 point) (out [bezierSamples]point) {
	for i := range out {
		s := float64(i+1) / (bezierSamples + 1)
		u := 1 - s
		w0, w1, w2, w3 := u*u*u, 3*u*u*s, 3*u*s*s, s*s*s
		out[i] = point{
			x: w0*p0.x + w1*c1.x + w2*c2.x + w3*p1.x,
			y: w0*p0.y + w1*c1.y + w2*c2.y + w3*p1.y,
		}
	}
	return out
}

// BoneTimeline keys one property of one bone.
type BoneTimeline struct {
	Bone     int
	Property BoneProperty
	Curve    Curve
}

// DeformTimeline keys vertex offsets of one mesh in one slot. Each key holds
// DeformLength floats; the curve's single value runs from 0 to 1 per segment.
type DeformTimeline struct {
	Slot  int
	Mesh  *Mesh
	Keys  [][]float64
	Curve Curve
}

// Animation is a named set of timelines.
type Animation struct {
	Name     string
	Duration float64
	Bones    []BoneTimeline
	Deforms  []DeformTimeline
}

// readCurve reads keys of the given width, each followed (except the last)
// by its segment's interpolation.
func readCurve(r *reader, keys, width int) Curve {
	c := Curve{width: width, Times: make([]float64, keys), Values: make([]float64, keys*width)}
	if keys == 0 {
		r.fail("timeline without keys")
		return c
	}
	c.kinds = make([]byte, keys-1)
	c.bezier = make([][][bezierSamples]point, keys-1)
	c.Times[0] = r.f32()
	for v := range width {
		c.Values[v] = r.f32()
	}
	for i := 1; i < keys && r.err == nil; i++ {
		c.Times[i] = r.f32()
		for v := range width {
			c.Values[i*width+v] = r.f32()
		}
		readSegment(r, &c, i-1, width)
	}
	return c
}

func readSegment(r *reader, c *Curve, seg, width int) {
	c.kinds[seg] = r.u8()
	switch c.kinds[seg] {
	case curveLinear, curveStepped:
	case curveBezier:
		c.bezier[seg] = make([][bezierSamples]point, width)
		x0, x1 := c.Times[seg], c.Times[seg+1]
		for v := range width {
			y0, y1 := c.Values[seg*c.width+v], c.Values[(seg+1)*c.width+v]
			cx1, cy1, cx2, cy2 := r.f32(), r.f32(), r.f32(), r.f32()
			c.bezier[seg][v] = sampleBezier(point{x0, y0}, point{cx1, cy1}, point{cx2, cy2}, point{x1, y1})
		}
	default:
		r.fail("unknown curve type %d", c.kinds[seg])
	}
}

func readAnimation(r *reader, d *Data, name string) (*Animation, error) {
	a := &Animation{Name: name}
	r.varint(false) // timeline count, a buffer size hint
	for range r.count(1) {
		slot := r.index(len(d.Slots), "timeline slot")
		if n := r.varint(false); n != 0 && r.err == nil {
			return nil, unsupported("animation %q keys slot %q", name, d.Slots[slot].Name)
		}
	}

	for range r.count(1) {
		bone := r.index(len(d.Bones), "timeline bone")
		for range r.count(1) {
			property := BoneProperty(r.u8())
			keys := r.count(5)
			r.varint(false) // Bézier segment count, a buffer size hint
			if property > ShearY {
				return nil, unsupported("bone timeline type %d in %q", property, name)
			}
			a.Bones = append(a.Bones, BoneTimeline{Bone: bone, Property: property, Curve: readCurve(r, keys, property.width())})
		}
	}

	for _, kind := range []string{"IK", "transform", "path"} {
		if n := r.varint(false); n != 0 && r.err == nil {
			return nil, unsupported("animation %q keys %s constraints", name, kind)
		}
	}

	for range r.count(1) {
		skin := r.index(len(d.Skins), "deform skin")
		for range r.count(1) {
			slot := r.index(len(d.Slots), "deform slot")
			for range r.count(1) {
				attachment, _ := r.ref()
				if r.err != nil {
					return nil, r.err
				}
				found, ok := d.Skins[skin].Lookup(slot, attachment)
				if !ok || found.Mesh == nil {
					return nil, unsupported("deform key on non-mesh attachment %q", attachment)
				}
				if kind := r.u8(); kind != 0 {
					return nil, unsupported("attachment timeline type %d in %q", kind, name)
				}
				t := readDeform(r, found.Mesh, r.count(5))
				t.Slot = slot
				a.Deforms = append(a.Deforms, t)
			}
		}
	}

	if n := r.varint(false); n != 0 && r.err == nil {
		return nil, unsupported("animation %q keys draw order", name)
	}
	if n := r.varint(false); n != 0 && r.err == nil {
		return nil, unsupported("animation %q keys events", name)
	}

	for _, t := range a.Bones {
		a.Duration = max(a.Duration, t.Curve.Times[len(t.Curve.Times)-1])
	}
	for _, t := range a.Deforms {
		a.Duration = max(a.Duration, t.Curve.Times[len(t.Curve.Times)-1])
	}
	return a, r.err
}

// readDeform reads deform keys. Each key stores a run of changed floats;
// the rest are zero offsets (weighted) or the setup vertices (unweighted).
func readDeform(r *reader, m *Mesh, keys int) DeformTimeline {
	t := DeformTimeline{Mesh: m, Keys: make([][]float64, keys)}
	// The curve maps time to the fraction between consecutive keys, so each
	// segment runs from 0 to 1; Values only carries the segment ends.
	t.Curve = Curve{width: 1, Times: make([]float64, keys), Values: make([]float64, keys)}
	r.varint(false) // Bézier segment count
	if keys == 0 {
		r.fail("deform timeline without keys")
		return t
	}
	t.Curve.kinds = make([]byte, keys-1)
	t.Curve.bezier = make([][][bezierSamples]point, keys-1)
	length := m.DeformLength()
	t.Curve.Times[0] = r.f32()
	for i := 0; i < keys && r.err == nil; i++ {
		key := make([]float64, length)
		if !m.Weighted() {
			copy(key, m.Vertices)
		}
		if end := r.varint(false); end != 0 {
			start := r.varint(false)
			if start < 0 || end < 0 || start+end > length {
				r.fail("deform run %d+%d exceeds %d", start, end, length)
				return t
			}
			for v := start; v < start+end; v++ {
				key[v] += r.f32()
			}
		}
		t.Keys[i] = key
		if i+1 == keys {
			break
		}
		t.Curve.Times[i+1] = r.f32()
		t.Curve.Values[i], t.Curve.Values[i+1] = 0, 1
		readSegment(r, &t.Curve, i, 1)
	}
	return t
}

// fraction returns how far t lies between key i and key i+1 of a deform curve.
func (c *Curve) fraction(i int, t float64) float64 {
	x0, x1 := c.Times[i], c.Times[i+1]
	switch c.kinds[i] {
	case curveStepped:
		return 0
	case curveBezier:
		return polyline(c.bezier[i][0], point{x0, 0}, point{x1, 1}, t)
	}
	return (t - x0) / (x1 - x0)
}
