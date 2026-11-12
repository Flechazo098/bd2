package skeleton

import (
	"fmt"
	"strconv"
	"strings"
)

// Region is a packed image inside an atlas page.
type Region struct {
	Name string
	// X, Y, Width and Height locate the packed pixels in the page, with
	// Width and Height measured before any rotation.
	X, Y, Width, Height int
	// OffsetX and OffsetY are the whitespace stripped from the left and
	// bottom of the original OriginalWidth × OriginalHeight image.
	OffsetX, OffsetY              int
	OriginalWidth, OriginalHeight int
	// Degrees is how far the packer rotated the image counter-clockwise.
	Degrees int
}

// Atlas is a single-page texture atlas in the libGDX text format.
type Atlas struct {
	Page          string
	Width, Height int
	// Premultiplied reports whether the page stores premultiplied alpha.
	Premultiplied bool
	Regions       map[string]Region
}

// ParseAtlas reads a single-page atlas in the 4.x format, also accepting
// the older xy/size/orig/offset keys.
func ParseAtlas(text string) (*Atlas, error) {
	atlas := &Atlas{Regions: map[string]Region{}}
	var region *Region
	finish := func() {
		if region == nil {
			return
		}
		if region.OriginalWidth == 0 && region.OriginalHeight == 0 {
			region.OriginalWidth, region.OriginalHeight = region.Width, region.Height
		}
		atlas.Regions[region.Name] = *region
		region = nil
	}
	pages := 0
	inPage := false
	for n, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			finish()
			inPage = false
			continue
		}
		key, value, isField := strings.Cut(line, ":")
		if !isField {
			finish()
			if !inPage {
				pages++
				if pages > 1 {
					return nil, unsupported("atlas with more than one page")
				}
				atlas.Page = line
				inPage = true
				continue
			}
			region = &Region{Name: line}
			continue
		}
		key = strings.TrimSpace(key)
		values, err := ints(value, key)
		if region == nil {
			if key == "size" && err == nil && len(values) == 2 {
				atlas.Width, atlas.Height = values[0], values[1]
			}
			if key == "pma" {
				atlas.Premultiplied = strings.TrimSpace(value) == "true"
			}
			continue
		}
		switch key {
		case "bounds", "xy", "size", "offsets", "orig", "offset":
			if err != nil {
				return nil, fmt.Errorf("atlas line %d: %w", n+1, err)
			}
		}
		switch key {
		case "bounds":
			if len(values) != 4 {
				return nil, fmt.Errorf("atlas line %d: bounds needs 4 values", n+1)
			}
			region.X, region.Y, region.Width, region.Height = values[0], values[1], values[2], values[3]
		case "offsets":
			if len(values) != 4 {
				return nil, fmt.Errorf("atlas line %d: offsets needs 4 values", n+1)
			}
			region.OffsetX, region.OffsetY, region.OriginalWidth, region.OriginalHeight = values[0], values[1], values[2], values[3]
		case "xy", "size", "orig", "offset":
			if len(values) != 2 {
				return nil, fmt.Errorf("atlas line %d: %s needs 2 values", n+1, key)
			}
			switch key {
			case "xy":
				region.X, region.Y = values[0], values[1]
			case "size":
				region.Width, region.Height = values[0], values[1]
			case "orig":
				region.OriginalWidth, region.OriginalHeight = values[0], values[1]
			case "offset":
				region.OffsetX, region.OffsetY = values[0], values[1]
			}
		case "rotate":
			switch v := strings.TrimSpace(value); v {
			case "true":
				region.Degrees = 90
			case "false":
				region.Degrees = 0
			default:
				d, err := strconv.Atoi(v)
				if err != nil || d%90 != 0 {
					return nil, fmt.Errorf("atlas line %d: rotate %q", n+1, v)
				}
				region.Degrees = (d%360 + 360) % 360
			}
		case "index":
			if strings.TrimSpace(value) != "-1" {
				return nil, unsupported("indexed atlas region %q", region.Name)
			}
		}
	}
	finish()
	if atlas.Page == "" || atlas.Width <= 0 || atlas.Height <= 0 {
		return nil, fmt.Errorf("atlas has no sized page")
	}
	return atlas, nil
}

func ints(text, key string) ([]int, error) {
	var out []int
	for _, field := range strings.Split(text, ",") {
		v, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return nil, fmt.Errorf("%s value %q: %w", key, field, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// PageUV maps a coordinate given relative to the region's original image
// (0..1, y down) to a texture coordinate on the atlas page.
func (a *Atlas) PageUV(r Region, u, v float64) (float64, float64) {
	// Pixel position inside the packed (stripped, unrotated) rectangle.
	sx := u*float64(r.OriginalWidth) - float64(r.OffsetX)
	sy := v*float64(r.OriginalHeight) - float64(r.OriginalHeight-r.Height-r.OffsetY)
	w, h := float64(r.Width), float64(r.Height)
	var x, y float64
	switch r.Degrees {
	case 90:
		x, y = sy, w-sx
	case 180:
		x, y = w-sx, h-sy
	case 270:
		x, y = h-sy, sx
	default:
		x, y = sx, sy
	}
	return (float64(r.X) + x) / float64(a.Width), (float64(r.Y) + y) / float64(a.Height)
}
