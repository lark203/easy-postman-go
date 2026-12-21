package toolkit

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func makeJWT(t *testing.T, header, payload string) string {
	t.Helper()
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	return enc(header) + "." + enc(payload) + ".c2ln"
}

func TestDecodeJWT(t *testing.T) {
	token := makeJWT(t, `{"alg":"HS256","typ":"JWT"}`, `{"sub":"123","name":"测试","exp":1700000000}`)
	info, err := DecodeJWT("Bearer "+token, time.Unix(1699999999, 0))
	if err != nil {
		t.Fatal(err)
	}
	if info.Algorithm != "HS256" {
		t.Errorf("alg = %q", info.Algorithm)
	}
	if !strings.Contains(info.Header, "\n  \"alg\": \"HS256\"") {
		t.Errorf("Header 未格式化: %s", info.Header)
	}
	if !strings.Contains(info.Payload, `"name": "测试"`) {
		t.Errorf("Payload 未格式化: %s", info.Payload)
	}
	if !info.HasExp || info.Expired {
		t.Errorf("过期判断错误: %+v", info)
	}
	if info.ExpiresAt.Unix() != 1700000000 {
		t.Errorf("exp = %v", info.ExpiresAt)
	}
	expired, err := DecodeJWT(token, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !expired.Expired {
		t.Error("到达 exp 时应视为过期")
	}
	noExp, err := DecodeJWT(makeJWT(t, `{"alg":"none"}`, `{"sub":"123"}`), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if noExp.HasExp || noExp.Expired {
		t.Errorf("无 exp 时不应判断过期: %+v", noExp)
	}
}

func TestDecodeJWTErrors(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	cases := []string{
		"",
		"a.b",
		"!!!." + enc(`{}`) + ".sig",
		enc("not json") + "." + enc(`{}`) + ".sig",
		enc(`{}`) + "." + enc(`[]`) + ".sig",
		enc(`{}`) + "." + enc(`{"exp":"abc"}`) + ".sig",
		enc(`{}`) + "." + enc(`{"exp":1e400}`) + ".sig",
	}
	for _, token := range cases {
		if _, err := DecodeJWT(token, time.Now()); err == nil {
			t.Errorf("token %q 应报错", token)
		}
	}
}
