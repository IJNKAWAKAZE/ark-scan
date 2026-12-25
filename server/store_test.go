package main

import (
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	store, err := openStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	player := &Player{ID: 1, Name: "博士"}
	if err := store.SavePlayer(player); err != nil {
		t.Fatal(err)
	}
	// 再存一次不应该报错
	if err := store.SavePlayer(player); err != nil {
		t.Fatal(err)
	}

	// 一次没扫到、两次扫到同一个干员
	store.AddScan(1, "2026-12-25", nil, "")
	for range 2 {
		store.AddScan(1, "2026-12-25", []string{"驴"}, "char_002_amiya")
		if err := store.AddOwned(1, "char_002_amiya", "驴", "a.jpg"); err != nil {
			t.Fatal(err)
		}
	}

	hits, _ := store.HitsOn(1, "2026-12-25")
	if hits != 2 {
		t.Errorf("没扫到的不算次数，应该是 2，结果是 %d", hits)
	}
	if hits, _ := store.HitsOn(1, "2026-12-26"); hits != 0 {
		t.Errorf("第二天应该是 0，结果是 %d", hits)
	}

	if has, _ := store.Has(1, "char_002_amiya"); !has {
		t.Error("应该已经拥有阿米娅")
	}
	if has, _ := store.Has(2, "char_002_amiya"); has {
		t.Error("别的玩家不应该拥有")
	}

	owned, err := store.OwnedBy(1)
	if err != nil {
		t.Fatal(err)
	}
	amiya := owned["char_002_amiya"]
	if amiya == nil || amiya.Count != 2 || amiya.FirstWord != "驴" || amiya.Photo != "a.jpg" {
		t.Errorf("图鉴记录不对: %+v", amiya)
	}
}

// 赠送次数：能加、能扣、扣不到负数，没玩过的人送不了。
func TestBonus(t *testing.T) {
	store, err := openStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.Gift(1, 5); err == nil {
		t.Error("没玩过的人应该送不了")
	}
	store.SavePlayer(&Player{ID: 1, Name: "甲"})
	store.SavePlayer(&Player{ID: 2, Name: "乙"})

	if bonus, _ := store.Gift(1, 2); bonus != 2 {
		t.Errorf("送 2 次后应该是 2，结果是 %d", bonus)
	}
	if count, _ := store.GiftAll(3); count != 2 {
		t.Errorf("应该送给 2 个人，结果是 %d", count)
	}
	store.UseBonus(1)
	if bonus, _ := store.Bonus(1); bonus != 4 {
		t.Errorf("甲应该剩 4 次，结果是 %d", bonus)
	}
	if bonus, _ := store.Gift(2, -10); bonus != 0 {
		t.Errorf("扣多了应该停在 0，结果是 %d", bonus)
	}
	// 改名字不能把赠送的次数冲掉
	store.SavePlayer(&Player{ID: 1, Name: "甲改名"})
	if bonus, _ := store.Bonus(1); bonus != 4 {
		t.Errorf("改名后应该还是 4 次，结果是 %d", bonus)
	}
}
