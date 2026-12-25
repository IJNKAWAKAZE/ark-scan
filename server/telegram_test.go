package main

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// signInitData 按 Telegram 的算法造一份签好名的 initData。
func signInitData(botToken string, authDate time.Time) string {
	user := `{"id":42,"first_name":"博士"}`
	date := fmt.Sprint(authDate.Unix())
	checkString := "auth_date=" + date + "\nquery_id=abc\nuser=" + user

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	hash := hex.EncodeToString(hmacSHA256(secret, []byte(checkString)))

	values := url.Values{}
	values.Set("auth_date", date)
	values.Set("query_id", "abc")
	values.Set("user", user)
	values.Set("hash", hash)
	return values.Encode()
}

func TestVerifyInitData(t *testing.T) {
	const token = "123:test-token"
	initData := signInitData(token, time.Now())

	player, err := verifyInitData(initData, token)
	if err != nil {
		t.Fatal(err)
	}
	if player.ID != 42 || player.Name != "博士" {
		t.Errorf("玩家不对: %+v", player)
	}

	if _, err := verifyInitData(initData, "456:other-token"); err == nil {
		t.Error("换了令牌应该验证失败")
	}
	tampered := strings.Replace(initData, "42", "43", 1)
	if _, err := verifyInitData(tampered, token); err == nil {
		t.Error("改了内容应该验证失败")
	}
	old := signInitData(token, time.Now().Add(-48*time.Hour))
	if _, err := verifyInitData(old, token); err == nil {
		t.Error("过期的应该验证失败")
	}
}
