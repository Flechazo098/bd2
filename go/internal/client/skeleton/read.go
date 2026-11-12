// Package skeleton reads Spine 4.1 binary skeleton exports and evaluates
// their animated poses. It is an independent implementation written for the
// launcher's story scene: it covers bones with every keyed bone property, IK
// and transform constraints, weighted and unweighted meshes and deform keys,
// and rejects anything else instead of drawing it wrong.
package skeleton

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Inherit says which parts of the parent transform a bone inherits.
type Inherit int

const (
	InheritNormal Inherit = iota
	InheritOnlyTranslation
	InheritNoRotationOrReflection
	InheritNoScale
	InheritNoScaleOrReflection
)

// BoneData is a bone's setup pose.
type BoneData struct {
	Name     string
	Parent   int // -1 for the root
	X, Y     float64
	Rotation float64
	ScaleX   float64
	ScaleY   float64
	ShearX   float64
	ShearY   float64
	Length   float64
	Inherit  Inherit
}

// SlotData is a draw-order entry and the attachment it shows at setup.
type SlotData struct {
	Name       string
	Bone       int
	Color      uint32 // RGBA8888
	Attachment string
	Blend      int
}

// IKData is an inverse kinematics constraint for one or two bones.
type IKData struct {
	Name     string
	Order    int
	Bones    []int
	Target   int
	Mix      float64
	Softness float64
	Bend     float64
	Compress bool
	Stretch  bool
	Uniform  bool
}

// TransformData copies part of a target bone's transform onto other bones.
type TransformData struct {
	Name     string
	Order    int
	Bones    []int
	Target   int
	Local    bool
	Relative bool

	OffsetRotation, OffsetX, OffsetY         float64
	OffsetScaleX, OffsetScaleY, OffsetShearY float64
	MixRotate, MixX, MixY                    float64
	MixScaleX, MixScaleY, MixShearY          float64
}

// Weight is one bone's influence on a weighted mesh vertex, in that bone's space.
type Weight struct {
	Bone    int
	X, Y, W float64
}

// Mesh is a textured triangle mesh attachment.
type Mesh struct {
	Name      string
	Path      string
	Color     uint32
	UVs       []float64 // region-relative, two per vertex
	Triangles []uint16
	// Vertices holds slot-bone-space positions of an unweighted mesh.
	Vertices []float64
	// Weights and Counts describe a weighted mesh: vertex i uses the next
	// Counts[i] entries of Weights.
	Weights []Weight
	Counts  []int
}

// VertexCount is the number of mesh vertices.
func (m *Mesh) VertexCount() int { return len(m.UVs) / 2 }

// Weighted reports whether bones other than the slot's own move the vertices.
func (m *Mesh) Weighted() bool { return m.Counts != nil }

// DeformLength is the number of floats a deform key holds for this mesh.
func (m *Mesh) DeformLength() int {
	if m.Weighted() {
		return len(m.Weights) * 2
	}
	return len(m.Vertices)
}

// Attachment kinds in the binary format.
const (
	AttachmentRegion = iota
	AttachmentBoundingBox
	AttachmentMesh
	AttachmentLinkedMesh
	AttachmentPath
	AttachmentPoint
	AttachmentClipping
)

// Attachment is any skin entry; only meshes carry drawable data.
type Attachment struct {
	Kind int
	Mesh *Mesh
}

// Skin maps slot index and attachment name to an attachment.
type Skin struct {
	Name        string
	Attachments []map[string]Attachment
}

// Lookup returns the named attachment for a slot.
func (s *Skin) Lookup(slot int, name string) (Attachment, bool) {
	if s == nil || slot < 0 || slot >= len(s.Attachments) {
		return Attachment{}, false
	}
	a, ok := s.Attachments[slot][name]
	return a, ok
}

