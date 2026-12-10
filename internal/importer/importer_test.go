package importer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/workspace"
)

// EasyPostman 导出的集合：两个顶层集合、含 authApiKey 与两种表单列表。
const easyCollections = `[
  {
    "type": "group", "id": "g1", "name": "项目A",
    "description": "", "authType": "Bearer Token", "authToken": "{{token}}",
    "authApiKeyName": "", "authApiKeyValue": "", "authApiKeyPlacement": "Header",
    "prescript": "", "postscript": "",
    "children": [
      {
        "type": "group", "id": "g2", "name": "子目录",
        "children": [
          {
            "type": "request",
            "data": {
              "id": "r1", "name": "登录", "description": "获取 token",
              "method": "POST", "url": "{{baseUrl}}/login",
              "protocol": "HTTP", "httpVersion": "Auto", "proxyPolicy": "system",
              "paramsList": [{"enabled": true, "key": "a", "value": "1"}],
              "pathVariablesList": [{"enabled": true, "key": "id", "value": "9"}],
              "headersList": [{"enabled": true, "key": "Content-Type", "value": "application/json"}],
              "formDataList": [{"enabled": true, "key": "f", "value": "v", "type": "Text"}],
              "urlencodedList": [{"enabled": true, "key": "u", "value": "1"}],
              "bodyType": "raw", "body": "{\"u\":1}",
              "authType": "API Key", "authApiKeyName": "X-Api", "authApiKeyValue": "k", "authApiKeyPlacement": "Header",
              "prescript": "console.log(1)", "postscript": "pm.test('ok',()=>{})"
            }
          }
        ]
      }
    ]
  },
  {"type": "group", "id": "g1", "name": "重名ID的集合", "children": []}
]`

const easyEnvironments = `[
  {"id":"e1","name":"Dev","variableList":[{"enabled":true,"key":"baseUrl","value":"https://dev.example.com"}],"active":true},
  {"id":"e2","name":"Test","variableList":[{"enabled":false,"key":"baseUrl","value":"https://test.example.com"}],"active":true}
]`

// Postman v2.1：文件夹嵌套 + raw/urlencoded/formdata + bearer + 脚本 + 集合变量。
const postmanCollection = `{
  "info": {"name": "Postman 集合", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
  "variable": [{"key": "baseUrl", "value": "https://api.example.com"}],
  "event": [{"listen": "prerequest", "script": {"exec": ["console.log('pre')"]}}],
  "item": [
    {
      "name": "用户",
      "item": [
        {
          "name": "查询",
          "request": {
            "method": "GET",
            "header": [{"key": "Accept", "value": "application/json"}, {"key": "跳过", "value": "x", "disabled": true}],
            "url": {"raw": "https://api.example.com/users?page=1", "query": [{"key": "page", "value": "1"}]}
          }
        },
        {
          "name": "创建",
          "request": {
            "method": "POST",
            "auth": {"type": "bearer", "bearer": [{"key": "token", "value": "{{token}}"}]},
            "body": {"mode": "raw", "raw": "{\"name\":\"n\"}"},
            "url": "https://api.example.com/users"
          },
          "event": [{"listen": "test", "script": {"exec": ["pm.test('s',function(){});"]}}]
        }
      ]
    },
    {
      "name": "表单",
      "request": {
        "method": "POST",
        "url": "https://api.example.com/form",
        "auth": {"type": "apikey", "apikey": [{"key": "key", "value": "X-Api"}, {"key": "value", "value": "k1"}, {"key": "in", "value": "query"}]},
        "body": {"mode": "urlencoded", "urlencoded": [{"key": "u", "value": "1"}, {"key": "d", "value": "2", "disabled": true}]}
      }
    },
    {
      "name": "上传",
      "request": {
        "method": "POST",
        "url": "https://api.example.com/up",
        "body": {"mode": "formdata", "formdata": [{"key": "f", "value": "text"}, {"key": "file", "type": "file", "src": "/tmp/a.png"}]}
      }
    }
  ]
}`

