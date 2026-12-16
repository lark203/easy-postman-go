package httpx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"easy-postman-go/internal/cryptox"
	"easy-postman-go/internal/model"
)

func TestSendEncryptsRequestAndDecryptsResponse(t *testing.T) {
	const (
		key = "0123456789abcdef"
		iv  = "abcdef0123456789"
	)
	cfg := model.CryptoConfig{
		EncryptRequest: true, DecryptResponse: true,
		Mode: model.CryptoModeAESCBC, Key: "{{aesKey}}", IV: "{{aesIv}}",
		Encoding: model.CryptoEncodingBase64,
	}
	type captured struct {
		body        string
		contentType string
	}
	got := make(chan captured, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		plain, err := cryptox.Decrypt(raw, key, iv, cfg)
		if err != nil {
			http.Error(w, "请求体解密失败: "+err.Error(), http.StatusBadRequest)
			return
		}
		got <- captured{body: string(plain), contentType: r.Header.Get("Content-Type")}
		enc, err := cryptox.Encrypt([]byte(`{"ok":true}`), key, iv, cfg)
		if err != nil {
			http.Error(w, "响应体加密失败: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(enc)
	}))
	defer srv.Close()

	req := &model.Request{
		Method: "POST", URL: srv.URL,
		BodyType: "raw", BodyLang: "JSON", Body: `{"name":"{{name}}"}`,
		Crypto: &cfg,
	}
	scope := map[string]string{"name": "Ada", "aesKey": key, "aesIv": iv}
	res, err := Send(context.Background(), req, scope, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("加密请求 / 解密响应失败: %v", err)
	}
	if string(res.Body) != `{"ok":true}` {
		t.Fatalf("响应未解密: %q", res.Body)
	}
	cap := <-got
	if cap.body != `{"name":"Ada"}` {
		t.Errorf("服务端收到的明文 = %q", cap.body)
	}
	if cap.contentType != "text/plain" {
		t.Errorf("密文请求默认 Content-Type = %q，期望 text/plain", cap.contentType)
	}
}

func TestSendRejectsInvalidEncryptedResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not-encrypted"))
	}))
	defer srv.Close()
	req := &model.Request{
		Method: "GET", URL: srv.URL,
		Crypto: &model.CryptoConfig{
			DecryptResponse: true, Mode: model.CryptoModeAESCBC,
			Key: "0123456789abcdef", IV: "abcdef0123456789", Encoding: model.CryptoEncodingBase64,
		},
	}
	if _, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second}); err == nil {
		t.Fatal("响应解密失败时应返回错误")
	}
}
