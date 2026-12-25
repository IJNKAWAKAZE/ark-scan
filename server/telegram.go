package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Player 是当前请求的玩家。
type Player struct {
	ID   int64
	Name string
}

// initData 超过这个时间就不认了，玩家重新打开小程序即可
const initDataMaxAge = 24 * time.Hour

// verifyInitData 验证 Telegram 小程序带过来的 initData，返回里面的玩家。
//
// initData 是 Telegram 用机器人令牌签过名的一串参数，伪造不了。算法见
// https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
func verifyInitData(initData, botToken string) (*Player, error) {
	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, errors.New("initData 格式不对")
	}
	hash := values.Get("hash")
	if hash == "" {
		return nil, errors.New("initData 里没有 hash")
	}

	// 除 hash 以外的参数按名字排序，拼成 "名字=值"，用换行连起来
	var lines []string
	for key := range values {
		if key != "hash" {
			lines = append(lines, key+"="+values.Get(key))
		}
	}
	sort.Strings(lines)
	checkString := strings.Join(lines, "\n")

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	expected := hex.EncodeToString(hmacSHA256(secret, []byte(checkString)))
	if !hmac.Equal([]byte(expected), []byte(hash)) {
		return nil, errors.New("initData 签名不对")
	}

	authDate, _ := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if time.Since(time.Unix(authDate, 0)) > initDataMaxAge {
		return nil, errors.New("initData 过期了，请重新打开小程序")
	}

	var user struct {
		ID        int64  `json:"id"`
		FirstName string `json:"first_name"`
	}
	if err := json.Unmarshal([]byte(values.Get("user")), &user); err != nil || user.ID == 0 {
		return nil, errors.New("initData 里没有玩家信息")
	}
	return &Player{ID: user.ID, Name: user.FirstName}, nil
}

func hmacSHA256(key, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	return mac.Sum(nil)
}
