package main

import "math/rand/v2"

// DrawResult 是一次扫描抽到的干员，以及是哪个触发词带来的。
type DrawResult struct {
	Operator *Operator
	Word     string
	// true 表示是专属触发词直接给的，false 表示是按种族随机抽的
	Own bool
}

// draw 根据命中的触发词决定出哪个干员。一次扫描只出一个。
//
// hits 按显眼程度排序，主体在最前面。从前往后找第一个能出干员的词，只用这一个词：
//   - 它是专属触发词：从对应的干员里随机选一个。
//   - 它是种族词：先按 starRates 抽星级，再从这个星级的候选里随机选一个。
//
// 排在后面的词不参与，免得拍马的时候被旁边的草截走。
// 什么都没命中时返回 nil。
func draw(dex *Dex, starRates map[int]int, hits []string) *DrawResult {
	for _, word := range hits {
		if own := dex.ByOwnWord[word]; len(own) > 0 {
			return &DrawResult{Operator: own[rand.IntN(len(own))], Word: word, Own: true}
		}
		if byRace := dex.ByRaceWord[word]; len(byRace) > 0 {
			return &DrawResult{Operator: drawByStar(byRace, starRates), Word: word}
		}
	}
	return nil
}

// drawByStar 先抽星级，再从这个星级的干员里随机选一个。
func drawByStar(ops []*Operator, starRates map[int]int) *Operator {
	// 按星级分组，三星及以下都算作 3
	byTier := map[int][]*Operator{}
	for _, op := range ops {
		tier := max(op.Star, 3)
		byTier[tier] = append(byTier[tier], op)
	}

	tier := nearestTier(byTier, rollTier(starRates))
	pool := byTier[tier]
	return pool[rand.IntN(len(pool))]
}

// rollTier 按概率抽一个星级（3 到 6）。
func rollTier(starRates map[int]int) int {
	total := 0
	for _, rate := range starRates {
		total += rate
	}
	n := rand.IntN(total)
	for tier := 6; tier >= 3; tier-- {
		n -= starRates[tier]
		if n < 0 {
			return tier
		}
	}
	return 3
}

// nearestTier 在候选里找离 want 最近的、有干员的星级。
// 一样近时取低的那个，免得缺人的星级把高星概率抬上去。
func nearestTier(byTier map[int][]*Operator, want int) int {
	for distance := 0; distance <= 3; distance++ {
		if len(byTier[want-distance]) > 0 {
			return want - distance
		}
		if len(byTier[want+distance]) > 0 {
			return want + distance
		}
	}
	return want
}
