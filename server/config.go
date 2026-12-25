package main

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	DataDir string      `yaml:"data_dir"`
	Model   ModelConfig `yaml:"model"`

	Listen     string         `yaml:"listen"`
	WebDir     string         `yaml:"web_dir"`
	DBPath     string         `yaml:"db_path"`
	PhotoDir   string         `yaml:"photo_dir"`
	DailyScans int            `yaml:"daily_scans"`
	Telegram   TelegramConfig `yaml:"telegram"`

	// 档案第 n 段需要累计获得几次才解锁，比最后一项更靠后的段落按最后一项算
	ProfileUnlock []int `yaml:"profile_unlock"`

	// 星级 -> 概率（百分比），3 代表三星及以下
	StarRates map[int]int `yaml:"star_rates"`
}

// 没配 profile_unlock 时的默认值：
// 基础档案、综合体检、客观履历、临床诊断获得就能看，档案资料一到四分别要 2、3、4、5 次，晋升记录 5 次
var defaultProfileUnlock = []int{1, 1, 1, 1, 2, 3, 4, 5, 5}

// 没配 star_rates 时用游戏寻访的概率
var defaultStarRates = map[int]int{6: 2, 5: 8, 4: 50, 3: 40}

type TelegramConfig struct {
	BotToken  string `yaml:"bot_token"`
	DevUserID int64  `yaml:"dev_user_id"`
}

type ModelConfig struct {
	BaseURL        string `yaml:"base_url"`
	APIKey         string `yaml:"api_key"`
	Name           string `yaml:"name"`
	JSONSchema     bool   `yaml:"json_schema"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

func loadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &Config{}
	if err := yaml.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("解析 %s: %w", path, err)
	}

	if cfg.Model.APIKey == "" {
		return nil, fmt.Errorf("%s 里没填 model.api_key", path)
	}
	if cfg.Model.Name == "" {
		return nil, fmt.Errorf("%s 里没填 model.name", path)
	}
	if cfg.Model.TimeoutSeconds == 0 {
		cfg.Model.TimeoutSeconds = 30
	}
	if len(cfg.StarRates) == 0 {
		cfg.StarRates = defaultStarRates
	}
	if len(cfg.ProfileUnlock) == 0 {
		cfg.ProfileUnlock = defaultProfileUnlock
	}
	if cfg.Listen == "" {
		cfg.Listen = ":8080"
	}
	if cfg.WebDir == "" {
		cfg.WebDir = "../web"
	}
	if cfg.DBPath == "" {
		cfg.DBPath = "ark-scan.db"
	}
	if cfg.PhotoDir == "" {
		cfg.PhotoDir = "photos"
	}
	if cfg.DailyScans == 0 {
		cfg.DailyScans = 10
	}
	return cfg, nil
}
