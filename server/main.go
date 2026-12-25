// ark-scan 后端。
//
//	go run . serve                    启动服务，给小程序用
//	go run . scan 照片1.jpg 照片2.jpg   不启动服务，直接识别照片，用来测试识别准不准
//	go run . gift list                列出玩家
//	go run . gift all 10              给所有玩家送 10 次
//	go run . gift 123456789 5         给一个玩家送 5 次
//
// 默认读当前目录的 config.yaml，可以用 -config 指定别的路径。
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	flag.Usage = usage
	flag.Parse()

	command := flag.Arg(0)
	if command != "serve" && command != "gift" && !(command == "scan" && flag.NArg() >= 2) {
		usage()
		os.Exit(2)
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fatal(err)
	}
	if command == "gift" {
		if err := gift(cfg, flag.Args()[1:]); err != nil {
			fatal(err)
		}
		return
	}
	dex, err := loadDex(cfg.DataDir)
	if err != nil {
		fatal(err)
	}
	words := dex.Words()
	fmt.Printf("干员 %d 个，触发词 %d 个，模型 %s\n", len(dex.Operators), len(words), cfg.Model.Name)

	if command == "serve" {
		if err := serve(cfg, dex); err != nil {
			fatal(err)
		}
		return
	}

	for _, path := range flag.Args()[1:] {
		fmt.Printf("\n== %s\n", path)
		if err := scanPhoto(cfg, dex, words, path); err != nil {
			fmt.Println("   出错:", err)
		}
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法: ark-scan [-config config.yaml] serve")
	fmt.Fprintln(os.Stderr, "      ark-scan [-config config.yaml] scan <照片>...")
	fmt.Fprintln(os.Stderr, "      ark-scan [-config config.yaml] gift list")
	fmt.Fprintln(os.Stderr, "      ark-scan [-config config.yaml] gift all <次数>")
	fmt.Fprintln(os.Stderr, "      ark-scan [-config config.yaml] gift <玩家ID> <次数>")
}

// gift 送扫描次数。服务开着的时候也能用，送完立刻生效。
// 次数写负数就是扣回去，最少扣到 0。
func gift(cfg *Config, args []string) error {
	store, err := openStore(cfg.DBPath)
	if err != nil {
		return err
	}
	defer store.Close()

	if len(args) == 1 && args[0] == "list" {
		players, err := store.Players()
		if err != nil {
			return err
		}
		fmt.Println("玩家ID\t赠送剩余\t图鉴\t名字")
		for _, p := range players {
			fmt.Printf("%d\t%d\t%d\t%s\n", p.ID, p.Bonus, p.Owned, p.Name)
		}
		return nil
	}

	if len(args) != 2 {
		usage()
		os.Exit(2)
	}
	amount, err := strconv.Atoi(args[1])
	if err != nil {
		return fmt.Errorf("次数要写整数，现在是 %q", args[1])
	}

	if args[0] == "all" {
		count, err := store.GiftAll(amount)
		if err != nil {
			return err
		}
		fmt.Printf("已给 %d 个玩家每人 %+d 次\n", count, amount)
		return nil
	}

	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("玩家ID要写数字，现在是 %q；用 gift list 可以查", args[0])
	}
	bonus, err := store.Gift(id, amount)
	if err != nil {
		return err
	}
	fmt.Printf("玩家 %d %+d 次，现在有 %d 次赠送\n", id, amount, bonus)
	return nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}

// scanPhoto 识别一张照片，打印命中的词和每个词能出哪些干员。
func scanPhoto(cfg *Config, dex *Dex, words []string, path string) error {
	image, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	mimeType := http.DetectContentType(image)
	if !strings.HasPrefix(mimeType, "image/") {
		return fmt.Errorf("不是图片文件（%s）", mimeType)
	}

	start := time.Now()
	hits, err := recognize(context.Background(), cfg.Model, words, image, mimeType)
	if err != nil {
		return err
	}
	fmt.Printf("   耗时 %.1f 秒\n", time.Since(start).Seconds())

	if len(hits) == 0 {
		fmt.Println("   没有命中任何触发词")
		return nil
	}
	for _, word := range hits {
		if ops := dex.ByOwnWord[word]; len(ops) > 0 {
			fmt.Printf("   %s -> 专属: %s\n", word, operatorNames(ops))
		}
		if ops := dex.ByRaceWord[word]; len(ops) > 0 {
			fmt.Printf("   %s -> 种族: %s，共 %d 个干员\n", word, raceNames(ops), len(ops))
		}
	}

	if got := draw(dex, cfg.StarRates, hits); got != nil {
		fmt.Printf("   抽到: %s(%d星)，因为 %s\n", got.Operator.Name, got.Operator.Star, got.Word)
	}
	return nil
}

func operatorNames(ops []*Operator) string {
	names := make([]string, len(ops))
	for i, op := range ops {
		names[i] = fmt.Sprintf("%s(%d星)", op.Name, op.Star)
	}
	return strings.Join(names, " ")
}

// raceNames 列出这些干员涉及的种族，去重，按出现顺序。
func raceNames(ops []*Operator) string {
	var races []string
	seen := map[string]bool{}
	for _, op := range ops {
		if !seen[op.Race] {
			seen[op.Race] = true
			races = append(races, op.Race)
		}
	}
	return strings.Join(races, "、")
}
