package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

type Operator struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	En         string  `json:"en"`
	Star       int     `json:"star"`
	Profession string  `json:"profession"`
	Gender     string  `json:"gender"`
	Race       string  `json:"race"`
	Birthplace string  `json:"birthplace"`
	Intro      string  `json:"intro"`
	Voices     []Voice `json:"voices"`
	// 立绘文件名。一般不用写，只有立绘不叫 "立绘_名字_1.png" 的干员才有
	PaintingFile string `json:"painting_file,omitempty"`

	// 外链，加载数据时算出来的，operators.json 里没有
	Assets Assets `json:"assets"`
}

// ProfileSection 是档案里的一段，例如"基础档案""档案资料一"。
type ProfileSection struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Dex 是全部干员数据，外加"触发词 -> 干员"的两张索引。
type Dex struct {
	Operators []*Operator

	// 干员 ID -> 档案的各个段落（来自 profiles.json）
	Profiles map[string][]ProfileSection

	// 触发词 -> 把它写成专属触发词的干员（来自 triggers.yaml）
	ByOwnWord map[string][]*Operator
	// 触发词 -> 种族里带这个词的干员（来自 races.yaml）
	ByRaceWord map[string][]*Operator
}

func loadDex(dir string) (*Dex, error) {
	dex := &Dex{
		ByOwnWord:  map[string][]*Operator{},
		ByRaceWord: map[string][]*Operator{},
	}

	raw, err := os.ReadFile(filepath.Join(dir, "operators.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &dex.Operators); err != nil {
		return nil, fmt.Errorf("解析 operators.json: %w", err)
	}

	raw, err = os.ReadFile(filepath.Join(dir, "profiles.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &dex.Profiles); err != nil {
		return nil, fmt.Errorf("解析 profiles.json: %w", err)
	}

	raceWords, err := loadWordFile(filepath.Join(dir, "races.yaml"))
	if err != nil {
		return nil, err
	}
	ownWords, err := loadWordFile(filepath.Join(dir, "triggers.yaml"))
	if err != nil {
		return nil, err
	}

	names := map[string]bool{}
	for _, op := range dex.Operators {
		names[op.Name] = true
		op.Assets = operatorAssets(op)
		for i := range op.Voices {
			op.Voices[i].URL = prtsVoiceBase + op.Voices[i].Path
		}
		for _, word := range ownWords[op.Name] {
			dex.ByOwnWord[word] = append(dex.ByOwnWord[word], op)
		}
		for _, word := range raceWords[op.Race] {
			dex.ByRaceWord[word] = append(dex.ByRaceWord[word], op)
		}
	}

	// triggers.yaml 里名字写错的话这里就报出来，免得悄悄不生效
	for name := range ownWords {
		if !names[name] {
			return nil, fmt.Errorf("triggers.yaml 里的干员不存在: %s", name)
		}
	}
	return dex, nil
}

// loadWordFile 读 races.yaml / triggers.yaml 这种 "名字: [词1, 词2]" 的文件。
func loadWordFile(path string) (map[string][]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	words := map[string][]string{}
	if err := yaml.Unmarshal(raw, &words); err != nil {
		return nil, fmt.Errorf("解析 %s: %w", filepath.Base(path), err)
	}
	return words, nil
}

// Words 返回完整的触发词表，排好序，发给模型用。
func (d *Dex) Words() []string {
	seen := map[string]bool{}
	for word := range d.ByOwnWord {
		seen[word] = true
	}
	for word := range d.ByRaceWord {
		seen[word] = true
	}
	words := make([]string, 0, len(seen))
	for word := range seen {
		words = append(words, word)
	}
	sort.Strings(words)
	return words
}
