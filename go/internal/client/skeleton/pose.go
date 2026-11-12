package skeleton

import (
	"math"
	"sort"
)

const (
	degToRad = math.Pi / 180
	radToDeg = 180 / math.Pi
)

func sinDeg(d float64) float64 { return math.Sin(d * degToRad) }
func cosDeg(d float64) float64 { return math.Cos(d * degToRad) }

// wrapDeg folds an angle in degrees into [-180, 180].
func wrapDeg(d float64) float64 {
	return d - 360*math.Round(d/360)
}

// wrapOnce folds an angle that is at most one turn out of range.
func wrapOnce(d float64) float64 {
	if d > 180 {
		return d - 360
	}
	if d < -180 {
		return d + 360
	}
	return d
}

type transform struct {
	x, y, rotation, scaleX, scaleY, shearX, shearY float64
}

type boneState struct {
	local   transform // setup pose plus animation
	applied transform // what the world transform was last built from
	// World transform: columns (a, c) and (b, d), origin (worldX, worldY).
	a, b, c, d     float64
	worldX, worldY float64
}

type stepKind uint8

const (
	stepBone stepKind = iota
	stepIK
	stepTransform
)

type step struct {
	kind  stepKind
	index int
}

// Pose is a mutable skeleton instance.
type Pose struct {
	data     *Data
	bones    []boneState
	children [][]int
	steps    []step
	// deform holds per-slot vertex offsets (weighted meshes) or positions
	// (unweighted meshes); nil when the slot is not deformed.
	deform [][]float64
}

// NewPose validates that every feature the skeleton uses is supported and
// returns a pose in the setup position.
func NewPose(d *Data) (*Pose, error) {
	p := &Pose{
		data:     d,
		bones:    make([]boneState, len(d.Bones)),
		children: make([][]int, len(d.Bones)),
		deform:   make([][]float64, len(d.Slots)),
	}
	for i, b := range d.Bones {
		switch b.Inherit {
		case InheritNormal, InheritNoRotationOrReflection:
		default:
			return nil, unsupported("bone %q inherit mode %d", b.Name, b.Inherit)
		}
		if b.Parent >= 0 {
			p.children[b.Parent] = append(p.children[b.Parent], i)
		}
	}
	constrained := func(name string, bones []int) error {
		for _, i := range bones {
			if d.Bones[i].Inherit != InheritNormal || d.Bones[i].Parent < 0 {
				return unsupported("constraint %q moves bone %q, which is a root or does not fully inherit", name, d.Bones[i].Name)
			}
		}
		return nil
	}
	for _, c := range d.IK {
		if len(c.Bones) < 1 || len(c.Bones) > 2 {
			return nil, unsupported("IK constraint %q with %d bones", c.Name, len(c.Bones))
		}
		if err := constrained(c.Name, c.Bones); err != nil {
			return nil, err
		}
		if len(c.Bones) == 2 && d.Bones[c.Bones[0]].Parent < 0 {
			return nil, unsupported("two-bone IK %q on the root", c.Name)
		}
	}
	for _, c := range d.Transforms {
		if c.Relative {
			return nil, unsupported("relative transform constraint %q", c.Name)
		}
		if err := constrained(c.Name, c.Bones); err != nil {
			return nil, err
		}
	}
	for _, skin := range d.Skins {
		for _, slot := range skin.Attachments {
			for name, a := range slot {
				if a.Mesh == nil {
					continue
				}
				for _, w := range a.Mesh.Weights {
					if w.Bone < 0 || w.Bone >= len(d.Bones) {
						return nil, unsupported("mesh %q weights missing bone %d", name, w.Bone)
					}
				}
			}
		}
	}
	p.order()
	p.SetupPose()
	return p, nil
}

