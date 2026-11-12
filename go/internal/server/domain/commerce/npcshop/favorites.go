package npcshop

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"

	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/wire"
)

// Shop favorites moved from the 2.37 client's local storage to the server in
// 2.38.11. ShopInfoResponse asks a client to upload its local favorites once
// (need_favorite_migration); later changes use ShopFavoriteSave.
const (
	favoriteBucket   = "favorites"
	favoriteMigrated = "favorites_migrated"
)

func (s *Service) favoriteProducts(ctx command.Context, shop uint64) ([]uint64, error) {
	raw, _, err := ctx.State.LoadEntry("npc_shop", favoriteBucket, strconv.FormatUint(shop, 10))
	if err != nil || raw == nil {
		return nil, err
	}
	var ids []uint64
	err = wire.Walk(raw, func(f wire.Field) error {
		if f.Number != 2 || f.Type != 0 {
			return fmt.Errorf("npcshop: corrupt favorite entry")
		}
		id, _ := binary.Uvarint(f.Value)
		ids = append(ids, id)
		return nil
	})
	return ids, err
}

func (s *Service) saveFavorites(ctx command.Context, shop uint64, ids []uint64) error {
	key := strconv.FormatUint(shop, 10)
	if len(ids) == 0 {
		_, err := ctx.State.DeleteEntry("npc_shop", favoriteBucket, key)
		return err
	}
	slices.Sort(ids)
	var raw []byte
	for _, id := range slices.Compact(ids) {
		raw = wire.AppendVarint(raw, 2, id)
	}
	return ctx.State.PutEntry("npc_shop", favoriteBucket, key, raw)
}

// favoriteInfos encodes every shop's favorites as repeated ShopFavoriteDBInfo.
func (s *Service) favoriteInfos(ctx command.Context, field int) ([]byte, error) {
	entries, err := ctx.State.ListEntries("npc_shop", favoriteBucket)
	if err != nil {
		return nil, err
	}
	shops := make([]uint64, 0, len(entries))
	for key := range entries {
		shop, err := strconv.ParseUint(key, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("npcshop: corrupt favorite shop")
		}
		shops = append(shops, shop)
	}
	slices.Sort(shops)
	var out []byte
	for _, shop := range shops {
		ids, err := s.favoriteProducts(ctx, shop)
		if err != nil {
			return nil, err
		}
		info := wire.AppendVarint(nil, 1, shop)
		for _, id := range ids {
			info = wire.AppendVarint(info, 2, id)
		}
		out = wire.AppendBytes(out, field, info)
	}
	return out, nil
}

func (s *Service) favoritesMigrated(ctx command.Context) (bool, error) {
	_, found, err := ctx.State.LoadEntry("npc_shop", favoriteMigrated, "done")
	return found, err
}

func (s *Service) validFavorite(shop, product uint64) bool {
	_, ok := s.design.Products[shop][product]
	return ok
}

// ints reads a repeated int32 field in packed or unpacked encoding.
func ints(raw []byte, field int) ([]uint64, error) {
	var out []uint64
	err := wire.Walk(raw, func(f wire.Field) error {
		if f.Number != field {
			return nil
		}
		switch f.Type {
		case 0:
			v, _ := binary.Uvarint(f.Value)
			out = append(out, v)
			return nil
		case 2:
			for rest := f.Value; len(rest) > 0; {
				v, n := binary.Uvarint(rest)
				if n <= 0 {
					return fmt.Errorf("npcshop: malformed packed favorites")
				}
				out = append(out, v)
				rest = rest[n:]
			}
			return nil
		}
		return fmt.Errorf("npcshop: malformed favorites")
	})
	return out, err
}

func (s *Service) favorite(ctx command.Context, path string, request []byte) ([]byte, error) {
	switch path {
	case "/ShopFavoriteSave":
		shop, err := scalar(request, 2)
		if err != nil {
			return nil, err
		}
		product, err := scalar(request, 3)
		if err != nil {
			return nil, err
		}
		add, err := scalar(request, 4)
		if err != nil || add > 1 || !s.validFavorite(shop, product) {
			return nil, fmt.Errorf("npcshop: invalid favorite product")
		}
		ids, err := s.favoriteProducts(ctx, shop)
		if err != nil {
			return nil, err
		}
		ids = slices.DeleteFunc(ids, func(id uint64) bool { return id == product })
		if add == 1 {
			ids = append(ids, product)
		}
		return nil, s.saveFavorites(ctx, shop, ids)
	case "/ShopFavoriteMigration":
		migrated, err := s.favoritesMigrated(ctx)
		if err != nil {
			return nil, err
		}
		if !migrated {
			infos, err := messages(request, 2)
			if err != nil {
				return nil, err
			}
			for _, info := range infos {
				shop, err := scalar(info, 1)
				if err != nil {
					return nil, err
				}
				products, err := ints(info, 2)
				if err != nil {
					return nil, err
				}
				ids, err := s.favoriteProducts(ctx, shop)
				if err != nil {
					return nil, err
				}
				// Local favorites may name products a newer GameData removed.
				for _, product := range products {
					if s.validFavorite(shop, product) {
						ids = append(ids, product)
					}
				}
				if err = s.saveFavorites(ctx, shop, ids); err != nil {
					return nil, err
				}
			}
			if err = ctx.State.PutEntry("npc_shop", favoriteMigrated, "done", []byte{1}); err != nil {
				return nil, err
			}
		}
		return s.favoriteInfos(ctx, 1)
	}
	return nil, fmt.Errorf("npcshop: unknown favorite operation")
}
