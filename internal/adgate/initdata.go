package adgate

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type webAppUser struct {
	ID int64 `json:"id"`
}

func VerifyInitData(initData, botToken string, maxAge time.Duration) (int64, error) {
	if strings.TrimSpace(initData) == "" || strings.TrimSpace(botToken) == "" {
		return 0, fmt.Errorf("missing init data")
	}
	values, err := url.ParseQuery(initData)
	if err != nil {
		return 0, fmt.Errorf("invalid init data")
	}
	hash := values.Get("hash")
	if hash == "" {
		return 0, fmt.Errorf("missing hash")
	}
	values.Del("hash")

	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(values.Get(k))
	}

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	sum := hmacSHA256(secret, []byte(b.String()))
	got, err := hex.DecodeString(hash)
	if err != nil {
		return 0, fmt.Errorf("invalid hash")
	}
	if !hmac.Equal(sum, got) {
		return 0, fmt.Errorf("init data signature mismatch")
	}

	if maxAge > 0 {
		authDate, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("missing auth_date")
		}
		if time.Since(time.Unix(authDate, 0)) > maxAge {
			return 0, fmt.Errorf("init data expired")
		}
	}

	var user webAppUser
	if err := json.Unmarshal([]byte(values.Get("user")), &user); err != nil || user.ID == 0 {
		return 0, fmt.Errorf("missing user")
	}
	return user.ID, nil
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}