// Data is a parsed skeleton.
type Data struct {
	Version    string
	X, Y       float64
	Width      float64
	Height     float64
	FPS        float64
	Bones      []BoneData
	Slots      []SlotData
	IK         []IKData
	Transforms []TransformData
	Skins      []*Skin
	Animations []*Animation
}

// DefaultSkin is the skin the setup pose uses.
func (d *Data) DefaultSkin() *Skin {
	for _, skin := range d.Skins {
		if skin.Name == "default" {
			return skin
		}
	}
	return nil
}

// Animation returns the named animation or nil.
func (d *Data) Animation(name string) *Animation {
	for _, a := range d.Animations {
		if a.Name == name {
			return a
		}
	}
	return nil
}

// ErrUnsupported marks valid exports that use features this package does not evaluate.
var ErrUnsupported = errors.New("unsupported skeleton feature")

func unsupported(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrUnsupported}, args...)...)
}

type reader struct {
	buf     []byte
	pos     int
	err     error
	strings []string
	// nonessential is set when the export kept editor-only data.
	nonessential bool
}

func (r *reader) fail(format string, args ...any) {
	if r.err == nil {
		r.err = fmt.Errorf("skeleton binary at byte %d: "+format, append([]any{r.pos}, args...)...)
	}
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.buf)-r.pos {
		r.fail("needs %d more bytes, %d left", n, len(r.buf)-r.pos)
		return nil
	}
	out := r.buf[r.pos : r.pos+n]
	r.pos += n
	return out
}

func (r *reader) u8() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) boolean() bool { return r.u8() != 0 }

func (r *reader) i32() int32 {
	if b := r.take(4); b != nil {
		return int32(binary.BigEndian.Uint32(b))
	}
	return 0
}

func (r *reader) i16() int16 {
	if b := r.take(2); b != nil {
		return int16(binary.BigEndian.Uint16(b))
	}
	return 0
}

func (r *reader) f32() float64 {
	if b := r.take(4); b != nil {
		return float64(math.Float32frombits(binary.BigEndian.Uint32(b)))
	}
	return 0
}

// varint reads the format's little-endian base-128 integer. Signed values
// are zigzag encoded.
func (r *reader) varint(signed bool) int {
	var v uint32
	for shift := uint(0); shift < 35; shift += 7 {
		b := r.u8()
		v |= uint32(b&0x7f) << shift
		if b&0x80 == 0 {
			break
		}
	}
	if signed {
		return int(int32(v>>1) ^ -int32(v&1))
	}
	return int(int32(v))
}

// count reads a non-negative element count and rejects counts the remaining
// bytes could not possibly hold, so corrupt input cannot force huge allocations.
func (r *reader) count(minBytes int) int {
	n := r.varint(false)
	if n < 0 || (minBytes > 0 && n > (len(r.buf)-r.pos)/minBytes) {
		r.fail("implausible count %d", n)
		return 0
	}
	return n
}

// text reads a length-prefixed UTF-8 string; ok is false for the null string.
func (r *reader) text() (s string, ok bool) {
	n := r.varint(false)
	if n == 0 {
		return "", false
	}
	b := r.take(n - 1)
	return string(b), r.err == nil
}

// ref reads an index into the shared string table; 0 is the null string.
func (r *reader) ref() (string, bool) {
	i := r.varint(false)
	if i == 0 {
		return "", false
	}
	if i > len(r.strings) {
		r.fail("string reference %d out of %d", i, len(r.strings))
		return "", false
	}
	return r.strings[i-1], true
}

func (r *reader) index(n int, what string) int {
	i := r.varint(false)
	if i < 0 || i >= n {
		r.fail("%s index %d out of %d", what, i, n)
		return 0
	}
	return i
}

