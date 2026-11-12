package fishing

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

func TestFishSaleRoundsDecimalPremiumLikeClient(t *testing.T) {
	s, _, d := fishingFixture(t)
	// FishingInfo.GetTotalPriceWithPremium converts float to decimal before
	// AwayFromZero rounding; binary0.95*30 would incorrectly produce28.
	d.Tables["FishingPricePremiumDefaultTable"] = [][]byte{wire.AppendBytes(row(2, 1000, 3, 0), 4, binary.LittleEndian.AppendUint32(nil, math.Float32bits(0.95)))}
	price, err := s.fishPrice(Item{ID: 12, Size: 15}, 30)
	if err != nil || price != 29 {
		t.Fatalf("sale credited %d, expected decimal28.5 rounded to29: %v", price, err)
	}
}

// LocalText 38040–38041, 38037 and 38132 define codex-only successes,
// optional sale and elapsed placement time; the packet callback grants only at claim.
func TestTrapOfflineCatchPreviewClaimAndReopen(t *testing.T) {
	s, ctx, d := fishingFixture(t)
	now := time.Unix(2000000000, 0)
	s.now = func() time.Time { return now }
	s.economy = &countingEconomy{}
	ctx.Emit = func(command.Event) error { return nil }
	d.Tables["FishingDefaultTable"][0] = append(d.Tables["FishingDefaultTable"][0], row(17, 999, 18, 13, 19, 86400, 20, 2)...)
	d.Tables["FishingBoatTable"] = append(d.Tables["FishingBoatTable"], row(8, 2, 5, 2, 6, 3600, 7, 1))
	d.Tables["FishingGradePoolTable"] = append(d.Tables["FishingGradePoolTable"], row(3, 13, 2, 1, 4, 1, 5, 2))
	d.Tables["FishingFishPoolTable"] = append(d.Tables["FishingFishPoolTable"], row(1, 12, 2, 999, 3, 1, 4, 1))
	d.Tables["FishingCharTable"] = append(d.Tables["FishingCharTable"], row(1, 2, 2, 100), row(1, 3, 2, 100))
	seq := uint64(0)
	call := func(path string, fields []byte) []byte {
		t.Helper()
		seq++
		request := append(row(1, seq), fields...)
		_, body, handled, err := s.Handle(ctx, path, request)
		if err != nil || !handled {
			t.Fatalf("%s: %v", path, err)
		}
		return body
	}
	call("/FishingVoyageStart", row(2, 3))
	call("/FishingCasting", row(2, 1))
	call("/FishingBiteStart", nil)
	call("/FishingBiteFishStaminaUpdate", row(2, ^uint64(9)))
	call("/FishingBiteFishStaminaUpdate", row(2, ^uint64(9)))
	call("/FishingBiteEnd", nil)
	upgrade := call("/FishingBoatUpgrade", nil)
	if !time.UnixMilli(int64(num(upgrade, 2))).Equal(now) {
		t.Fatal("boat upgrade did not place trap")
	}
	now = now.Add(30 * time.Hour)
	preview := call("/FishingTrapInfo", nil)
	if !time.UnixMilli(int64(num(preview, 1))).Equal(now.Add(-30 * time.Hour)) {
		t.Fatal("trap preview receipt is not a native millisecond timestamp")
	}
	var catches int
	if err := wire.Walk(preview, func(f wire.Field) error {
		if f.Number == 2 {
			catches++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if catches != 24 || num(preview, 3) != 240 || num(preview, 4) != 3 || num(preview, 5) != 50 {
		t.Fatalf("offline cap/experience preview is wrong: catches=%d response=%x", catches, preview)
	}
	if len(s.state.Fish) != 1 || s.state.Level != 1 || s.state.Exp != 10 {
		t.Fatal("query granted unclaimed fish or experience")
	}
	var err error
	s, err = Open(ctx, d, s.economy, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	s.sample = func(uint64) (uint64, error) { t.Fatal("reopening rerolled settled trap attempts"); return 0, nil }
	if next := call("/FishingTrapInfo", nil); !bytes.Equal(next, preview) {
		t.Fatal("pending trap fish changed on reopen")
	}
	seq++
	request := row(1, seq)
	_, claimed, _, err := s.Handle(ctx, "/FishingTrapCumulativeReward", request)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.state.Fish) != 25 || s.state.Level != 3 || s.state.Exp != 50 {
		t.Fatal("claim did not commit fish and level progression")
	}
	indices := map[uint64]bool{}
	for _, fish := range s.state.Fish {
		if fish.Index == 0 || indices[fish.Index] {
			t.Fatal("claimed fish reused an inventory index")
		}
		indices[fish.Index] = true
	}
	s, err = Open(ctx, d, s.economy, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	_, repeated, _, err := s.Handle(ctx, "/FishingTrapCumulativeReward", request)
	if err != nil || !bytes.Equal(repeated, claimed) || len(s.state.Fish) != 25 || s.state.Exp != 50 {
		t.Fatal("claim retry after reopen duplicated or lost rewards")
	}
	if num(call("/FishingTrapInfo", nil), 3) != 0 {
		t.Fatal("claimed trap retained unclaimed experience")
	}
	// 2.38.11 FishingBoatUpgrade collects the trap first (auto-sell here) and
	// reports the resulting fishing level, experience and experience gained.
	d.Tables["FishingBoatTable"] = append(d.Tables["FishingBoatTable"], row(8, 3, 5, 3, 6, 3600, 7, 1))
	d.Tables["FishingFishTable"][0] = append(d.Tables["FishingFishTable"][0], row(6, 30, 8, 3)...)
	d.Tables["FishingPricePremiumDefaultTable"] = [][]byte{wire.AppendBytes(row(2, 1000, 3, 0), 4, binary.LittleEndian.AppendUint32(nil, math.Float32bits(1)))}
	now = now.Add(30 * time.Hour)
	pending := call("/FishingTrapInfo", nil)
	sales := s.economy.(*countingEconomy).calls
	upgraded := call("/FishingBoatUpgrade", row(2, 1))
	if num(upgraded, 1) != 3 || num(pending, 3) == 0 || num(upgraded, 6) != num(pending, 3) || num(upgraded, 4) != num(pending, 4) || num(upgraded, 5) != num(pending, 5) {
		t.Fatalf("boat upgrade trap settlement %x, preview %x", upgraded, pending)
	}
	if len(s.state.Fish) != 25 || s.state.Level != num(pending, 4) || s.state.Exp != num(pending, 5) || s.economy.(*countingEconomy).calls <= sales {
		t.Fatal("auto-sold trap catch reached the fish inventory or skipped the sale")
	}
	if num(call("/FishingTrapInfo", nil), 3) != 0 {
		t.Fatal("boat upgrade left the trap catch unclaimed")
	}
}

func TestTrapUnknownSpeciesFailInsteadOfRenormalizingPool(t *testing.T) {
	s, ctx, d := fishingFixture(t)
	now := time.Unix(2000000000, 0)
	s.now = func() time.Time { return now }
	d.Tables["FishingDefaultTable"][0] = append(d.Tables["FishingDefaultTable"][0], row(17, 999, 18, 13, 19, 86400, 20, 2)...)
	d.Tables["FishingBoatTable"] = append(d.Tables["FishingBoatTable"], row(8, 2, 5, 2, 6, 3600, 7, 1))
	s.state.Boat = 2
	d.Tables["FishingGradePoolTable"] = append(d.Tables["FishingGradePoolTable"], row(3, 13, 2, 1, 4, 1, 5, 2))
	d.Tables["FishingFishPoolTable"] = append(d.Tables["FishingFishPoolTable"], row(1, 99, 1, 12, 2, 999, 3, 1, 4, 1, 4, 1))
	s.state.Collection[12] = Collection{Min: 10, Max: 10, Created: now.Unix() - 1}
	_, _, _, err := s.Handle(ctx, "/FishingTrapInfo", row(1, 1))
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	_, body, _, err := s.Handle(ctx, "/FishingTrapInfo", row(1, 2))
	if err != nil {
		t.Fatal(err)
	}
	if fish, _, _ := wire.Bytes(body, 2); len(fish) != 0 || num(body, 3) != 0 {
		t.Fatal("unregistered sampled species was replaced by a guaranteed registered catch")
	}
	trap, err := loadTrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if trap.Cursor != now.Unix() || len(s.state.Fish) != 0 || s.state.Exp != 0 {
		t.Fatal("failed trap attempts did not consume elapsed slots without rewards")
	}
}

func TestTrapEarlyRepeatClaimPreservesPlacementAndNextCatch(t *testing.T) {
	s, ctx, d := fishingFixture(t)
	ctx.Emit = func(command.Event) error { return nil }
	now := time.Unix(2000000000, 0)
	s.now = func() time.Time { return now }
	d.Tables["FishingDefaultTable"][0] = append(d.Tables["FishingDefaultTable"][0], row(17, 999, 18, 13, 19, 86400, 20, 2)...)
	d.Tables["FishingBoatTable"] = append(d.Tables["FishingBoatTable"], row(8, 2, 5, 2, 6, 3600, 7, 1))
	d.Tables["FishingGradePoolTable"] = append(d.Tables["FishingGradePoolTable"], row(3, 13, 2, 1, 4, 1, 5, 2))
	d.Tables["FishingFishPoolTable"] = append(d.Tables["FishingFishPoolTable"], row(1, 12, 2, 999, 3, 1, 4, 1))
	s.state.Boat = 2
	s.state.Collection[12] = Collection{Min: 10, Max: 20, Created: now.Unix() - 1}
	var seq uint64
	call := func(path string, fields []byte) []byte {
		t.Helper()
		seq++
		_, body, _, err := s.Handle(ctx, path, append(row(1, seq), fields...))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return body
	}
	placed := call("/FishingTrapInfo", nil)
	receipt := num(placed, 1)
	placedAt := time.UnixMilli(int64(receipt))
	if !placedAt.Equal(now) {
		t.Fatalf("native client placement timestamp=%s want%s", placedAt, now)
	}
	now = now.Add(2 * time.Second)
	early := call("/FishingTrapCumulativeReward", row(2, 1))
	if num(early, 1) != receipt || num(early, 3) != 1 || num(early, 4) != 0 || num(early, 5) != 0 || len(s.state.Fish) != 0 {
		t.Fatalf("early auto-sale changed placement or granted a reward: %x", early)
	}
	trap, err := loadTrap(ctx)
	if err != nil || trap.Receipt != placedAt.Unix() || trap.Cursor != placedAt.Unix() {
		t.Fatal("early claim postponed the next catch", trap, err)
	}
	if elapsed := now.Sub(time.UnixMilli(int64(num(early, 1)))); elapsed != 2*time.Second || elapsed >= time.Hour {
		t.Fatalf("client would enable collection before its next frequency: elapsed=%s", elapsed)
	}
	now = now.Add(3598 * time.Second)
	claim := call("/FishingTrapCumulativeReward", nil)
	if num(claim, 5) != 10 || len(s.state.Fish) != 1 || s.state.Exp != 10 {
		t.Fatal("early claim swallowed the first elapsed catch", err)
	}
	claimedAt := num(claim, 1)
	if !time.UnixMilli(int64(claimedAt)).Equal(now) {
		t.Fatal("claim receipt is not the new native millisecond placement time")
	}
	now = now.Add(2 * time.Second)
	repeated := call("/FishingTrapCumulativeReward", row(2, 1))
	if num(repeated, 1) != claimedAt || num(repeated, 5) != 0 || len(s.state.Fish) != 1 || s.state.Exp != 10 {
		t.Fatal("immediate second claim failed to preserve rewards and timer")
	}
}
