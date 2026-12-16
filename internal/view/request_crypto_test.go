package view

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/cryptox"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

func TestRequestCryptoEncryptsAndDecryptsFromRequestPane(t *testing.T) {
	const (
		key = "0123456789abcdef"
		iv  = "abcdef0123456789"
	)
	cfg := model.CryptoConfig{
		EncryptRequest: true, DecryptResponse: true,
		Mode: model.CryptoModeAESCBC, Key: key, IV: iv, Encoding: model.CryptoEncodingBase64,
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
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		got <- captured{body: string(plain), contentType: r.Header.Get("Content-Type")}
		enc, _ := cryptox.Encrypt([]byte(`{"ok":true}`), key, iv, cfg)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(enc)
	}))
	defer srv.Close()

	app := appWithTab(t, &model.Request{ID: "r-crypto", Name: "crypto", Method: "POST", URL: srv.URL})
	tab := app.Cur()
	tab.BodyType = "raw"
	tab.BodyLang = "JSON"
	tab.Body = `{"name":"Ada"}`
	tab.Crypto = cfg

	app.send(tab)
	waitSendDone(t, app)
	if tab.Resp == nil || string(tab.Resp.Body) != `{"ok":true}` {
		t.Fatalf("响应体未解密: resp=%+v err=%q", tab.Resp, tab.RespErr)
	}
	cap := <-got
	if cap.body != `{"name":"Ada"}` {
		t.Errorf("服务端收到的请求明文 = %q", cap.body)
	}
	if cap.contentType != "text/plain" {
		t.Errorf("密文请求默认 Content-Type = %q，期望 text/plain", cap.contentType)
	}
}

func TestRequestCryptoUIShowsAndPersists(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r-crypto", Name: "crypto", Method: "POST", URL: "https://example.com"})
	tab := app.Cur()
	tab.Tab = 6
	tt := ui.NewTester(app.View, 1200, 1100)
	for _, want := range []string{
		"请求 / 响应加解密", "加密请求体", "解密响应体", "算法", "密文编码", "密钥", "IV / Nonce",
	} {
		if !tt.HasText(want) {
			t.Errorf("请求设置页缺少 %q", want)
		}
	}
	tab.Crypto = model.CryptoConfig{
		EncryptRequest: true, DecryptResponse: true,
		Mode: model.CryptoModeAESCBC, Key: "{{aesKey}}", IV: "{{aesIv}}",
		Encoding: model.CryptoEncodingBase64,
	}
	if err := app.Save(); err != nil {
		t.Fatalf("保存加解密配置失败: %v", err)
	}
	ws, err := workspace.Open(app.ws.Dir)
	if err != nil {
		t.Fatal(err)
	}
	req := ws.FindRequest("r-crypto")
	if req == nil || req.Crypto == nil || !req.Crypto.EncryptRequest || !req.Crypto.DecryptResponse ||
		req.Crypto.Mode != model.CryptoModeAESCBC || req.Crypto.Key != "{{aesKey}}" {
		t.Fatalf("加解密配置未保存: %+v", req)
	}
}