// Read parses a Spine 4.1 binary skeleton exported at scale 1.
func Read(raw []byte) (*Data, error) {
	r := &reader{buf: raw}
	d := &Data{}
	r.take(8) // hash
	d.Version, _ = r.text()
	if r.err == nil && !strings.HasPrefix(d.Version, "4.1.") {
		return nil, unsupported("skeleton version %q, want 4.1.x", d.Version)
	}
	d.X, d.Y, d.Width, d.Height = r.f32(), r.f32(), r.f32(), r.f32()
	r.nonessential = r.boolean()
	nonessential := r.nonessential
	if nonessential {
		d.FPS = r.f32()
		r.text() // images path
		r.text() // audio path
	}
	r.strings = make([]string, r.count(1))
	for i := range r.strings {
		r.strings[i], _ = r.text()
	}

	d.Bones = make([]BoneData, r.count(1))
	for i := range d.Bones {
		b := &d.Bones[i]
		b.Name, _ = r.text()
		b.Parent = -1
		if i > 0 {
			b.Parent = r.index(i, "parent bone")
		}
		b.Rotation, b.X, b.Y = r.f32(), r.f32(), r.f32()
		b.ScaleX, b.ScaleY = r.f32(), r.f32()
		b.ShearX, b.ShearY = r.f32(), r.f32()
		b.Length = r.f32()
		b.Inherit = Inherit(r.varint(false))
		if r.boolean() {
			return nil, unsupported("bone %q only exists in some skins", b.Name)
		}
		if nonessential {
			r.i32() // editor colour
		}
	}

	d.Slots = make([]SlotData, r.count(1))
	for i := range d.Slots {
		s := &d.Slots[i]
		s.Name, _ = r.text()
		s.Bone = r.index(len(d.Bones), "slot bone")
		s.Color = uint32(r.i32())
		if dark := r.i32(); dark != -1 && r.err == nil {
			return nil, unsupported("slot %q uses tint black", s.Name)
		}
		s.Attachment, _ = r.ref()
		s.Blend = r.varint(false)
	}

	d.IK = make([]IKData, r.count(1))
	for i := range d.IK {
		c := &d.IK[i]
		c.Name, _ = r.text()
		c.Order = r.varint(false)
		if r.boolean() {
			return nil, unsupported("IK constraint %q only exists in some skins", c.Name)
		}
		c.Bones = make([]int, r.count(1))
		for j := range c.Bones {
			c.Bones[j] = r.index(len(d.Bones), "IK bone")
		}
		c.Target = r.index(len(d.Bones), "IK target")
		c.Mix, c.Softness = r.f32(), r.f32()
		c.Bend = float64(int8(r.u8()))
		c.Compress, c.Stretch, c.Uniform = r.boolean(), r.boolean(), r.boolean()
	}

	d.Transforms = make([]TransformData, r.count(1))
	for i := range d.Transforms {
		c := &d.Transforms[i]
		c.Name, _ = r.text()
		c.Order = r.varint(false)
		if r.boolean() {
			return nil, unsupported("transform constraint %q only exists in some skins", c.Name)
		}
		c.Bones = make([]int, r.count(1))
		for j := range c.Bones {
			c.Bones[j] = r.index(len(d.Bones), "transform bone")
		}
		c.Target = r.index(len(d.Bones), "transform target")
		c.Local, c.Relative = r.boolean(), r.boolean()
		c.OffsetRotation, c.OffsetX, c.OffsetY = r.f32(), r.f32(), r.f32()
		c.OffsetScaleX, c.OffsetScaleY, c.OffsetShearY = r.f32(), r.f32(), r.f32()
		c.MixRotate, c.MixX, c.MixY = r.f32(), r.f32(), r.f32()
		c.MixScaleX, c.MixScaleY, c.MixShearY = r.f32(), r.f32(), r.f32()
	}

	if n := r.varint(false); n != 0 && r.err == nil {
		return nil, unsupported("%d path constraints", n)
	}

	if skin, err := readSkin(r, d, true); err != nil {
		return nil, err
	} else if skin != nil {
		d.Skins = append(d.Skins, skin)
	}
	for range r.count(1) {
		skin, err := readSkin(r, d, false)
		if err != nil {
			return nil, err
		}
		d.Skins = append(d.Skins, skin)
	}

	if n := r.varint(false); n != 0 && r.err == nil {
		return nil, unsupported("%d events", n)
	}

	animations := r.count(1)
	for range animations {
		name, _ := r.text()
		a, err := readAnimation(r, d, name)
		if err != nil {
			return nil, err
		}
		d.Animations = append(d.Animations, a)
	}
	if r.err != nil {
		return nil, r.err
	}
	if r.pos != len(r.buf) {
		return nil, fmt.Errorf("skeleton binary has %d unread trailing bytes", len(r.buf)-r.pos)
	}
	return d, nil
}