// order computes the update sequence: a bone is placed after its parent, a
// constraint after the bones it reads, and bones below a constrained bone
// are placed again after the constraint so they follow its result.
func (p *Pose) order() {
	d := p.data
	placed := make([]bool, len(d.Bones))
	var place func(int)
	place = func(i int) {
		if i < 0 || placed[i] {
			return
		}
		place(d.Bones[i].Parent)
		placed[i] = true
		p.steps = append(p.steps, step{stepBone, i})
	}
	var unplace func([]int)
	unplace = func(bones []int) {
		for _, i := range bones {
			if placed[i] {
				unplace(p.children[i])
			}
			placed[i] = false
		}
	}

	type constraint struct {
		order int
		kind  stepKind
		index int
	}
	var all []constraint
	for i, c := range d.IK {
		all = append(all, constraint{c.Order, stepIK, i})
	}
	for i, c := range d.Transforms {
		all = append(all, constraint{c.Order, stepTransform, i})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].order < all[j].order })

	for _, c := range all {
		switch c.kind {
		case stepIK:
			ik := d.IK[c.index]
			place(ik.Target)
			parent := ik.Bones[0]
			place(parent)
			if len(ik.Bones) == 1 {
				p.steps = append(p.steps, step{stepIK, c.index})
				unplace(p.children[parent])
				continue
			}
			child := ik.Bones[len(ik.Bones)-1]
			place(child)
			p.steps = append(p.steps, step{stepIK, c.index})
			unplace(p.children[parent])
			placed[child] = true
		case stepTransform:
			tc := d.Transforms[c.index]
			place(tc.Target)
			for _, b := range tc.Bones {
				if tc.Local {
					place(d.Bones[b].Parent)
				}
				place(b)
			}
			p.steps = append(p.steps, step{stepTransform, c.index})
			for _, b := range tc.Bones {
				unplace(p.children[b])
			}
			for _, b := range tc.Bones {
				placed[b] = true
			}
		}
	}
	for i := range d.Bones {
		place(i)
	}
}

// SetupPose resets every bone and clears mesh deformation.
func (p *Pose) SetupPose() {
	for i, b := range p.data.Bones {
		p.bones[i].local = transform{b.X, b.Y, b.Rotation, b.ScaleX, b.ScaleY, b.ShearX, b.ShearY}
	}
	for i := range p.deform {
		p.deform[i] = nil
	}
}

// Apply poses the skeleton at time t of the animation on top of the setup
// pose. Properties before their first key keep the setup value. When loop is
// set, t wraps around the animation's duration.
func (p *Pose) Apply(a *Animation, t float64, loop bool) {
	if loop && a.Duration > 0 {
		t = math.Mod(t, a.Duration)
	}
	for i := range a.Bones {
		tl := &a.Bones[i]
		k := tl.Curve.key(t)
		if k < 0 {
			continue
		}
		setup := p.data.Bones[tl.Bone]
		local := &p.bones[tl.Bone].local
		v0 := tl.Curve.value(k, 0, t)
		switch tl.Property {
		case Rotate:
			local.rotation = setup.Rotation + v0
		case Translate:
			local.x = setup.X + v0
			local.y = setup.Y + tl.Curve.value(k, 1, t)
		case TranslateX:
			local.x = setup.X + v0
		case TranslateY:
			local.y = setup.Y + v0
		case Scale:
			local.scaleX = setup.ScaleX * v0
			local.scaleY = setup.ScaleY * tl.Curve.value(k, 1, t)
		case ScaleX:
			local.scaleX = setup.ScaleX * v0
		case ScaleY:
			local.scaleY = setup.ScaleY * v0
		case Shear:
			local.shearX = setup.ShearX + v0
			local.shearY = setup.ShearY + tl.Curve.value(k, 1, t)
		case ShearX:
			local.shearX = setup.ShearX + v0
		case ShearY:
			local.shearY = setup.ShearY + v0
		}
	}
	for i := range a.Deforms {
		tl := &a.Deforms[i]
		k := tl.Curve.key(t)
		if k < 0 {
			p.deform[tl.Slot] = nil
			continue
		}
		out := p.deform[tl.Slot]
		if len(out) != len(tl.Keys[k]) {
			out = make([]float64, len(tl.Keys[k]))
		}
		if k+1 >= len(tl.Keys) {
			copy(out, tl.Keys[k])
		} else {
			f := tl.Curve.fraction(k, t)
			from, to := tl.Keys[k], tl.Keys[k+1]
			for v := range out {
				out[v] = from[v] + (to[v]-from[v])*f
			}
		}
		p.deform[tl.Slot] = out
	}
}

// Update recomputes every world transform from the local pose and constraints.
func (p *Pose) Update() {
	for i := range p.bones {
		p.bones[i].applied = p.bones[i].local
	}
	for _, s := range p.steps {
		switch s.kind {
		case stepBone:
			p.place(s.index, p.bones[s.index].local)
		case stepIK:
			p.solveIK(&p.data.IK[s.index])
		case stepTransform:
			p.copyTransform(&p.data.Transforms[s.index])
		}
	}
}

