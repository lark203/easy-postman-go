package importer

import (
	"testing"

	"easy-postman-go/internal/model"
)

func sampleFPNode() *model.Node {
	return &model.Node{
		Type: "group", ID: "g-1", Name: "集合A",
		Headers: []model.KV{{Enabled: true, Key: "X-A", Value: "1"}},
		Children: []*model.Node{{
			Type: "request", Name: "r1",
			Data: &model.Request{
				ID: "r-1", Name: "r1", Method: "GET", URL: "https://x",
				Headers:  []model.KV{{Enabled: true, Key: "Accept", Value: "application/json"}},
				Response: []byte(`{"status":200}`),
			},
		}},
	}
}

// 同一份集合从不同来源导入时 ID 会不同、响应快照也可能不同，但内容等价。
func TestFingerprintNodeIgnoresIDsAndResponse(t *testing.T) {
	a, b := sampleFPNode(), sampleFPNode()
	b.ID = "g-2"
	b.Children[0].Data.ID = "r-2"
	b.Children[0].Data.Response = []byte(`{"status":500}`)
	if FingerprintNode(a) != FingerprintNode(b) {
		t.Error("ID 与响应快照不应影响内容指纹")
	}
	if FingerprintNode(a) == "" {
		t.Error("指纹不应为空")
	}
}

// 真正的请求内容变化必须改变指纹。
func TestFingerprintNodeDetectsContent(t *testing.T) {
	base := FingerprintNode(sampleFPNode())
	cases := []struct {
		name   string
		mutate func(*model.Node)
	}{
		{"改 URL", func(n *model.Node) { n.Children[0].Data.URL = "https://y" }},
		{"改请求头", func(n *model.Node) { n.Children[0].Data.Headers[0].Value = "text/plain" }},
		{"改集合公共头", func(n *model.Node) { n.Headers[0].Value = "2" }},
		{"改方法", func(n *model.Node) { n.Children[0].Data.Method = "POST" }},
		{"加子请求", func(n *model.Node) {
			n.Children = append(n.Children, &model.Node{Type: "request", Data: &model.Request{
				ID: "r-2", Name: "r2", Method: "GET", URL: "https://z",
			}})
		}},
	}
	for _, tc := range cases {
		n := sampleFPNode()
		tc.mutate(n)
		if FingerprintNode(n) == base {
			t.Errorf("%s 后指纹不应相同", tc.name)
		}
	}
}

func TestFingerprintEnvironment(t *testing.T) {
	a := model.Environment{ID: "e1", Name: "Dev", Variables: []model.KV{
		{Enabled: true, Key: "a", Value: "1"},
		{Enabled: true, Key: "b", Value: "2"},
	}}
	b := model.Environment{ID: "e2", Name: "Dev", Variables: []model.KV{
		{Enabled: true, Key: "b", Value: "2"}, // 顺序不同
		{Enabled: true, Key: "a", Value: "1"},
	}}
	if FingerprintEnvironment(a) != FingerprintEnvironment(b) {
		t.Error("变量顺序与 ID 不应影响环境指纹")
	}

	c := a
	c.Variables = []model.KV{{Enabled: true, Key: "a", Value: "9"}}
	if FingerprintEnvironment(a) == FingerprintEnvironment(c) {
		t.Error("变量值变化应改变指纹")
	}

	d := a
	d.Name = "Prod"
	if FingerprintEnvironment(a) == FingerprintEnvironment(d) {
		t.Error("环境名变化应改变指纹")
	}
}
