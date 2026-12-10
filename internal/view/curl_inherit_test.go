package view

import (
	"strings"
	"testing"

	"easy-postman-go/internal/importer"
	"easy-postman-go/internal/model"
)

// 「导出当前请求 / 复制为 cURL」必须带父集合公共请求头与继承认证，
// 否则复制出来的命令与实际发出的请求不一致。
func TestExportCurlIncludesInheritedHeaders(t *testing.T) {
	app, _ := inheritedApp(t, model.AuthTypeBearer, "parent-token")
	root := app.ws.Collections[0]
	root.Headers = []model.KV{{Enabled: true, Key: "X-From-Group", Value: "yes"}}
	app.Cur().Headers = []model.KV{{Enabled: true, Key: "X-Req", Value: "req"}}
	app.exportTarget, app.exportFormat = "当前请求", "cURL"
	app.generateExport()
	if app.exportErr != "" {
		t.Fatal(app.exportErr)
	}

	got, _, err := importer.ParseCurl(app.exportText)
	if err != nil {
		t.Fatalf("导出的 cURL 无法回读: %v\n%s", err, app.exportText)
	}
	find := func(key string) (string, bool) {
		for _, h := range got.Headers {
			if strings.EqualFold(h.Key, key) {
				return h.Value, true
			}
		}
		return "", false
	}
	if v, ok := find("X-From-Group"); !ok || v != "yes" {
		t.Errorf("cURL 缺少继承的公共请求头: %q ok=%v\n%s", v, ok, app.exportText)
	}
	if v, ok := find("X-Req"); !ok || v != "req" {
		t.Errorf("cURL 缺少请求自身头: %q ok=%v", v, ok)
	}

	// 导出不应把继承值写回编辑态。
	if len(app.Cur().Headers) != 1 || app.Cur().Headers[0].Key != "X-Req" {
		t.Errorf("编辑态 headers 被固化: %+v", app.Cur().Headers)
	}
	if app.Cur().AuthType != model.AuthTypeInherit {
		t.Errorf("编辑态 authType 被固化为 %q", app.Cur().AuthType)
	}
}