// place sets a bone's applied transform and builds its world transform from
// it and the parent's world transform.
func (p *Pose) place(i int, t transform) {
	b := &p.bones[i]
	b.applied = t
	rx := t.rotation + t.shearX
	ry := t.rotation + 90 + t.shearY
	parent := p.data.Bones[i].Parent
	if parent < 0 {
		b.a, b.b = cosDeg(rx)*t.scaleX, cosDeg(ry)*t.scaleY
		b.c, b.d = sinDeg(rx)*t.scaleX, sinDeg(ry)*t.scaleY
		b.worldX, b.worldY = t.x, t.y
		return
	}
	pb := &p.bones[parent]
	b.worldX = pb.a*t.x + pb.b*t.y + pb.worldX
	b.worldY = pb.c*t.x + pb.d*t.y + pb.worldY
	// qa..qd is the part of the parent's transform the bone inherits, and
	// spin is a rotation the bone's own angles are measured against.
	qa, qb, qc, qd, spin := pb.a, pb.b, pb.c, pb.d, 0.0
	if p.data.Bones[i].Inherit == InheritNoRotationOrReflection {
		// Keep the parent's scale and shear but drop its rotation and any
		// reflection: rebuild the second column perpendicular to the first.
		if n := pb.a*pb.a + pb.c*pb.c; n > 1e-4 {
			k := math.Abs(pb.a*pb.d-pb.b*pb.c) / n
			qb, qd = -pb.c*k, pb.a*k
			spin = math.Atan2(pb.c, pb.a) * radToDeg
		} else {
			qa, qc = 0, 0
			qb, qd = -pb.b, pb.d
			spin = 90 - math.Atan2(pb.d, pb.b)*radToDeg
		}
	}
	la, lb := cosDeg(rx-spin)*t.scaleX, cosDeg(ry-spin)*t.scaleY
	lc, ld := sinDeg(rx-spin)*t.scaleX, sinDeg(ry-spin)*t.scaleY
	b.a = qa*la + qb*lc
	b.b = qa*lb + qb*ld
	b.c = qc*la + qd*lc
	b.d = qc*lb + qd*ld
}

// syncApplied derives a bone's applied transform from its world transform
// after a constraint changed the world transform directly.
func (p *Pose) syncApplied(i int) {
	b := &p.bones[i]
	pb := &p.bones[p.data.Bones[i].Parent]
	inv := 1 / (pb.a*pb.d - pb.b*pb.c)
	dx, dy := b.worldX-pb.worldX, b.worldY-pb.worldY
	t := transform{
		x: (dx*pb.d - dy*pb.b) * inv,
		y: (dy*pb.a - dx*pb.c) * inv,
	}
	// Local matrix = inverse(parent) * world.
	ia, ib, ic, id := pb.d*inv, -pb.b*inv, -pb.c*inv, pb.a*inv
	ra, rb := ia*b.a+ib*b.c, ia*b.b+ib*b.d
	rc, rd := ic*b.a+id*b.c, ic*b.b+id*b.d
	t.scaleX = math.Hypot(ra, rc)
	if t.scaleX > 1e-4 {
		det := ra*rd - rb*rc
		t.scaleY = det / t.scaleX
		t.shearY = math.Atan2(ra*rb+rc*rd, det) * radToDeg
		t.rotation = math.Atan2(rc, ra) * radToDeg
	} else {
		t.scaleX = 0
		t.scaleY = math.Hypot(rb, rd)
		t.rotation = 90 - math.Atan2(rd, rb)*radToDeg
	}
	b.applied = t
}

func (p *Pose) solveIK(c *IKData) {
	if c.Mix == 0 {
		return
	}
	target := &p.bones[c.Target]
	if len(c.Bones) == 1 {
		p.aimOne(c.Bones[0], target.worldX, target.worldY, c.Compress, c.Stretch, c.Uniform, c.Mix)
		return
	}
	p.aimTwo(c.Bones[0], c.Bones[1], target.worldX, target.worldY, c.Bend, c.Stretch, c.Uniform, c.Softness, c.Mix)
}

