package battle

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

// RecordCodeTopic publishes a shared battle record code or its revocation.
const RecordCodeTopic = "battle.record_code"

// Stored record fields beyond BattleRecordInfoResponse 1–4: the code of the
// current record (5) and the BattleRecordCodeDBInfo history (6). The client
// shows at most ten codes.
const (
	recordCodeField    = 5
	recordHistoryField = 6
	recordCodeHistory  = 10
	recordCodeLength   = 10
	recordCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// RecordCodePublication is the payload of RecordCodeTopic. Record holds the
// shared BattleRecordInfoResponse fields 1–4 in the current client layout.
type RecordCodePublication struct {
	Code          string
	Revoke        bool
	Mode, Content uint64
	Record        []byte `json:",omitempty"`
}

// RecordCodeLookup returns the shared BattleRecordInfoResponse of a code.
type RecordCodeLookup func(command.Context, string) (RecordCodePublication, bool, error)

func (s *Service) AttachRecordCodes(lookup RecordCodeLookup) { s.recordCodes = lookup }

func validRecordCode(code string) bool {
	if len(code) == 0 || len(code) > 15 {
		return false
	}
	for _, r := range code {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func newRecordCode() (string, error) {
	raw := make([]byte, recordCodeLength)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	for i, b := range raw {
		raw[i] = recordCodeAlphabet[int(b)%len(recordCodeAlphabet)]
	}
	return string(raw), nil
}

type recordCodeEntry struct {
	code    string
	created uint64
}

func recordCodes(raw []byte) ([]recordCodeEntry, error) {
	entries, err := messages(raw, recordHistoryField)
	if err != nil {
		return nil, err
	}
	out := make([]recordCodeEntry, 0, len(entries))
	for _, entry := range entries {
		code, _, err := wire.Bytes(entry, 1)
		if err != nil {
			return nil, err
		}
		out = append(out, recordCodeEntry{string(code), value(entry, 2)})
	}
	return out, nil
}

// withCodes replaces the stored code fields of a record.
func withCodes(raw []byte, current string, history []recordCodeEntry) ([]byte, error) {
	var out []byte
	err := wire.Walk(raw, func(f wire.Field) error {
		if f.Number != recordCodeField && f.Number != recordHistoryField {
			out = append(out, raw[f.Start:f.End]...)
		}
		return nil
	})
	if current != "" {
		out = wire.AppendString(out, recordCodeField, current)
	}
	for _, h := range history {
		out = wire.AppendBytes(out, recordHistoryField, wire.AppendVarint(wire.AppendString(nil, 1, h.code), 2, h.created))
	}
	return out, err
}

// sharedRecord keeps only the record itself: mode, content, history, damage.
func sharedRecord(raw []byte) ([]byte, error) {
	current, err := currentRecord(raw)
	if err != nil {
		return nil, err
	}
	var out []byte
	err = wire.Walk(current, func(f wire.Field) error {
		if f.Number >= 1 && f.Number <= 4 {
			out = append(out, current[f.Start:f.End]...)
		}
		return nil
	})
	return out, err
}

func (s *Service) recordCode(ctx command.Context, path string, request []byte, mode, content uint64, key string) (int, []byte, bool, error) {
	code := map[string]int{"/BattleRecordCodeInfo": 662, "/BattleRecordCodeCreate": 663, "/BattleRecordCodeHistoryDelete": 664}[path]
	if path == "/BattleRecordCodeInfo" {
		requested, _, err := wire.Bytes(request, 4)
		if err != nil || !validRecordCode(string(requested)) {
			return code, nil, true, fmt.Errorf("battle: invalid record code")
		}
		if s.recordCodes == nil {
			return code, nil, true, fmt.Errorf("battle: record code directory unavailable")
		}
		out := wire.AppendVarint(wire.AppendVarint(nil, 1, mode), 2, content)
		shared, found, err := s.recordCodes(ctx, string(requested))
		if err != nil {
			return code, nil, true, err
		}
		// An unknown code, or one shared for another stage, has no record.
		if !found || shared.Mode != mode || shared.Content != content {
			return code, out, true, nil
		}
		out = wire.AppendString(out, 3, shared.Code)
		out = wire.AppendBytes(out, 4, one(shared.Record, 3))
		return code, wire.AppendVarint(out, 5, value(shared.Record, 4)), true, nil
	}
	raw, _, err := ctx.State.LoadEntry("battle", "records", key)
	if err != nil {
		return code, nil, true, err
	}
	history, err := recordCodes(raw)
	if err != nil {
		return code, nil, true, err
	}
	current, _, err := wire.Bytes(raw, recordCodeField)
	if err != nil {
		return code, nil, true, err
	}
	publish := func(p RecordCodePublication) error {
		payload, err := json.Marshal(p)
		if err != nil {
			return err
		}
		action := "publish"
		if p.Revoke {
			action = "revoke"
		}
		return ctx.Publish(command.Event{ID: "battle-record-code:" + p.Code + ":" + action, Topic: RecordCodeTopic, Payload: payload})
	}
	if path == "/BattleRecordCodeCreate" {
		if raw == nil || len(one(raw, 3)) == 0 {
			return code, nil, true, fmt.Errorf("battle: no saved record to share")
		}
		if len(current) > 0 {
			return code, wire.AppendBytes(nil, 1, current), true, nil
		}
		next, err := newRecordCode()
		if err != nil {
			return code, nil, true, err
		}
		record, err := sharedRecord(raw)
		if err != nil {
			return code, nil, true, err
		}
		if err = publish(RecordCodePublication{Code: next, Mode: mode, Content: content, Record: record}); err != nil {
			return code, nil, true, err
		}
		history = append([]recordCodeEntry{{next, uint64(time.Now().UnixMilli())}}, history...)
		for _, dropped := range history[min(len(history), recordCodeHistory):] {
			if err = publish(RecordCodePublication{Code: dropped.code, Revoke: true, Mode: mode, Content: content}); err != nil {
				return code, nil, true, err
			}
		}
		history = history[:min(len(history), recordCodeHistory)]
		if raw, err = withCodes(raw, next, history); err != nil {
			return code, nil, true, err
		}
		return code, wire.AppendString(nil, 1, next), true, ctx.State.PutEntry("battle", "records", key, raw)
	}
	requested, _, err := wire.Bytes(request, 4)
	if err != nil || !validRecordCode(string(requested)) {
		return code, nil, true, fmt.Errorf("battle: invalid record code")
	}
	at := slices.IndexFunc(history, func(h recordCodeEntry) bool { return h.code == string(requested) })
	if at < 0 {
		// Deleting an already removed code is a retry.
		return code, nil, true, nil
	}
	history = slices.Delete(history, at, at+1)
	if string(current) == string(requested) {
		current = nil
	}
	if err = publish(RecordCodePublication{Code: string(requested), Revoke: true, Mode: mode, Content: content}); err != nil {
		return code, nil, true, err
	}
	if raw, err = withCodes(raw, string(current), history); err != nil {
		return code, nil, true, err
	}
	return code, nil, true, ctx.State.PutEntry("battle", "records", key, raw)
}