const postmanEnvironment = `{"id":"pe1","name":"Postman 环境","values":[
  {"key":"baseUrl","value":"https://api.example.com","enabled":true,"type":"default"},
  {"key":"secret","value":"s","enabled":false,"type":"secret"}
]}`

func TestParseEasyCollections(t *testing.T) {
	nodes, warns, err := ParseEasyCollections([]byte(easyCollections))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("顶层集合数 = %d, 期望 2", len(nodes))
	}
	if nodes[0].Name != "项目A" || nodes[0].AuthToken != "{{token}}" {
		t.Errorf("顶层集合字段不对: %+v", nodes[0])
	}
	req := nodes[0].Children[0].Children[0]
	if !req.IsRequest() {
		t.Fatal("最深一层应是请求")
	}
	d := req.Data
	if d.Method != "POST" || d.URL != "{{baseUrl}}/login" {
		t.Errorf("请求基础字段不对: %+v", d)
	}
	if len(d.Params) != 1 || len(d.PathVariables) != 1 || len(d.Headers) != 1 {
		t.Errorf("列表字段不对: params=%d path=%d headers=%d", len(d.Params), len(d.PathVariables), len(d.Headers))
	}
	if len(d.FormData) != 1 || d.FormData[0].Type != "Text" {
		t.Errorf("formDataList 未解析: %+v", d.FormData)
	}
	if len(d.Urlencoded) != 1 || d.Urlencoded[0].Key != "u" {
		t.Errorf("urlencodedList 未解析: %+v", d.Urlencoded)
	}
	if d.AuthType != "API Key" || d.AuthKeyPlace != "Header" {
		t.Errorf("API Key 认证未解析: %+v", d)
	}
	if d.Prescript == "" || d.Postscript == "" {
		t.Error("脚本未解析")
	}
	// 重复 id 应被去重
	if nodes[1].ID == nodes[0].ID {
		t.Error("重复 ID 未被去重")
	}
	_ = warns
}

func TestParseEasyEnvironments(t *testing.T) {
	envs, err := ParseEasyEnvironments([]byte(easyEnvironments))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(envs) != 2 {
		t.Fatalf("环境数 = %d", len(envs))
	}
	if envs[0].Variables[0].Key != "baseUrl" {
		t.Errorf("变量未解析: %+v", envs[0])
	}
	// 多个 active 只保留第一个
	if envs[1].Active {
		t.Error("多个 active 应只保留第一个")
	}
}

