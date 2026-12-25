package main

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
)

// 干员的头像、立绘、语音都不存在本地，直接用 PRTS 的外链。
const (
	prtsImageBase = "https://media.prts.wiki/"
	prtsVoiceBase = "https://torappu.prts.wiki/assets/audio/"
)

// Assets 是一个干员用到的图片外链。
type Assets struct {
	Avatar   string `json:"avatar"`
	Painting string `json:"painting"`
}

func operatorAssets(op *Operator) Assets {
	painting := op.PaintingFile
	if painting == "" {
		painting = "立绘_" + op.Name + "_1.png"
	}
	return Assets{
		Avatar:   wikiImage("头像_" + op.Name + ".png"),
		Painting: wikiImage(painting),
	}
}

// Voice 是干员某一个语种的"干员报到"语音。
// 每个干员有哪些语种是从游戏数据里读出来的，所以列表里有的就一定能播。
type Voice struct {
	Lang string `json:"lang"` // 语种代号，例如 JP、CN_MANDARIN
	Name string `json:"name"` // 显示名，例如 日语
	Path string `json:"path"` // operators.json 里记的相对路径
	URL  string `json:"url"`  // 加载数据时拼出来的完整地址
}

// wikiImage 返回 PRTS 图床上某个文件的地址。图床按文件名 MD5 的前两位分目录存放。
func wikiImage(fileName string) string {
	sum := md5.Sum([]byte(fileName))
	m := hex.EncodeToString(sum[:])
	return prtsImageBase + m[:1] + "/" + m[:2] + "/" + url.PathEscape(fileName)
}
