package skeleton

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// Clip names an animation to sample and whether it repeats.
type Clip struct {
	Name string
	Loop bool
}

// BakedClip holds one animation sampled at the scene's frame rate. A looping
// clip covers [0, duration) and wraps to its first frame; a one-shot clip
// also includes the frame at its end.
type BakedClip struct {
	Name     string
	Loop     bool
	Duration float64
	Frames   [][]float32 // world x, y per vertex
}

// Scene is a skeleton reduced to one textured triangle list whose vertices
// move from frame to frame. The list is fixed because the skeleton never
// changes attachments, draw order or colours.
type Scene struct {
	FPS           int
	Vertices      int
	UVs           []float32 // atlas page coordinates, y down
	Indices       []uint16
	Bounds        [4]float32 // x, y, width, height of the setup pose
	Premultiplied bool
	Clips         []BakedClip
}

type drawItem struct {
	slot int
	mesh *Mesh
}

// Bake poses the skeleton for every frame of the given clips.
func Bake(skel []byte, atlasText string, fps int, clips ...Clip) (*Scene, error) {
	if fps <= 0 || fps > 240 {
		return nil, fmt.Errorf("frame rate %d out of range", fps)
	}
	data, err := Read(skel)
	if err != nil {
		return nil, err
	}
	atlas, err := ParseAtlas(atlasText)
	if err != nil {
		return nil, err
	}
	pose, err := NewPose(data)
	if err != nil {
		return nil, err
	}
	skin := data.DefaultSkin()
	scene := &Scene{FPS: fps, Premultiplied: atlas.Premultiplied}
	var items []drawItem
	for i, slot := range data.Slots {
		if slot.Attachment == "" {
			continue
		}
		a, ok := skin.Lookup(i, slot.Attachment)
		if !ok || a.Mesh == nil {
			continue // missing or invisible (bounding box) attachments draw nothing
		}
		m := a.Mesh
		if slot.Blend != 0 {
			return nil, unsupported("slot %q blend mode %d", slot.Name, slot.Blend)
		}
		if slot.Color != 0xffffffff || m.Color != 0xffffffff {
			return nil, unsupported("slot %q is tinted", slot.Name)
		}
		region, ok := atlas.Regions[m.Path]
		if !ok {
			return nil, fmt.Errorf("atlas has no region %q", m.Path)
		}
		base := scene.Vertices
		if base+m.VertexCount() > math.MaxUint16+1 {
			return nil, unsupported("more than 65536 vertices")
		}
		for v := 0; v < len(m.UVs); v += 2 {
			u, w := atlas.PageUV(region, m.UVs[v], m.UVs[v+1])
			scene.UVs = append(scene.UVs, float32(u), float32(w))
		}
		for _, t := range m.Triangles {
			scene.Indices = append(scene.Indices, uint16(base+int(t)))
		}
		scene.Vertices += m.VertexCount()
		items = append(items, drawItem{i, m})
	}
	if scene.Vertices == 0 {
		return nil, fmt.Errorf("skeleton shows no meshes")
	}

	var scratch []float64
	frame := func() []float32 {
		pose.Update()
		out := make([]float32, 0, scene.Vertices*2)
		for _, it := range items {
			scratch = pose.MeshVertices(it.slot, it.mesh, scratch)
			for _, v := range scratch {
				out = append(out, float32(v))
			}
		}
		return out
	}

	pose.SetupPose()
	setup := frame()
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for i := 0; i < len(setup); i += 2 {
		x, y := float64(setup[i]), float64(setup[i+1])
		minX, maxX = min(minX, x), max(maxX, x)
		minY, maxY = min(minY, y), max(maxY, y)
	}
	scene.Bounds = [4]float32{float32(minX), float32(minY), float32(maxX - minX), float32(maxY - minY)}

	for _, c := range clips {
		a := data.Animation(c.Name)
		if a == nil {
			return nil, fmt.Errorf("skeleton has no animation %q", c.Name)
		}
		n := max(1, int(math.Round(a.Duration*float64(fps))))
		if !c.Loop {
			n++
		}
		baked := BakedClip{Name: c.Name, Loop: c.Loop, Duration: a.Duration}
		for k := range n {
			t := min(float64(k)/float64(fps), a.Duration)
			pose.SetupPose()
			pose.Apply(a, t, c.Loop)
			baked.Frames = append(baked.Frames, frame())
		}
		scene.Clips = append(scene.Clips, baked)
	}
	return scene, nil
}

// Scene binary layout, little-endian, every section 4-byte aligned:
//
//	"BD2SCENE" u32 version=1
//	u32 fps, vertices, indices, clips, flags (bit 0: premultiplied alpha)
//	f32 bounds[4]
//	clips × { u32 frames, u32 loop, f32 duration }
//	f32 uvs[vertices*2]
//	u16 indices[indices], zero-padded to 4 bytes
//	for each clip, frames × f32 positions[vertices*2]
const sceneMagic = "BD2SCENE"

// MarshalBinary encodes the scene for the launcher page.
func (s *Scene) MarshalBinary() ([]byte, error) {
	var buf bytes.Buffer
	put := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	buf.WriteString(sceneMagic)
	flags := uint32(0)
	if s.Premultiplied {
		flags = 1
	}
	put([]uint32{1, uint32(s.FPS), uint32(s.Vertices), uint32(len(s.Indices)), uint32(len(s.Clips)), flags})
	put(s.Bounds)
	for _, c := range s.Clips {
		loop := uint32(0)
		if c.Loop {
			loop = 1
		}
		put([]uint32{uint32(len(c.Frames)), loop})
		put(float32(c.Duration))
	}
	put(s.UVs)
	put(s.Indices)
	if len(s.Indices)%2 == 1 {
		put(uint16(0))
	}
	for _, c := range s.Clips {
		for _, f := range c.Frames {
			if len(f) != s.Vertices*2 {
				return nil, fmt.Errorf("clip %q frame has %d floats, want %d", c.Name, len(f), s.Vertices*2)
			}
			put(f)
		}
	}
	return buf.Bytes(), nil
}
