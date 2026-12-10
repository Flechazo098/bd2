package commerce

import (
	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/command"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

type CashMailIssuer interface {
	IssueCashOnce(ctx command.Context, _ string, _ uint64, _ []gamedata.Reward, _ time.Time) error
}

func (e *EntitlementEconomy) ApplyCustomPurchase(ctx command.Context, identity string, costs []gamedata.Reward, rewards []gamedata.CustomPackageReward) ([]byte, error) {
	if e.mail == nil {
		return nil, fmt.Errorf("commerce: cash mail issuer unavailable")
	}
	definition, _ := json.Marshal(struct {
		Costs   []gamedata.Reward
		Rewards []gamedata.CustomPackageReward
	}{costs, rewards})
	digest := sha256.Sum256(definition)
	state, err := e.load(ctx)
	if err != nil {
		return nil, err
	}
	if receipt, ok := state.Receipts[identity+":delivery"]; ok {
		if !bytes.Equal(receipt.Definition, digest[:]) {
			return nil, fmt.Errorf("commerce: custom delivery identity reused")
		}
		return append([]byte(nil), receipt.Bundle...), nil
	}
	resolver, ok := e.graph.(interface {
		ResolveSelectedDelivery([]gamedata.BattleReward) (gamedata.CashDelivery, error)
	})
	if !ok {
		return nil, fmt.Errorf("commerce: cash delivery resolver unavailable")
	}
	var plan gamedata.CashDelivery
	for _, reward := range rewards {
		selected, err := resolver.ResolveSelectedDelivery([]gamedata.BattleReward{gamedata.BattleReward(reward.Reward)})
		if err != nil {
			return nil, err
		}
		if reward.MailID != 0 {
			leaves := selected.Direct
			for _, mail := range selected.Mail {
				leaves = append(leaves, mail.Rewards...)
			}
			plan.Mail = append(plan.Mail, gamedata.CashMailReward{TemplateID: reward.MailID, Rewards: leaves})
		} else {
			plan.Direct = append(plan.Direct, selected.Direct...)
			plan.Mail = append(plan.Mail, selected.Mail...)
		}
	}
	return e.applyPurchaseDelivery(ctx, identity, costs, plan, digest[:])
}

func (e *EntitlementEconomy) AttachCashMail(issuer CashMailIssuer) error {
	if issuer == nil {
		return fmt.Errorf("commerce: cash mail issuer unavailable")
	}
	if _, ok := e.graph.(interface {
		ResolveDelivery([]gamedata.BattleReward) (gamedata.CashDelivery, error)
	}); !ok {
		return fmt.Errorf("commerce: cash delivery resolver unavailable")
	}
	e.mail = issuer
	return nil
}
