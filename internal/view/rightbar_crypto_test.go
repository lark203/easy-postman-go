package view

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 请求概览必须同步展示加解密配置，而不是只展示重定向 / TLS / 代理。
func TestOverviewPanelShowsCryptoConfig(t *testing.T) {
	req := &model.Request{
		ID: "r-crypto-overview", Name: "加解密概览", Method: "POST", URL: "https://x.test",
		BodyType: "raw", BodyLang: "JSON", Body: `{"a":1}`,
		Crypto: &model.CryptoConfig{
			EncryptRequest: true, DecryptResponse: true,
			Mode: model.CryptoModeAESCBC, Key: "0123456789abcdef",
			IV: "abcdef0123456789", Encoding: model.CryptoEncodingBase64,
		},
	}
	app := appWithTab(t, req)
	app.rightPanel = 2
	tt := ui.NewTester(app.View, 1200, 1200)
	for _, want := range []string{
		"请求 / 响应加解密", "加密请求体", "解密响应体", "AES-CBC", "Base64",
		"0123456789abcdef", "abcdef0123456789",
	} {
		if !tt.HasText(want) {
			t.Errorf("请求概览缺少加解密信息 %q", want)
		}
	}
}

// 加解密代码片段要按用途插入前置 / 后置脚本，并切换到脚本页签。
func TestCryptoSnippetsInsertIntoMatchingScript(t *testing.T) {
	app := appWithTab(t, &model.Request{
		ID: "r-crypto-snippet", Name: "加解密片段", Method: "POST", URL: "https://x.test",
		BodyType: "raw", BodyLang: "JSON", Body: `{"a":1}`,
	})
	tab := app.Cur()
	app.rightPanel = 1
	tt := ui.NewTester(app.View, 1200, 1100)

	if err := tt.Click("AES-CBC 加密变量（前置）"); err != nil {
		t.Fatalf("点击前置加密片段失败: %v", err)
	}
	if tab.Tab != 5 || tab.ScriptTab != 0 {
		t.Fatalf("前置片段应切到脚本-前置页: tab=%d script=%d", tab.Tab, tab.ScriptTab)
	}
	if !strings.Contains(tab.Prescript, "pm.crypto.aesCbcEncrypt") {
		t.Errorf("前置脚本未写入加密片段: %q", tab.Prescript)
	}

	if err := tt.Click("AES-CBC 解密响应字段（后置）"); err != nil {
		t.Fatalf("点击后置解密片段失败: %v", err)
	}
	if tab.ScriptTab != 1 {
		t.Fatalf("后置片段应切到脚本-后置页: %d", tab.ScriptTab)
	}
	if !strings.Contains(tab.Postscript, "pm.crypto.aesCbcDecrypt") {
		t.Errorf("后置脚本未写入解密片段: %q", tab.Postscript)
	}
}
