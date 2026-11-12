package battle

import (
	"bytes"
	"testing"

	"bd2server/internal/server/protocol/wire"
)

func recordCostume(first, second []byte) []byte {
	costume := wire.AppendVarint(nil, 1, 7001)
	costume = wire.AppendVarint(costume, 2, 5)
	return append(append(costume, first...), second...)
}

func storedRecord(costume []byte, marker bool) []byte {
	char := wire.AppendBytes(wire.AppendVarint(nil, 1, 70), 7, costume)
	team := wire.AppendBytes(wire.AppendVarint(nil, 1, 0), 2, char)
	raw := wire.AppendVarint(wire.AppendVarint(nil, 1, 8), 2, 1)
	raw = wire.AppendBytes(raw, 3, wire.AppendBytes(nil, 1, team))
	raw = wire.AppendVarint(raw, 4, 900)
	if marker {
		raw = wire.AppendVarint(raw, recordLayoutField, recordLayout)
	}
	return raw
}

// A 2.37.13 record (potential_id 3, burst_level 4) reaches the 2.38.11 client
// as burst_level 3 and potential_id 4; a current record is only unmarked.
func TestStoredRecordsUseCurrentCostumeLayout(t *testing.T) {
	potentials := wire.AppendBytes(nil, 3, []byte{11, 12})
	burst := wire.AppendVarint(nil, 4, 2)
	want := storedRecord(recordCostume(wire.AppendBytes(nil, 4, []byte{11, 12}), wire.AppendVarint(nil, 3, 2)), false)
	got, err := currentRecord(storedRecord(recordCostume(potentials, burst), false))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("legacy record %x %v, want %x", got, err, want)
	}
	current := recordCostume(wire.AppendVarint(nil, 3, 2), wire.AppendBytes(nil, 4, []byte{11, 12}))
	got, err = currentRecord(storedRecord(current, true))
	if err != nil || !bytes.Equal(got, storedRecord(current, false)) {
		t.Fatalf("current record %x %v", got, err)
	}
}
