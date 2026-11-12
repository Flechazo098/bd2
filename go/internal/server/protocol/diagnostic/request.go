// Package diagnostic summarizes request parameters without logging text, credentials or payloads.
package diagnostic

import (
	"bd2server/internal/server/protocol/wire"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
)

const (
	maxBodyBytes  = 256 << 10
	maxDepth      = 4
	maxValues     = 96
	maxItems      = 8
	maxWireFields = 4096
)

type field struct {
	number   int
	name     string
	kind     int
	repeated bool
	message  string
}

type budget struct{ values, fields int }
type values struct {
	items []slog.Value
	count int
}

var errLimit = errors.New("diagnostic limit reached")

// Request uses only protocol-defined scalar fields and nested messages. Strings
// and byte fields expose their presence and size, never their contents.
func Request(path string, body []byte) slog.Value {
	if len(path) > 80 || strings.ContainsAny(path, "\r\n\t") {
		path = "invalid-route"
	}
	attrs := []slog.Attr{slog.String("path", path), slog.Int("body_bytes", len(body))}
	message, known := requestTypes[path]
	if !known {
		return slog.GroupValue(append(attrs, slog.Bool("schema_known", false))...)
	}
	if len(body) > maxBodyBytes {
		return slog.GroupValue(append(attrs, slog.Bool("parameters_omitted", true))...)
	}
	if seq, found, err := wire.Varint(body, 1); err == nil && found {
		attrs = append(attrs, slog.Uint64("seq", seq))
	}
	b := budget{values: maxValues, fields: maxWireFields}
	attrs = append(attrs, slog.Any("parameters", messageValue(message, body, 0, &b)))
	return slog.GroupValue(attrs...)
}

func messageValue(name string, body []byte, depth int, b *budget) slog.Value {
	if depth >= maxDepth || b.values <= 0 {
		return slog.GroupValue(slog.Bool("omitted", true))
	}
	definitions := messageFields[name]
	found := make(map[int]*values)
	unknown := 0
	err := wire.Walk(body, func(raw wire.Field) error {
		b.fields--
		if b.fields < 0 {
			return errLimit
		}
		var definition *field
		for i := range definitions {
			if definitions[i].number == raw.Number {
				definition = &definitions[i]
				break
			}
		}
		if definition == nil {
			unknown++
			return nil
		}
		v := found[raw.Number]
		if v == nil {
			v = &values{}
			found[raw.Number] = v
		}
		add := func(value func() (slog.Value, error)) error {
			v.count++
			if len(v.items) >= maxItems || b.values <= 0 {
				return nil
			}
			b.values--
			item, err := value()
			if err != nil {
				return err
			}
			v.items = append(v.items, item)
			return nil
		}
		if raw.Type == 2 && definition.repeated && scalarWireType(definition.kind) >= 0 {
			return packedValues(*definition, raw.Value, add)
		}
		return add(func() (slog.Value, error) { return fieldValue(*definition, raw, depth, b) })
	})
	attrs := make([]slog.Attr, 0, len(definitions)+2)
	for _, definition := range definitions {
		v := found[definition.number]
		if v == nil {
			if definition.repeated {
				attrs = append(attrs, slog.Any(definition.name, slog.GroupValue(slog.Int("count", 0))))
				continue
			}
			// Proto3 scalar absence means zero; preserve absence for messages and private fields.
			if !definition.repeated && scalarWireType(definition.kind) >= 0 && b.values > 0 {
				b.values--
				zero, _ := numericValue(definition.kind, make([]byte, 8))
				attrs = append(attrs, slog.Any(definition.name, zero))
			}
			continue
		}
		if definition.repeated || v.count > 1 {
			items := []slog.Attr{slog.Int("count", v.count)}
			for i, item := range v.items {
				items = append(items, slog.Any(strconv.Itoa(i), item))
			}
			if v.count > len(v.items) {
				items = append(items, slog.Bool("truncated", true))
			}
			attrs = append(attrs, slog.Any(definition.name, slog.GroupValue(items...)))
		} else if len(v.items) > 0 {
			attrs = append(attrs, slog.Any(definition.name, v.items[0]))
		}
	}
	if unknown > 0 {
		attrs = append(attrs, slog.Int("unknown_field_count", unknown))
	}
	if errors.Is(err, errLimit) || b.values <= 0 {
		attrs = append(attrs, slog.Bool("truncated", true))
	}
	if err != nil && !errors.Is(err, errLimit) {
		attrs = append(attrs, slog.Bool("malformed", true))
	}
	return slog.GroupValue(attrs...)
}

func fieldValue(definition field, raw wire.Field, depth int, b *budget) (slog.Value, error) {
	if definition.kind == 0 || definition.kind == 9 || definition.kind == 12 {
		return slog.GroupValue(slog.Bool("redacted", true), slog.Int("bytes", len(raw.Value))), nil
	}
	if definition.kind == 11 {
		if raw.Type != 2 {
			return slog.Value{}, wire.ErrMalformed
		}
		return messageValue(definition.message, raw.Value, depth+1, b), nil
	}
	if raw.Type != scalarWireType(definition.kind) {
		return slog.Value{}, wire.ErrMalformed
	}
	return numericValue(definition.kind, raw.Value)
}

func scalarWireType(kind int) int {
	switch kind {
	case 1, 6, 16:
		return 1
	case 2, 7, 15:
		return 5
	case 3, 4, 5, 8, 13, 14, 17, 18:
		return 0
	default:
		return -1
	}
}

func numericValue(kind int, raw []byte) (slog.Value, error) {
	var value uint64
	switch scalarWireType(kind) {
	case 0:
		var size int
		value, size = binary.Uvarint(raw)
		if size <= 0 {
			return slog.Value{}, wire.ErrMalformed
		}
	case 1:
		if len(raw) < 8 {
			return slog.Value{}, wire.ErrMalformed
		}
		value = binary.LittleEndian.Uint64(raw)
	case 5:
		if len(raw) < 4 {
			return slog.Value{}, wire.ErrMalformed
		}
		value = uint64(binary.LittleEndian.Uint32(raw))
	}
	switch kind {
	case 1:
		return finite(math.Float64frombits(value)), nil
	case 2:
		return finite(float64(math.Float32frombits(uint32(value)))), nil
	case 3, 16:
		return slog.Int64Value(int64(value)), nil
	case 5, 14, 15:
		return slog.IntValue(int(int32(value))), nil
	case 8:
		return slog.BoolValue(value != 0), nil
	case 17:
		return slog.IntValue(int(int32(uint32(value>>1) ^ uint32(-int32(value&1))))), nil
	case 18:
		return slog.Int64Value(int64(value>>1) ^ -int64(value&1)), nil
	default:
		return slog.Uint64Value(value), nil
	}
}

func finite(value float64) slog.Value {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return slog.StringValue(fmt.Sprint(value))
	}
	return slog.Float64Value(value)
}

func packedValues(definition field, raw []byte, add func(func() (slog.Value, error)) error) error {
	for len(raw) > 0 {
		width := 0
		switch scalarWireType(definition.kind) {
		case 0:
			_, width = binary.Uvarint(raw)
		case 1:
			width = 8
		case 5:
			width = 4
		}
		if width <= 0 || len(raw) < width {
			return wire.ErrMalformed
		}
		item := raw[:width]
		if err := add(func() (slog.Value, error) { return numericValue(definition.kind, item) }); err != nil {
			return err
		}
		raw = raw[width:]
	}
	return nil
}