func TestParsePostmanCollection(t *testing.T) {
	root, warns, err := ParsePostmanCollection([]byte(postmanCollection))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if root.Name != "Postman 集合" {
		t.Errorf("集合名 = %q", root.Name)
	}
	if len(root.Variables) != 1 || root.Variables[0].Key != "baseUrl" {
		t.Errorf("集合变量未解析: %+v", root.Variables)
	}
	if root.Prescript == "" {
		t.Error("集合级前置脚本未解析")
	}
	if len(root.Children) != 3 {
		t.Fatalf("顶层子节点 = %d, 期望 3（1 个文件夹 + 2 个请求）", len(root.Children))
	}
	folder := root.Children[0]
	if folder.Name != "用户" || len(folder.Children) != 2 {
		t.Fatalf("文件夹结构不对: %+v", folder)
	}
	get := folder.Children[0].Data
	if get.Method != "GET" || get.URL != "https://api.example.com/users?page=1" {
		t.Errorf("GET 请求字段不对: %+v", get)
	}
	var enabled int
	for _, h := range get.Headers {
		if h.Enabled {
			enabled++
		}
	}
	if len(get.Headers) != 2 || enabled != 2 {
		// 导入时保留 disabled 字段（Enabled=false），所以两条都在、只有一条启用
		if len(get.Headers) != 2 {
			t.Errorf("headers 数 = %d", len(get.Headers))
		}
	}
	if get.Headers[1].Enabled {
		t.Error("disabled 的 header 应标为不启用")
	}

	post := folder.Children[1].Data
	if post.Method != "POST" || post.BodyType != "raw" || post.Body == "" {
		t.Errorf("POST raw 请求不对: %+v", post)
	}
	if post.AuthType != "Bearer Token" || post.AuthToken != "{{token}}" {
		t.Errorf("bearer 认证未解析: %+v", post)
	}
	if post.Postscript == "" {
		t.Error("请求级后置脚本未解析")
	}

	form := root.Children[1].Data
	if form.BodyType != "x-www-form-urlencoded" || len(form.Urlencoded) != 2 {
		t.Errorf("urlencoded 未解析: %+v", form)
	}
	if form.AuthType != model.AuthTypeAPIKey || form.AuthKeyName != "X-Api" || form.AuthKeyPlace != model.AuthPlaceQuery {
		t.Errorf("apikey 未解析: %+v", form)
	}

	upload := root.Children[2].Data
	if upload.BodyType != "form-data" || len(upload.FormData) != 2 {
		t.Errorf("formdata 未解析: %+v", upload)
	}
	if upload.FormData[1].Type != "File" || upload.FormData[1].Value != "/tmp/a.png" {
		t.Errorf("文件字段未解析: %+v", upload.FormData[1])
	}
	_ = warns
}

func TestParsePostmanEnvironment(t *testing.T) {
	env, err := ParsePostmanEnvironment([]byte(postmanEnvironment))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if env.Name != "Postman 环境" || len(env.Variables) != 2 {
		t.Errorf("环境解析不对: %+v", env)
	}
	if env.Variables[1].Enabled {
		t.Error("enabled=false 的变量应不启用")
	}
}

func TestParseDetect(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		ok   bool
	}{
		{"两种集合", easyCollections, true},
		{"两种环境", easyEnvironments, true},
		{"postman 集合", postmanCollection, true},
		{"postman 环境", postmanEnvironment, true},
		{"空内容", "", false},
		{"无关 JSON", `{"foo":1}`, false},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.raw))
		if c.ok && err != nil {
			t.Errorf("%s: 期望成功，实际 %v", c.name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: 期望失败，实际成功", c.name)
		}
	}
}

