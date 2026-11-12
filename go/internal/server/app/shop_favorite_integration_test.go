//go:build integration

package app

import (
	"encoding/binary"
	"slices"
	"testing"

	"bd2server/internal/server/protocol/wire"
)

func shopFavorites(t *testing.T, body []byte, field int) map[uint64][]uint64 {
	t.Helper()
	out := map[uint64][]uint64{}
	for _, info := range appRows(body, field) {
		shop := appValue(info, 1)
		if err := wire.Walk(info, func(f wire.Field) error {
			if f.Number == 2 {
				id, _ := binary.Uvarint(f.Value)
				out[shop] = append(out[shop], id)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// 2.38.11 keeps NPC shop favorites on the server. ShopInfo asks the client to
// upload its former local favorites once; removed products are dropped, a
// second upload changes nothing and later saves persist across sessions.
func TestShopFavoritesMigrateOnceAndPersist(t *testing.T) {
	g := profileGameplay(t)
	var shop, first, second uint64
	shops := make([]uint64, 0, len(g.factory.design.npcShopDesign.Products))
	for id, products := range g.factory.design.npcShopDesign.Products {
		if len(products) >= 2 {
			shops = append(shops, id)
		}
	}
	slices.Sort(shops)
	if len(shops) == 0 {
		t.Fatal("GameData has no shop with two products")
	}
	shop = shops[0]
	var products []uint64
	for id := range g.factory.design.npcShopDesign.Products[shop] {
		products = append(products, id)
	}
	slices.Sort(products)
	first, second = products[0], products[1]
	if appValue(g.call("/ShopInfo", nil), 4) != 1 {
		t.Fatal("new account was not asked to migrate local favorites")
	}
	packed := binary.AppendUvarint(binary.AppendUvarint(nil, first), 2147483647)
	upload := wire.AppendBytes(nil, 2, wire.AppendBytes(wire.AppendVarint(nil, 1, shop), 2, packed))
	if got := shopFavorites(t, g.call("/ShopFavoriteMigration", upload), 1); !slices.Equal(got[shop], []uint64{first}) || len(got) != 1 {
		t.Fatalf("migration kept %v", got)
	}
	again := wire.AppendBytes(nil, 2, wire.AppendBytes(wire.AppendVarint(nil, 1, shop), 2, binary.AppendUvarint(nil, second)))
	if got := shopFavorites(t, g.call("/ShopFavoriteMigration", again), 1); !slices.Equal(got[shop], []uint64{first}) {
		t.Fatalf("second migration changed favorites: %v", got)
	}
	g.call("/ShopFavoriteSave", wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(nil, 2, shop), 3, second), 4, 1))
	g.call("/ShopFavoriteSave", wire.AppendVarint(wire.AppendVarint(nil, 2, shop), 3, first))
	g.execute(g.request("/ShopFavoriteSave", wire.AppendVarint(wire.AppendVarint(wire.AppendVarint(nil, 2, shop), 3, 2147483647), 4, 1)), true)
	g.reopen()
	info := g.call("/ShopInfo", nil)
	if appValue(info, 4) != 0 {
		t.Fatal("migrated account was asked to migrate again")
	}
	if got := shopFavorites(t, info, 3); !slices.Equal(got[shop], []uint64{second}) || len(got) != 1 {
		t.Fatalf("favorites after reopen %v", got)
	}
}
