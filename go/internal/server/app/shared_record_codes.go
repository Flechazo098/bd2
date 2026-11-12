package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"bd2server/internal/server/domain/battle"
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/storage/outbox"
	"bd2server/internal/server/storage/shared"
)

// sharedRecordCode is a published battle record code and its owner account.
type sharedRecordCode struct {
	Source string
	Record battle.RecordCodePublication
}

func (s *sharedRuntime) consumeRecordCode(ctx context.Context, event outbox.Pending) error {
	var update battle.RecordCodePublication
	if json.Unmarshal(event.Envelope.Event.Payload, &update) != nil || update.Code == "" || len(update.Code) > 15 || !update.Revoke && len(update.Record) == 0 {
		return fmt.Errorf("invalid battle record code publication")
	}
	return s.store.Consume(ctx, event, func(tx *shared.Tx, envelope outbox.Envelope) error {
		raw, found, err := tx.Get("battle_record_codes", update.Code)
		if err != nil {
			return err
		}
		if found {
			var current sharedRecordCode
			if json.Unmarshal(raw, &current) != nil {
				return fmt.Errorf("invalid shared battle record code")
			}
			if current.Source != envelope.Source {
				// Random codes collide with negligible probability; the
				// first owner keeps the code.
				slog.Warn("battle record code already owned", "code", update.Code, "account_id", envelope.Source)
				return nil
			}
		}
		if update.Revoke {
			_, err = tx.Delete("battle_record_codes", update.Code)
			return err
		}
		raw, err = json.Marshal(sharedRecordCode{Source: envelope.Source, Record: update})
		if err != nil {
			return err
		}
		return tx.Put("battle_record_codes", update.Code, raw)
	})
}

func (s *sharedRuntime) recordCode(ctx command.Context, code string) (battle.RecordCodePublication, bool, error) {
	cancel := ctx.Cancellation
	if cancel == nil {
		cancel = context.Background()
	}
	var out sharedRecordCode
	var found bool
	err := s.store.View(cancel, func(tx *shared.Tx) error {
		raw, ok, err := tx.Get("battle_record_codes", code)
		if err != nil || !ok {
			return err
		}
		if json.Unmarshal(raw, &out) != nil {
			return fmt.Errorf("invalid shared battle record code")
		}
		found = true
		return nil
	})
	return out.Record, found, err
}
