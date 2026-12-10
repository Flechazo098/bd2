package gamedata

import (
	"database/sql"
	"fmt"
)

type CustomPackageReward struct {
	Reward Reward
	MailID uint64
}

type CustomPackageSlot struct {
	GroupID, ProductID, SlotID, SlotType uint64
	Rewards                              []CustomPackageReward
}

func loadCustomPackageSlots(db *sql.DB) ([]CustomPackageSlot, error) {
	var slots []CustomPackageSlot
	err := readCashMetadata(db, "CustomPackageTable", func(raw []byte) error {
		v, err := cashScalars(raw, 1, 2, 3, 4, 5)
		if err != nil {
			return err
		}
		if v[0] == 0 || v[1] == 0 || v[2] == 0 || v[3] == 0 || (v[4] != 1 && v[4] != 2) {
			return fmt.Errorf("gamedata: invalid custom package slot")
		}
		var box, group []byte
		if err = db.QueryRow("SELECT ProtoBuf FROM RandomBoxTable WHERE id=?", v[2]).Scan(&box); err != nil {
			return err
		}
		gid, err := optionalScalar(box, 9)
		if err != nil {
			return err
		}
		if err = db.QueryRow("SELECT ProtoBuf FROM RewardGroupTable WHERE id=?", gid).Scan(&group); err != nil {
			return err
		}
		rewards, err := eventGameRewards(group, 6, 5, 4)
		if err != nil || len(rewards) == 0 {
			return fmt.Errorf("gamedata: custom package reward list missing: %w", err)
		}
		mail, err := optionalScalar(group, 7)
		if err != nil {
			return err
		}
		slot := CustomPackageSlot{GroupID: v[0], ProductID: v[1], SlotID: v[3], SlotType: v[4]}
		for _, r := range rewards {
			slot.Rewards = append(slot.Rewards, CustomPackageReward{Reward: Reward(r), MailID: mail})
		}
		slots = append(slots, slot)
		return nil
	})
	return slots, err
}
