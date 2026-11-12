package missions

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"bd2server/internal/common/versionconfig"
	"bd2server/internal/server/design/gamedata"
	assets "bd2server/internal/server/domain/inventory"
	"bd2server/internal/server/domain/mail"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/storage/stateio"
)

// These synthetic rows verify server-defined compensation delivery. MailDBInfo
// fields 5/6 are literal UI text in the readable MailUI/MailLoopScrollItem.
func TestCompensationUsesRecipientLanguageAndRetainsDurableIdentity(t *testing.T) {
	for _, test := range []struct {
		locale    string
		titles    [4]string
		bodyWords [2]string
	}{
		{"en_us", [4]string{"Unclaimed daily mission reward", "Unclaimed daily milestone reward", "Unclaimed weekly mission reward", "Unclaimed weekly milestone reward"}, [2]string{"You completed mission", "You reached milestone"}},
		{"ko_kr", [4]string{"미수령 일일 미션 보상 지급", "미수령 일일 단계 보상 지급", "미수령 주간 미션 보상 지급", "미수령 주간 단계 보상 지급"}, [2]string{"미션", "달성한 단계"}},
		{"ja_jp", [4]string{"デイリーミッション未受取報酬の配布", "デイリー段階未受取報酬の配布", "ウィークリーミッション未受取報酬の配布", "ウィークリー段階未受取報酬の配布"}, [2]string{"ミッション", "段階"}},
		{"zh_tw", [4]string{"日常任務到期補發", "日常階段獎勵到期補發", "每週任務到期補發", "每週階段獎勵到期補發"}, [2]string{"任務", "階段獎勵"}},
		{"zh_cn", [4]string{"日常任务到期补发", "日常阶段奖励到期补发", "周常任务到期补发", "周常阶段奖励到期补发"}, [2]string{"任务", "阶段奖励"}},
		{"unsupported", [4]string{"Unclaimed daily mission reward", "Unclaimed daily milestone reward", "Unclaimed weekly mission reward", "Unclaimed weekly milestone reward"}, [2]string{"You completed mission", "You reached milestone"}},
	} {
		t.Run(test.locale, func(t *testing.T) {
			daily := gamedata.MissionKey{GroupID: 11, ID: 21}
			weekly := gamedata.MissionKey{GroupType: 1, GroupID: 12, ID: 22}
			design := &gamedata.MissionDesign{
				Missions: map[gamedata.MissionKey][]gamedata.Reward{
					daily: {{Type: 4, Count: 100}}, weekly: {{Type: 4, Count: 200}},
				},
				Conditions: map[gamedata.MissionKey]gamedata.MissionCondition{daily: {TargetValue: 1}, weekly: {TargetValue: 1}},
				Sections: map[gamedata.SectionRewardKey]gamedata.SectionRewardDesign{
					{ID: 31}:               {SectionValue: 1, Rewards: []gamedata.Reward{{Type: 4, Count: 300}}},
					{GroupType: 1, ID: 32}: {SectionValue: 1, Rewards: []gamedata.Reward{{Type: 4, Count: 400}}},
				},
			}
			ctx, service := newTestService(t, design)
			ctx.AccountID = "recipient"
			now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
			service.SetClock(func() time.Time { return now })
			service.SetLanguage(test.locale)
			service.state.DailyPeriod, service.state.WeeklyPeriod = "2026-11-15", "2026-11-09"
			service.state.Progress = map[string]uint64{missionName(daily): 1, missionName(weekly): 1}
			// Section eligibility counts claimed missions; use a separate completed
			// fixture row so each period has both unclaimed mission and section mail.
			for _, key := range []gamedata.MissionKey{{GroupID: 11, ID: 23}, {GroupType: 1, GroupID: 12, ID: 24}} {
				design.Missions[key] = nil
				service.state.Claimed = append(service.state.Claimed, "mission:"+missionName(key))
			}
			old := cloneSnapshot(service.state)
			wallet, err := assets.OpenWallet(ctx, stateio.RootStore{}, assets.Currency{})
			if err != nil {
				t.Fatal(err)
			}
			mailbox, err := mail.OpenService(ctx, stateio.RootStore{}, &mail.Starter{Version: versionconfig.State(), MailCount: 1}, service.inventory, wallet)
			if err != nil {
				t.Fatal(err)
			}
			if err := service.AttachMail(ctx, mailbox); err != nil {
				t.Fatal(err)
			}
			if err := service.rolloverLocked(ctx); err != nil {
				t.Fatal(err)
			}
			read := func() []byte {
				t.Helper()
				_, body, handled, err := mailbox.Handle(ctx, "/MailInfo", wire.AppendVarint(nil, 1, 1))
				if err != nil || !handled {
					t.Fatalf("MailInfo: handled=%v err=%v", handled, err)
				}
				return body
			}
			before := read()
			index := 0
			if err := wire.Walk(before, func(field wire.Field) error {
				if field.Number != 1 {
					return nil
				}
				if index >= len(test.titles) {
					t.Fatal("duplicate compensation mail")
				}
				title, _, err := wire.Bytes(field.Value, 5)
				if err != nil || string(title) != test.titles[index] {
					t.Fatalf("mail %d title=%q err=%v", index, title, err)
				}
				body, _, err := wire.Bytes(field.Value, 6)
				period, identity := "2026-11-15", []string{"11/21", "31", "12/22", "32"}[index]
				if index >= 2 {
					period = "2026-11-09"
				}
				if err != nil || !strings.Contains(string(body), period) || !strings.Contains(string(body), identity) || strings.Contains(string(body), "%!") {
					t.Fatalf("mail %d lost formatted period/identity: %q (%v)", index, body, err)
				}
				if !strings.Contains(string(body), test.bodyWords[index%2]) {
					t.Fatalf("mail %d body is not in the recipient's language: %q", index, body)
				}
				index++
				return nil
			}); err != nil || index != 4 {
				t.Fatalf("compensation rows=%d err=%v", index, err)
			}
			// Replay the old mission snapshot after reopening the durable mailbox,
			// as if the mission rollover had to retry its already-issued rewards.
			mailbox, err = mail.OpenService(ctx, stateio.RootStore{}, &mail.Starter{Version: versionconfig.State(), MailCount: 1}, service.inventory, wallet)
			if err != nil {
				t.Fatal(err)
			}
			service.mail, service.state = mailbox, old
			service.SetLanguage("ja_jp")
			if err := service.rolloverLocked(ctx); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, read()) {
				t.Fatal("rollover retry changed issued mail content or duplicated rewards")
			}
			entries, err := ctx.State.ListEntries("mail", "dynamic")
			if err != nil || len(entries) != 4 {
				t.Fatalf("durable mail entries=%d err=%v", len(entries), err)
			}
			var total uint64
			for _, raw := range entries {
				var entry mail.MailDBInfo
				if err := json.Unmarshal(raw, &entry); err != nil {
					t.Fatal(err)
				}
				for _, count := range entry.RewardCounts {
					total += count
				}
			}
			if total != 1000 {
				t.Fatalf("compensation attachment total=%d, want 1000", total)
			}
		})
	}
}