func readSkin(r *reader, d *Data, isDefault bool) (*Skin, error) {
	skin := &Skin{Name: "default"}
	if !isDefault {
		skin.Name, _ = r.ref()
		for _, n := range []int{r.count(1), r.count(1), r.count(1), r.count(1)} {
			if n != 0 && r.err == nil {
				return nil, unsupported("skin %q owns bones or constraints", skin.Name)
			}
		}
	}
	slots := r.count(1)
	if isDefault && slots == 0 {
		return nil, r.err
	}
	skin.Attachments = make([]map[string]Attachment, len(d.Slots))
	for range slots {
		slot := r.index(len(d.Slots), "skin slot")
		for range r.count(1) {
			name, _ := r.ref()
			a, err := readAttachment(r, name)
			if err != nil {
				return nil, err
			}
			if skin.Attachments[slot] == nil {
				skin.Attachments[slot] = map[string]Attachment{}
			}
			skin.Attachments[slot][name] = a
		}
	}
	return skin, r.err
}

func readAttachment(r *reader, slotKey string) (Attachment, error) {
	name, ok := r.ref()
	if !ok {
		name = slotKey
	}
	kind := int(r.u8())
	switch kind {
	case AttachmentMesh:
		m := &Mesh{Name: name}
		if path, ok := r.ref(); ok {
			m.Path = path
		} else {
			m.Path = name
		}
		m.Color = uint32(r.i32())
		n := r.count(8)
		m.UVs = make([]float64, n*2)
		for i := range m.UVs {
			m.UVs[i] = r.f32()
		}
		m.Triangles = make([]uint16, r.count(2))
		for i := range m.Triangles {
			m.Triangles[i] = uint16(r.i16())
			if int(m.Triangles[i]) >= n {
				r.fail("mesh %q triangle index %d out of %d vertices", name, m.Triangles[i], n)
			}
		}
		readVertices(r, m, n)
		r.varint(false) // hull length
		if r.boolean() {
			return Attachment{}, unsupported("mesh %q uses an image sequence", name)
		}
		if r.nonessential {
			r.take(r.count(2) * 2) // hull edges
			r.f32()                // width
			r.f32()                // height
		}
		return Attachment{Kind: kind, Mesh: m}, r.err
	case AttachmentBoundingBox:
		n := r.count(1)
		readVertices(r, &Mesh{}, n)
		if r.nonessential {
			r.i32() // editor colour
		}
		return Attachment{Kind: kind}, r.err
	default:
		if r.err != nil {
			return Attachment{}, r.err
		}
		return Attachment{}, unsupported("attachment %q of kind %d", name, kind)
	}
}

func readVertices(r *reader, m *Mesh, n int) {
	if !r.boolean() {
		m.Vertices = make([]float64, n*2)
		for i := range m.Vertices {
			m.Vertices[i] = r.f32()
		}
		return
	}
	m.Counts = make([]int, n)
	for i := range m.Counts {
		k := r.count(13)
		m.Counts[i] = k
		for range k {
			m.Weights = append(m.Weights, Weight{Bone: r.varint(false), X: r.f32(), Y: r.f32(), W: r.f32()})
		}
	}
}
