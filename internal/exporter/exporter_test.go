package exporter

import (
	"encoding/json"
	"strings"
	"testing"

	"easy-postman-go/internal/importer"
	"easy-postman-go/internal/model"
)

// sampleTree 覆盖：集合级认证/变量/脚本、嵌套文件夹、继承认证、raw/urlencoded/form-data、
// 禁用行、文件字段、API Key(query)、多行脚本、description。
func sampleTree() *model.Node {
	return &model.Node{
		Type: "group", ID: "g-root", Name: "导出测试集合", Desc: "根描述",
		AuthType: "Bearer Token", AuthToken: "{{token}}",
		Variables:  []model.KV{{Enabled: true, Key: "baseUrl", Value: "https://api.example.com"}},
		Prescript:  "console.log('pre')\nconsole.log('pre2')",
		Postscript: "pm.test('root', function(){})",
		Children: []*model.Node{
			{
				Type: "group", ID: "g-users", Name: "用户", Desc: "用户模块",
				AuthType: "Inherit auth from parent",
				Children: []*model.Node{
					{
						Type: "request", ID: "n-get", Name: "查询用户",
						Data: &model.Request{
							ID: "r-get", Name: "查询用户", Desc: "分页查询", Method: "GET",
							URL: "https://api.example.com/users?page=1&size=20",
							Headers: []model.KV{
								{Enabled: true, Key: "Accept", Value: "application/json", Description: "接受类型"},
								{Enabled: false, Key: "X-Disabled", Value: "v", Description: "已禁用"},
							},
							BodyType: "none", AuthType: "Inherit auth from parent",
						},
					},
					{
						Type: "request", ID: "n-post", Name: "新建用户",
						Data: &model.Request{
							ID: "r-post", Name: "新建用户", Method: "POST",
							URL:      "https://api.example.com/users",
							BodyType: "raw", Body: `{"name":"张三"}`,
							AuthType: "Bearer Token", AuthToken: "T-123",
							Postscript: "pm.test('created', function(){})",
						},
					},
				},
			},
			{
				Type: "request", ID: "n-form", Name: "表单提交",
				Data: &model.Request{
					ID: "r-form", Name: "表单提交", Method: "POST",
					URL:      "https://api.example.com/form",
					BodyType: "x-www-form-urlencoded",
					Urlencoded: []model.KV{
						{Enabled: true, Key: "a", Value: "1", Description: "字段A"},
						{Enabled: false, Key: "b", Value: "2"},
					},
					AuthType: model.AuthTypeAPIKey, AuthKeyName: "X-Api",
					AuthKeyValue: "secret", AuthKeyPlace: model.AuthPlaceQuery,
				},
			},
			{
				Type: "request", ID: "n-upload", Name: "上传文件",
				Data: &model.Request{
					ID: "r-upload", Name: "上传文件", Method: "POST",
					URL:      "https://api.example.com/up",
					BodyType: "form-data",
					FormData: []model.KV{
						{Enabled: true, Key: "name", Value: "wangss", Type: "Text", Description: "姓名"},
						{Enabled: true, Key: "file", Value: "C:/tmp/a.pdf", Type: "File", Description: "附件"},
					},
					AuthType: "No Auth",
				},
			},
		},
	}
}

// 导出成 Postman v2.1 再导回，逐字段必须等价。
func TestCollectionRoundTrip(t *testing.T) {
	want := sampleTree()
	buf, warns, err := Collection(want)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("样本不应产生 warning: %v", warns)
	}
	got, gotWarns, err := importer.ParsePostmanCollection(buf)
	if err != nil {
		t.Fatalf("导出的 JSON 无法被导入: %v\n%s", err, buf)
	}
	if len(gotWarns) != 0 {
		t.Errorf("回读不应产生 warning: %v", gotWarns)
	}
	assertNodeEqual(t, want, got, "root")
}

