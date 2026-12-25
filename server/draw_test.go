package main

import "testing"

func loadTestDex(t *testing.T) *Dex {
	dex, err := loadDex("../data")
	if err != nil {
		t.Fatal(err)
	}
	return dex
}

// 只看排在最前面的词：主体是驴就出阿米娅，主体是猫就出菲林，后面的词不参与。
func TestDrawUsesFirstWord(t *testing.T) {
	dex := loadTestDex(t)
	for range 200 {
		got := draw(dex, defaultStarRates, []string{"驴", "猫"})
		if got.Operator.Name != "阿米娅" || !got.Own {
			t.Fatalf("主体是驴应该出阿米娅，结果是 %s", got.Operator.Name)
		}
		got = draw(dex, defaultStarRates, []string{"猫", "驴"})
		if got.Operator.Race != "菲林" || got.Own {
			t.Fatalf("主体是猫应该出菲林，结果是 %s", got.Operator.Name)
		}
	}
}

// 只命中种族词时，星级分布应该接近配置的概率。
func TestDrawRaceFollowsStarRates(t *testing.T) {
	dex := loadTestDex(t)
	const rounds = 20000
	count := map[int]int{}
	for range rounds {
		got := draw(dex, defaultStarRates, []string{"猫"})
		if got.Operator.Race != "菲林" {
			t.Fatalf("扫猫出了 %s（%s）", got.Operator.Name, got.Operator.Race)
		}
		count[max(got.Operator.Star, 3)]++
	}
	for tier, rate := range defaultStarRates {
		percent := float64(count[tier]) * 100 / rounds
		if percent < float64(rate)-2 || percent > float64(rate)+2 {
			t.Errorf("%d星 出现 %.1f%%，配置是 %d%%", tier, percent, rate)
		}
	}
}

// 抽到的星级没有候选时，换成最近的有人的星级。
func TestNearestTier(t *testing.T) {
	onlySix := map[int][]*Operator{6: {nil}}
	if got := nearestTier(onlySix, 3); got != 6 {
		t.Errorf("只有六星时应该返回 6，结果是 %d", got)
	}
	fourAndSix := map[int][]*Operator{4: {nil}, 6: {nil}}
	if got := nearestTier(fourAndSix, 5); got != 4 {
		t.Errorf("一样近时应该取低的 4，结果是 %d", got)
	}
}

func TestDrawNoHit(t *testing.T) {
	dex := loadTestDex(t)
	if got := draw(dex, defaultStarRates, nil); got != nil {
		t.Errorf("没命中时应该返回 nil")
	}
}

func TestUnlockCount(t *testing.T) {
	rule := []int{1, 1, 2, 5}
	for index, want := range []int{1, 1, 2, 5, 5, 5} {
		if got := unlockCount(rule, index); got != want {
			t.Errorf("第 %d 段应该是 %d，结果是 %d", index, want, got)
		}
	}
}