// toParent converts a world point into the parent space of bone i.
func (p *Pose) toParent(i int, x, y float64) (float64, float64, bool) {
	pb := &p.bones[p.data.Bones[i].Parent]
	det := pb.a*pb.d - pb.b*pb.c
	if math.Abs(det) <= 1e-4 {
		return 0, 0, false
	}
	x, y = x-pb.worldX, y-pb.worldY
	return (x*pb.d - y*pb.b) / det, (y*pb.a - x*pb.c) / det, true
}

// aimOne rotates a bone so its x axis points at the target, optionally
// scaling it so its tip reaches the target.
func (p *Pose) aimOne(i int, targetX, targetY float64, compress, stretch, uniform bool, mix float64) {
	b := &p.bones[i]
	t := b.applied
	var dx, dy float64
	if lx, ly, ok := p.toParent(i, targetX, targetY); ok {
		dx, dy = lx-t.x, ly-t.y
	}
	turn := math.Atan2(dy, dx)*radToDeg - t.shearX - t.rotation
	if t.scaleX < 0 {
		turn += 180
	}
	turn = wrapOnce(turn)
	if compress || stretch {
		reach, dist := p.data.Bones[i].Length*t.scaleX, math.Hypot(dx, dy)
		if (compress && dist < reach) || (stretch && dist > reach && reach > 1e-4) {
			s := (dist/reach-1)*mix + 1
			t.scaleX *= s
			if uniform {
				t.scaleY *= s
			}
		}
	}
	t.rotation += turn * mix
	p.place(i, t)
}

// aimTwo bends a parent/child chain so the child's tip reaches the target,
// working in the space of the parent's parent.
func (p *Pose) aimTwo(parentIndex, childIndex int, targetX, targetY, bend float64, stretch, uniform bool, softness, mix float64) {
	parent, child := &p.bones[parentIndex], &p.bones[childIndex]
	pt, ct := parent.applied, child.applied
	px, py := pt.x, pt.y
	psx, psy, csx := pt.scaleX, pt.scaleY, ct.scaleX
	sx, sy := psx, psy
	parentFlip, childFlip, sign := 0.0, 0.0, 1.0
	if psx < 0 {
		psx, parentFlip, sign = -psx, 180, -1
	}
	if psy < 0 {
		psy, sign = -psy, -sign
	}
	if csx < 0 {
		csx, childFlip = -csx, 180
	}

	// The child's origin in world space; its y offset is only honoured when
	// the parent scales uniformly and is not stretched.
	cx, cy := ct.x, 0.0
	uniformParent := math.Abs(psx-psy) <= 1e-4
	if uniformParent && !stretch {
		cy = ct.y
	}
	cwx := parent.a*cx + parent.b*cy + parent.worldX
	cwy := parent.c*cx + parent.d*cy + parent.worldY

	// Everything below is in the grandparent's space, relative to the parent's origin.
	gp := &p.bones[p.data.Bones[parentIndex].Parent]
	det := gp.a*gp.d - gp.b*gp.c
	toGP := func(x, y float64) (float64, float64) {
		x, y = x-gp.worldX, y-gp.worldY
		return (x*gp.d-y*gp.b)/det - px, (y*gp.a-x*gp.c)/det - py
	}
	ex, ey := toGP(cwx, cwy)
	l1 := math.Hypot(ex, ey)
	l2 := p.data.Bones[childIndex].Length * csx
	if l1 < 1e-4 {
		p.aimOne(parentIndex, targetX, targetY, false, stretch, false, mix)
		p.place(childIndex, transform{cx, cy, 0, ct.scaleX, ct.scaleY, ct.shearX, ct.shearY})
		return
	}
	tx, ty := toGP(targetX, targetY)
	dd := tx*tx + ty*ty

	// Softness eases the chain into full extension: within `soft` of full
	// reach the target is pulled in along a quadratic ramp.
	if softness != 0 {
		soft := softness * psx * (csx + 1) * 0.5
		dist := math.Sqrt(dd)
		over := dist - l1 - l2*psy + soft
		if over > 0 {
			f := min(1, over/(soft*2)) - 1
			pull := (over - soft*(1-f*f)) / dist
			tx -= pull * tx
			ty -= pull * ty
			dd = tx*tx + ty*ty
		}
	}

	var a1, a2 float64
	if uniformParent {
		l2 *= psx
		cos := (dd - l1*l1 - l2*l2) / (2 * l1 * l2)
		switch {
		case cos < -1:
			cos, a2 = -1, math.Pi*bend
		case cos > 1:
			cos, a2 = 1, 0
			if stretch {
				s := (math.Sqrt(dd)/(l1+l2)-1)*mix + 1
				sx *= s
				if uniform {
					sy *= s
				}
			}
		default:
			a2 = math.Acos(cos) * bend
		}
		ka, kb := l1+l2*cos, l2*math.Sin(a2)
		a1 = math.Atan2(ty*ka-tx*kb, tx*ka+ty*kb)
	} else {
		a1, a2 = ellipseReach(l1, psx*l2, psy*l2, psx, psy, tx, ty, dd, bend)
	}

	offset := math.Atan2(cy, cx) * sign
	turn := wrapOnce((a1-offset)*radToDeg + parentFlip - pt.rotation)
	p.place(parentIndex, transform{px, py, pt.rotation + turn*mix, sx, sy, 0, 0})
	turn = wrapOnce(((a2+offset)*radToDeg-ct.shearX)*sign + childFlip - ct.rotation)
	p.place(childIndex, transform{cx, cy, ct.rotation + turn*mix, ct.scaleX, ct.scaleY, ct.shearX, ct.shearY})
}

