//go:build integration

package app

import (
	"testing"

	"bd2server/internal/server/design/gamedata"
	"bd2server/internal/server/domain/notice"
	"bd2server/internal/server/protocol/wire"
)

// The session's LoggedIn callback runs after player execution. Rollover during
// LoginUser must therefore use the incoming language before that callback.
func TestMissionCompensationUsesIncomingLoginLanguage(t *testing.T) {
	g := newMissionGameplay(t)
	g.factory.options.notices = notice.NewBoard(nil)
	g.call("/LoginUser", appScalar(7, 2))
	var mission gamedata.MissionKey
	found := false
	for key, rewards := range g.owner.assembly.design.missionDesign.Missions {
		if key.GroupType != 0 || len(rewards) == 0 {
			continue
		}
		if _, limited := g.owner.assembly.design.missionDesign.Windows[[2]uint64{key.GroupID, key.ID}]; limited {
			continue
		}
		goldOnly := true
		for _, reward := range rewards {
			goldOnly = goldOnly && reward.Type == 4
		}
		if goldOnly {
			mission, found = key, true
			break
		}
	}
	if !found {
		t.Fatal("current GameData has no permanent daily gold mission fixture")
	}
	g.completeFixtures([]gamedata.MissionKey{mission})
	g.now = g.now.AddDate(0, 0, 1)
	g.factory.options.notices.SetLanguage(g.account, "ko_kr")
	g.call("/LoginUser", appScalar(7, 3))
	want := "デイリーミッション未受取報酬の配布"
	assertTitle := func() {
		t.Helper()
		for _, row := range appRows(g.call("/MailInfo", nil), 1) {
			title, _, err := wire.Bytes(row, 5)
			if err != nil {
				t.Fatal(err)
			}
			if string(title) == want {
				return
			}
		}
		t.Fatal("login rollover did not issue compensation in the incoming Japanese language")
	}
	assertTitle()
	g.reopen()
	assertTitle()
}
