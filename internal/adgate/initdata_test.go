package adgate

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"testing"
	"time"
)

func TestVerifyInitData(t *testing.T) {
	botToken := "123456:ABC"
	userJSON := `{"id":42,"first_name":"A"}`
	authDate := fmt.Sprintf("%d", time.Now().Unix())

	values := "auth_date=" + authDate + "\nuser=" + userJSON
	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	sum := hmacSHA256(secret, []byte(values))
	hash := hex.EncodeToString(sum)
	initData := "auth_date=" + authDate + "&user=" + url.QueryEscape(userJSON) + "&hash=" + hash

	id, err := VerifyInitData(initData, botToken, time.Hour)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != 42 {
		t.Fatalf("got user id %d", id)
	}

	if _, err := VerifyInitData(initData, "wrong", time.Hour); err == nil {
		t.Fatal("expected signature error")
	}
}

func TestHmacHelper(t *testing.T) {
	got := hmacSHA256([]byte("key"), []byte("msg"))
	wantMac := hmac.New(sha256.New, []byte("key"))
	wantMac.Write([]byte("msg"))
	want := wantMac.Sum(nil)
	if hex.EncodeToString(got) != hex.EncodeToString(want) {
		t.Fatal("hmac mismatch")
	}
}