// ellipseReach solves the two-bone chain when the parent scales its axes
// differently, so the child's tip sweeps an ellipse with semi-axes a and b
// around the elbow. It returns the parent and child angles in radians.
func ellipseReach(l1, a, b, psx, psy, tx, ty, dd, bend float64) (float64, float64) {
	aa, bb := a*a, b*b
	toward := math.Atan2(ty, tx)
	// Intersect the ellipse with the circle of radius sqrt(dd): a quadratic
	// in the elbow-relative x, solved in its numerically stable form.
	c0 := bb*l1*l1 + aa*dd - aa*bb
	c1 := -2 * bb * l1
	c2 := bb - aa
	if disc := c1*c1 - 4*c2*c0; disc >= 0 {
		q := math.Sqrt(disc)
		if c1 < 0 {
			q = -q
		}
		q = -(c1 + q) / 2
		r0, r1 := q/c2, c0/q
		r := r0
		if math.Abs(r1) < math.Abs(r0) {
			r = r1
		}
		if r*r <= dd {
			y := math.Sqrt(dd-r*r) * bend
			return toward - math.Atan2(y, r), math.Atan2(y/psy, (r-l1)/psx)
		}
	}
	// Unreachable: aim at the nearest or farthest point the ellipse offers.
	nearAngle, nearX, nearY := math.Pi, l1-a, 0.0
	nearDist := nearX * nearX
	farAngle, farX, farY := 0.0, l1+a, 0.0
	farDist := farX * farX
	if c := -a * l1 / (aa - bb); c >= -1 && c <= 1 {
		c = math.Acos(c)
		x, y := a*math.Cos(c)+l1, b*math.Sin(c)
		d := x*x + y*y
		if d < nearDist {
			nearAngle, nearDist, nearX, nearY = c, d, x, y
		}
		if d > farDist {
			farAngle, farDist, farX, farY = c, d, x, y
		}
	}
	if dd <= (nearDist+farDist)/2 {
		return toward - math.Atan2(nearY*bend, nearX), nearAngle * bend
	}
	return toward - math.Atan2(farY*bend, farX), farAngle * bend
}

// copyTransform moves constrained bones toward the target's transform.
func (p *Pose) copyTransform(c *TransformData) {
	if c.MixRotate == 0 && c.MixX == 0 && c.MixY == 0 && c.MixScaleX == 0 && c.MixScaleY == 0 && c.MixShearY == 0 {
		return
	}
	if c.Local {
		p.copyLocal(c)
	} else {
		p.copyWorld(c)
	}
}