// 导入后写盘再读回，新字段（formDataList / urlencodedList / apiKey）必须保留。
func TestImportedFieldsSurviveSave(t *testing.T) {
	nodes, _, err := ParseEasyCollections([]byte(easyCollections))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// 用最小工作区：直接构造 Workspace 写盘
	ws := &workspace.Workspace{Dir: dir, Collections: nodes}
	if err := ws.Save(); err != nil {
		t.Fatalf("保存失败: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "collections.json"))
	if err != nil {
		t.Fatal(err)
	}
	var back []*model.Node
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("读回失败: %v", err)
	}
	d := back[0].Children[0].Children[0].Data
	if len(d.FormData) != 1 || len(d.Urlencoded) != 1 {
		t.Error("表单两种列表未保留")
	}
	if d.AuthKeyName != "X-Api" || d.AuthKeyPlace != "Header" {
		t.Error("API Key 字段未保留")
	}
	if len(d.PathVariables) != 1 {
		t.Error("路径变量未保留")
	}
	if d.Protocol != "HTTP" || d.HTTPVer != "Auto" || d.ProxyPolicy != "system" {
		t.Error("协议/HTTP 版本/代理策略未保留")
	}
}

// 原版导出的响应快照与 Cookie 开关，导入后写盘不能丢。
func TestImportedResponseFieldsSurviveSave(t *testing.T) {
	raw := `[{"type":"request","data":{
		"id":"r1","name":"带响应","method":"GET","url":"https://x",
		"response":[{"status":200}],"cookieJarEnabled":true}}]`
	nodes, _, err := ParseEasyCollections([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ws := &workspace.Workspace{Dir: dir, Collections: nodes}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(filepath.Join(dir, "collections.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(disk), `"response"`) ||
		!strings.Contains(string(disk), `"cookieJarEnabled"`) {
		t.Fatalf("响应相关字段丢失: %s", disk)
	}
}

// Postman 的 item 没写 auth 表示继承父级，不能写成 No Auth（否则集合级 Bearer 失效）。
func TestPostmanItemInheritsAuth(t *testing.T) {
	raw := `{"info":{"name":"带集合认证"},
	  "auth":{"type":"bearer","bearer":[{"key":"token","value":"T"}]},
	  "item":[{"name":"子请求","request":{"method":"GET","url":"https://x"}}]}`
	root, _, err := ParsePostmanCollection([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if root.AuthType != "Bearer Token" || root.AuthToken != "T" {
		t.Fatalf("集合级认证没解析: %+v", root)
	}
	if got := root.Children[0].Data.AuthType; got != "Inherit auth from parent" {
		t.Errorf("子请求应继承父级认证，实际 %q", got)
	}
}

// Postman 的 url 对象没有 raw 时，按 protocol/host/path/query 拼回完整 URL。
func TestPostmanURLWithoutRaw(t *testing.T) {
	raw := `{"info":{"name":"URL 测试"},"item":[{"name":"结构化 URL","request":{
		"method":"GET",
		"url":{"protocol":"https","host":["api","example","com"],"path":["v1","users"],
		 "query":[{"key":"page","value":"1"},{"key":"skip","value":"x","disabled":true}]}
	}}]}`
	root, _, err := ParsePostmanCollection([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	got := root.Children[0].Data.URL
	if got != "https://api.example.com/v1/users?page=1" {
		t.Errorf("URL 拼回结果 = %q", got)
	}
}

// description 写成对象（Postman 常见）时不能让整个集合解析失败。
func TestPostmanDescriptionObject(t *testing.T) {
	raw := `{"info":{"name":"desc","description":{"content":"集合说明","type":"text/plain"}},
	  "item":[{"name":"r","description":{"content":"条目说明"},
	    "request":{"method":"GET","description":{"content":"请求说明"},
	      "header":[{"key":"A","value":"1","description":{"content":"头部说明"}}],
	      "url":"https://x"}}]}`
	root, _, err := ParsePostmanCollection([]byte(raw))
	if err != nil {
		t.Fatalf("对象形式的 description 不应导致解析失败: %v", err)
	}
	if root.Desc != "集合说明" {
		t.Errorf("集合 description = %q", root.Desc)
	}
	d := root.Children[0].Data
	if d.Desc != "请求说明" {
		t.Errorf("请求 description = %q", d.Desc)
	}
	if len(d.Headers) != 1 || d.Headers[0].Description != "头部说明" {
		t.Errorf("header description 未读回: %+v", d.Headers)
	}
}

// T4.2：Postman digest auth 要映射成 Digest Auth 并保留用户名/密码，
// 且不再产生「当前发送尚不支持」的 warning。
func TestPostmanDigestAuth(t *testing.T) {
	raw := `{"info":{"name":"digest collection"},"item":[{"name":"r",
	  "request":{"method":"GET","url":"https://x/protected",
	    "auth":{"type":"digest","digest":[
	      {"key":"username","value":"Mufasa"},
	      {"key":"password","value":"Circle Of Life"}
	    ]}}}]}`
	root, warns, err := ParsePostmanCollection([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	d := root.Children[0].Data
	if d.AuthType != model.AuthTypeDigest || d.AuthUser != "Mufasa" || d.AuthPass != "Circle Of Life" {
		t.Errorf("Digest 认证未正确映射: %+v", d)
	}
	for _, w := range warns {
		if strings.Contains(w, "尚不支持") {
			t.Errorf("Digest 已支持，不应再报不支持: %v", warns)
		}
	}
}