// 输出必须带 Postman 识别所需的最小结构。
func TestCollectionSchema(t *testing.T) {
	buf, _, err := Collection(sampleTree())
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(buf, &obj); err != nil {
		t.Fatalf("不是合法 JSON: %v", err)
	}
	info, ok := obj["info"].(map[string]any)
	if !ok {
		t.Fatal("缺少 info")
	}
	if info["schema"] != postmanSchema {
		t.Errorf("schema = %v", info["schema"])
	}
	if info["name"] != "导出测试集合" {
		t.Errorf("info.name = %v", info["name"])
	}
	if _, ok := obj["item"].([]any); !ok {
		t.Error("缺少 item 数组")
	}
	if _, ok := obj["auth"].(map[string]any); !ok {
		t.Error("集合级 Bearer 未导出为 auth")
	}
}

// 无法完整导出的 body 模式记 warning；Digest 已支持，必须无损导出/回读。
func TestAuthAndBodyWarnings(t *testing.T) {
	n := &model.Node{Type: "group", Name: "X", AuthType: "No Auth", Children: []*model.Node{
		{Type: "request", Name: "digest", Data: &model.Request{
			Method: "GET", URL: "https://x", BodyType: "graphql", AuthType: model.AuthTypeDigest,
			AuthUser: "u", AuthPass: "p",
		}},
	}}
	buf, warns, err := Collection(n)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 1 {
		t.Errorf("只有 graphql 应记 warning（Digest 已支持），实际 %v", warns)
	}
	if !strings.Contains(string(buf), `"type": "digest"`) {
		t.Errorf("Digest 未导出为 Postman digest auth: %s", buf)
	}
	got, _, err := importer.ParsePostmanCollection(buf)
	if err != nil {
		t.Fatalf("带 warning 的导出仍应可导入: %v\n%s", err, buf)
	}
	if got.Children[0].Data.BodyType != "none" {
		t.Errorf("不支持的 body 应回退为 none，实际 %q", got.Children[0].Data.BodyType)
	}
	if d := got.Children[0].Data; d.AuthType != model.AuthTypeDigest || d.AuthUser != "u" || d.AuthPass != "p" {
		t.Errorf("Digest 认证未无损回读: %+v", d)
	}
}

func TestEnvironmentRoundTrip(t *testing.T) {
	want := model.Environment{
		ID: "env-1", Name: "开发环境", Active: false,
		Variables: []model.KV{
			{Enabled: true, Key: "baseUrl", Value: "http://localhost:48080"},
			{Enabled: false, Key: "token", Value: "t"},
		},
	}
	buf, err := Environment(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := importer.ParsePostmanEnvironment(buf)
	if err != nil {
		t.Fatalf("环境导出无法回读: %v\n%s", err, buf)
	}
	if got.ID != want.ID || got.Name != want.Name {
		t.Errorf("环境基础字段: %+v", got)
	}
	assertKVs(t, "env.variables", want.Variables, got.Variables, false)
}

// 原生格式（Java 版可直接打开）导出后同样能回读。
func TestEasyFormatsRoundTrip(t *testing.T) {
	wantNodes := []*model.Node{sampleTree()}
	buf, err := Collections(wantNodes)
	if err != nil {
		t.Fatal(err)
	}
	gotNodes, _, err := importer.ParseEasyCollections(buf)
	if err != nil {
		t.Fatalf("原生集合导出无法回读: %v", err)
	}
	assertNodeEqual(t, wantNodes[0], gotNodes[0], "root")

	envs := []model.Environment{
		{ID: "e1", Name: "Dev", Active: true, Variables: []model.KV{{Enabled: true, Key: "k", Value: "v"}}},
		{ID: "e2", Name: "Test", Variables: []model.KV{}},
	}
	envBuf, err := Environments(envs)
	if err != nil {
		t.Fatal(err)
	}
	gotEnvs, err := importer.ParseEasyEnvironments(envBuf)
	if err != nil {
		t.Fatalf("原生环境导出无法回读: %v", err)
	}
	if len(gotEnvs) != 2 || gotEnvs[0].Name != "Dev" || !gotEnvs[0].Active {
		t.Errorf("环境回读不对: %+v", gotEnvs)
	}
	if len(gotEnvs[1].Variables) != 0 {
		t.Error("空变量环境应保持空列表")
	}
}

// ---- 逐个字段比较 ----

func assertNodeEqual(t *testing.T, want, got *model.Node, path string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: 节点为 nil", path)
	}
	if got.Type != want.Type || got.Name != want.Name || got.Desc != want.Desc {
		t.Errorf("%s 基础字段: got(type=%q name=%q desc=%q) want(type=%q name=%q desc=%q)",
			path, got.Type, got.Name, got.Desc, want.Type, want.Name, want.Desc)
	}
	if got.AuthType != want.AuthType || got.AuthToken != want.AuthToken ||
		got.AuthUser != want.AuthUser || got.AuthPass != want.AuthPass ||
		got.AuthKeyName != want.AuthKeyName || got.AuthKeyValue != want.AuthKeyValue ||
		got.AuthKeyPlace != want.AuthKeyPlace {
		t.Errorf("%s 认证字段不等价:\n got  %+v\n want %+v", path, authOfNode(got), authOfNode(want))
	}
	if got.Prescript != want.Prescript || got.Postscript != want.Postscript {
		t.Errorf("%s 脚本不等价: got(%q/%q) want(%q/%q)", path,
			got.Prescript, got.Postscript, want.Prescript, want.Postscript)
	}
	assertKVs(t, path+".variables", want.Variables, got.Variables, false)
	if len(got.Children) != len(want.Children) {
		t.Fatalf("%s 子节点数 got=%d want=%d", path, len(got.Children), len(want.Children))
	}
	for i := range want.Children {
		assertNodeEqual(t, want.Children[i], got.Children[i], path+"/"+want.Children[i].Name)
	}
	if want.IsRequest() {
		if !got.IsRequest() {
			t.Fatalf("%s: 回读后不是请求节点", path)
		}
		assertRequestEqual(t, want.Data, got.Data, path)
	}
}

