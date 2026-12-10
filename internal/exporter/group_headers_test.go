package exporter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"easy-postman-go/internal/importer"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// 根集合 + 内层文件夹都带公共请求头，子请求有同名（大小写不同）覆盖。
func groupHeadersTree() *model.Node {
	return &model.Node{
		Type: "group", ID: "g-root", Name: "根集合",
		Headers: []model.KV{
			{Enabled: true, Key: "X-Root", Value: "root", Description: "根的公共头"},
			{Enabled: true, Key: "X-Shared", Value: "from-root"},
		},
		Children: []*model.Node{{
			Type: "group", ID: "g-inner", Name: "内层文件夹",
			Headers: []model.KV{{Enabled: true, Key: "X-Inner", Value: "inner"}},
			Children: []*model.Node{{
				Type: "request", Name: "带覆盖的请求",
				Data: &model.Request{
					ID: "r1", Name: "带覆盖的请求", Method: "GET", URL: "https://x",
					Headers: []model.KV{
						{Enabled: true, Key: "x-shared", Value: "from-request"},
						{Enabled: true, Key: "X-Req", Value: "req"},
					},
				},
			}},
		}},
	}
}

func kvValue(list []model.KV, key string) (string, int, bool) {
	val, n := "", 0
	for _, kv := range list {
		if strings.EqualFold(kv.Key, key) {
			val, n = kv.Value, n+1
		}
	}
	return val, n, n > 0
}

// EasyPostman 原生格式：group headers 必须在「导出→导入→写盘→重开→再保存」全链路保真。
func TestCollectionsRoundTripKeepsGroupHeaders(t *testing.T) {
	buf, err := Collections([]*model.Node{groupHeadersTree()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(buf), `"headers"`) {
		t.Fatalf("原生格式应写出 group headers 字段:\n%s", buf)
	}
	nodes, warns, err := importer.ParseEasyCollections(buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("正常导入不应有 warning: %v", warns)
	}
	if len(nodes[0].Headers) != 2 || len(nodes[0].Children[0].Headers) != 1 {
		t.Fatalf("导入后 group headers 丢失: root=%+v inner=%+v",
			nodes[0].Headers, nodes[0].Children[0].Headers)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "collections.json"), buf, 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟 GUI 保存后再重启读取：公共头不能被写回逻辑抹掉。
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}
	ws2, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	root, inner := ws2.Collections[0], ws2.Collections[0].Children[0]
	if len(root.Headers) != 2 || root.Headers[0].Description != "根的公共头" {
		t.Errorf("保存后根集合公共头丢失/描述丢失: %+v", root.Headers)
	}
	if len(inner.Headers) != 1 || inner.Headers[0].Key != "X-Inner" {
		t.Errorf("保存后内层文件夹公共头丢失: %+v", inner.Headers)
	}
	if v, _, ok := kvValue(ws2.Collections[0].Children[0].Children[0].Data.Headers, "X-Shared"); !ok || v != "from-request" {
		t.Errorf("请求级 headers 不应被公共头覆盖: %q ok=%v", v, ok)
	}
}

// Postman v2.1 无文件夹级 header 字段：按继承语义下推合并到每个子请求，并给 warning。
func TestPostmanExportPushesGroupHeaders(t *testing.T) {
	buf, warns, err := Collection(groupHeadersTree())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(warns, "\n"), "公共请求头") {
		t.Errorf("跨格式导出应给出 warning: %v", warns)
	}
	node, _, err := importer.ParsePostmanCollection(buf)
	if err != nil {
		t.Fatalf("导出的 Postman 集合应能读回: %v", err)
	}
	if len(node.Children) != 1 || len(node.Children[0].Children) != 1 {
		t.Fatalf("Postman 结构异常: %+v", node)
	}
	got := node.Children[0].Children[0].Data.Headers
	for _, tc := range []struct{ key, want string }{
		{"X-Root", "root"}, {"X-Inner", "inner"}, {"X-Req", "req"},
	} {
		if v, _, ok := kvValue(got, tc.key); !ok || v != tc.want {
			t.Errorf("下推后缺少 %s=%s，实际 %+v", tc.key, tc.want, got)
		}
	}
	if v, n, ok := kvValue(got, "X-Shared"); !ok || v != "from-request" || n != 1 {
		t.Errorf("请求级同名应覆盖且只保留一行: value=%q count=%d all=%+v", v, n, got)
	}
}

// 没有 group headers 时导出结果必须与旧行为完全一致（不引入额外头 / warning）。
func TestPostmanExportNoGroupHeadersUnchanged(t *testing.T) {
	root := &model.Node{
		Type: "group", ID: "g", Name: "普通集合",
		Children: []*model.Node{{Type: "request", Data: &model.Request{
			ID: "r", Name: "r", Method: "GET", URL: "https://x",
			Headers: []model.KV{{Enabled: true, Key: "A", Value: "1"}},
		}}},
	}
	_, warns, err := Collection(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("无公共头时不应有 warning: %v", warns)
	}
}