func (p *Pose) copyWorld(c *TransformData) {
	target := &p.bones[c.Target]
	ta, tb, tc, td := target.a, target.b, target.c, target.d
	// Offsets are authored for an unreflected target.
	unit := degToRad
	if ta*td-tb*tc <= 0 {
		unit = -unit
	}
	offsetRotation, offsetShearY := c.OffsetRotation*unit, c.OffsetShearY*unit
	for _, i := range c.Bones {
		b := &p.bones[i]
		if c.MixRotate != 0 {
			r := wrapRad(math.Atan2(tc, ta)-math.Atan2(b.c, b.a)+offsetRotation) * c.MixRotate
			cos, sin := math.Cos(r), math.Sin(r)
			b.a, b.b, b.c, b.d = cos*b.a-sin*b.c, cos*b.b-sin*b.d, sin*b.a+cos*b.c, sin*b.b+cos*b.d
		}
		if c.MixX != 0 || c.MixY != 0 {
			x := ta*c.OffsetX + tb*c.OffsetY + target.worldX
			y := tc*c.OffsetX + td*c.OffsetY + target.worldY
			b.worldX += (x - b.worldX) * c.MixX
			b.worldY += (y - b.worldY) * c.MixY
		}
		if c.MixScaleX != 0 {
			if s := math.Hypot(b.a, b.c); s != 0 {
				k := (s + (math.Hypot(ta, tc)-s+c.OffsetScaleX)*c.MixScaleX) / s
				b.a *= k
				b.c *= k
			}
		}
		if c.MixScaleY != 0 {
			if s := math.Hypot(b.b, b.d); s != 0 {
				k := (s + (math.Hypot(tb, td)-s+c.OffsetScaleY)*c.MixScaleY) / s
				b.b *= k
				b.d *= k
			}
		}
		if c.MixShearY > 0 {
			by := math.Atan2(b.d, b.b)
			r := wrapRad(math.Atan2(td, tb) - math.Atan2(tc, ta) - (by - math.Atan2(b.c, b.a)))
			r = by + (r+offsetShearY)*c.MixShearY
			s := math.Hypot(b.b, b.d)
			b.b, b.d = math.Cos(r)*s, math.Sin(r)*s
		}
		p.syncApplied(i)
	}
}

func (p *Pose) copyLocal(c *TransformData) {
	target := p.bones[c.Target].applied
	for _, i := range c.Bones {
		t := p.bones[i].applied
		if c.MixRotate != 0 {
			t.rotation += wrapDeg(target.rotation-t.rotation+c.OffsetRotation) * c.MixRotate
		}
		t.x += (target.x - t.x + c.OffsetX) * c.MixX
		t.y += (target.y - t.y + c.OffsetY) * c.MixY
		// Spine 4.1 leaves the local scale as the ratio it mixes toward.
		if c.MixScaleX != 0 && t.scaleX != 0 {
			t.scaleX = (t.scaleX + (target.scaleX-t.scaleX+c.OffsetScaleX)*c.MixScaleX) / t.scaleX
		}
		if c.MixScaleY != 0 && t.scaleY != 0 {
			t.scaleY = (t.scaleY + (target.scaleY-t.scaleY+c.OffsetScaleY)*c.MixScaleY) / t.scaleY
		}
		if c.MixShearY != 0 {
			t.shearY += wrapDeg(target.shearY-t.shearY+c.OffsetShearY) * c.MixShearY
		}
		p.place(i, t)
	}
}

func wrapRad(r float64) float64 {
	if r > math.Pi {
		return r - 2*math.Pi
	}
	if r < -math.Pi {
		return r + 2*math.Pi
	}
	return r
}

// MeshVertices writes the world positions of a mesh shown in a slot to out,
// two floats per vertex, and returns out.
func (p *Pose) MeshVertices(slot int, m *Mesh, out []float64) []float64 {
	out = out[:0]
	deform := p.deform[slot]
	if !m.Weighted() {
		b := &p.bones[p.data.Slots[slot].Bone]
		v := m.Vertices
		if len(deform) == len(v) {
			v = deform
		}
		for i := 0; i < len(v); i += 2 {
			out = append(out, b.a*v[i]+b.b*v[i+1]+b.worldX, b.c*v[i]+b.d*v[i+1]+b.worldY)
		}
		return out
	}
	if len(deform) != m.DeformLength() {
		deform = nil
	}
	w := 0
	for _, n := range m.Counts {
		var x, y float64
		for range n {
			inf := m.Weights[w]
			vx, vy := inf.X, inf.Y
			if deform != nil {
				vx += deform[w*2]
				vy += deform[w*2+1]
			}
			b := &p.bones[inf.Bone]
			x += (b.a*vx + b.b*vy + b.worldX) * inf.W
			y += (b.c*vx + b.d*vy + b.worldY) * inf.W
			w++
		}
		out = append(out, x, y)
	}
	return out
}