func authOfNode(n *model.Node) model.Node {
	return model.Node{
		AuthType: n.AuthType, AuthToken: n.AuthToken, AuthUser: n.AuthUser, AuthPass: n.AuthPass,
		AuthKeyName: n.AuthKeyName, AuthKeyValue: n.AuthKeyValue, AuthKeyPlace: n.AuthKeyPlace,
	}
}

func assertRequestEqual(t *testing.T, want, got *model.Request, path string) {
	t.Helper()
	if got.Method != want.Method || got.URL != want.URL || got.Desc != want.Desc {
		t.Errorf("%s 请求基础字段: got(%q %q %q) want(%q %q %q)", path,
			got.Method, got.URL, got.Desc, want.Method, want.URL, want.Desc)
	}
	if got.BodyType != want.BodyType || got.Body != want.Body {
		t.Errorf("%s 请求体: got(%q %q) want(%q %q)", path,
			got.BodyType, got.Body, want.BodyType, want.Body)
	}
	if got.AuthType != want.AuthType || got.AuthToken != want.AuthToken ||
		got.AuthUser != want.AuthUser || got.AuthPass != want.AuthPass ||
		got.AuthKeyName != want.AuthKeyName || got.AuthKeyValue != want.AuthKeyValue ||
		got.AuthKeyPlace != want.AuthKeyPlace {
		t.Errorf("%s 请求认证不等价: got %+v want %+v", path, got, want)
	}
	if got.Prescript != want.Prescript || got.Postscript != want.Postscript {
		t.Errorf("%s 请求脚本不等价", path)
	}
	assertKVs(t, path+".headers", want.Headers, got.Headers, false)
	assertKVs(t, path+".urlencoded", want.Urlencoded, got.Urlencoded, false)
	assertKVs(t, path+".formData", want.FormData, got.FormData, true)
}

func assertKVs(t *testing.T, path string, want, got []model.KV, checkType bool) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s 行数 got=%d want=%d", path, len(got), len(want))
		return
	}
	for i := range want {
		if got[i].Enabled != want[i].Enabled || got[i].Key != want[i].Key ||
			got[i].Value != want[i].Value || got[i].Description != want[i].Description {
			t.Errorf("%s[%d] got %+v want %+v", path, i, got[i], want[i])
		}
		if checkType && got[i].Type != want[i].Type {
			t.Errorf("%s[%d].Type got=%q want=%q", path, i, got[i].Type, want[i].Type)
		}
	}
}
