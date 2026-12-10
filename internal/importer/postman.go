package importer

import (
	"encoding/json"
	"fmt"
	"strings"

	"easy-postman-go/internal/model"
)

// ---- Postman Collection v2.1 结构（只声明用得到的字段） ----

type pmCollection struct {
	Info struct {
		Name string `json:"name"`
	} `json:"info"`
	Item     []pmItem    `json:"item"`
	Variable []pmKV      `json:"variable"`
	Event    []pmEvent   `json:"event"`
	Auth     *pmAuthWrap `json:"auth"`
}

type pmItem struct {
	Name    string      `json:"name"`
	Item    []pmItem    `json:"item"`
	Request *pmRequest  `json:"request"`
	Event   []pmEvent   `json:"event"`
	Auth    *pmAuthWrap `json:"auth"`
}

type pmRequest struct {
	Method string          `json:"method"`
	Header []pmKV          `json:"header"`
	Body   *pmBody         `json:"body"`
	URL    json.RawMessage `json:"url"`
	Auth   *pmAuthWrap     `json:"auth"`
}

type pmKV struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Disabled bool   `json:"disabled"`
	Type     string `json:"type"`
	Src      string `json:"src"`
}

type pmBody struct {
	Mode       string `json:"mode"`
	Raw        string `json:"raw"`
	URLEncoded []pmKV `json:"urlencoded"`
	FormData   []pmKV `json:"formdata"`
}

type pmAuthWrap struct {
	Type   string `json:"type"`
	Bearer []pmKV `json:"bearer"`
	Basic  []pmKV `json:"basic"`
	APIKey []pmKV `json:"apikey"`
}

type pmEvent struct {
	Listen string `json:"listen"`
	Script struct {
		Exec json.RawMessage `json:"exec"`
	} `json:"script"`
}

// ParsePostmanCollection 把 Postman v2.1 集合转成我们的集合节点。
func ParsePostmanCollection(raw []byte) (*model.Node, []string, error) {
	var pc pmCollection
	if err := json.Unmarshal(raw, &pc); err != nil {
		return nil, nil, fmt.Errorf("解析 Postman 集合失败: %w", err)
	}
	if len(pc.Item) == 0 {
		return nil, nil, fmt.Errorf("Postman 集合里没有 item")
	}

	name := strings.TrimSpace(pc.Info.Name)
	if name == "" {
		name = "导入的集合"
	}
	root := &model.Node{Type: "group", Name: name}
	if pc.Variable != nil {
		root.Variables = kvList(pc.Variable)
	}
	applyAuth(&root.AuthType, &root.AuthToken, &root.AuthUser, &root.AuthPass,
		&root.AuthKeyName, &root.AuthKeyValue, &root.AuthKeyPlace, pc.Auth, "No Auth")
	pre, post := scripts(pc.Event)
	root.Prescript, root.Postscript = pre, post

	var warns []string
	for _, it := range pc.Item {
		root.Children = append(root.Children, convertItem(it, &warns))
	}
	seen := map[string]bool{}
	normalizeNode(root, seen, &warns)
	return root, warns, nil
}

// convertItem 递归转换 item（文件夹或请求）。
func convertItem(it pmItem, warns *[]string) *model.Node {
	name := strings.TrimSpace(it.Name)
	if name == "" {
		name = "未命名"
	}
	if it.Request == nil && len(it.Item) > 0 {
		n := &model.Node{Type: "group", Name: name}
		pre, post := scripts(it.Event)
		n.Prescript, n.Postscript = pre, post
		applyAuth(&n.AuthType, &n.AuthToken, &n.AuthUser, &n.AuthPass,
			&n.AuthKeyName, &n.AuthKeyValue, &n.AuthKeyPlace, it.Auth, "Inherit auth from parent")
		for _, c := range it.Item {
			n.Children = append(n.Children, convertItem(c, warns))
		}
		return n
	}

	req := it.Request
	if req == nil {
		// 既不是文件夹也没有 request：按空请求处理，避免整棵树断掉
		*warns = append(*warns, "跳过空 item："+name)
		return &model.Node{Type: "group", Name: name}
	}

	r := &model.Request{
		Name:     name,
		Method:   strings.ToUpper(strings.TrimSpace(req.Method)),
		BodyType: "none",
	}
	if r.Method == "" {
		r.Method = "GET"
	}
	r.URL = postmanURL(req.URL)

	for _, h := range req.Header {
		if h.Key == "" {
			continue
		}
		r.Headers = append(r.Headers, model.KV{Enabled: !h.Disabled, Key: h.Key, Value: h.Value})
	}

	if b := req.Body; b != nil {
		switch b.Mode {
		case "raw":
			r.BodyType = "raw"
			r.Body = b.Raw
		case "urlencoded":
			r.BodyType = "x-www-form-urlencoded"
			for _, f := range b.URLEncoded {
				r.Urlencoded = append(r.Urlencoded, model.KV{Enabled: !f.Disabled, Key: f.Key, Value: f.Value})
			}
		case "formdata":
			r.BodyType = "form-data"
			for _, f := range b.FormData {
				typ := "Text"
				val := f.Value
				if strings.EqualFold(f.Type, "file") {
					typ = "File"
					val = f.Src
				}
				r.FormData = append(r.FormData, model.KV{Enabled: !f.Disabled, Key: f.Key, Value: val, Type: typ})
			}
		case "", "none":
			r.BodyType = "none"
		default:
			*warns = append(*warns, fmt.Sprintf("请求 %s 的请求体类型 %q 暂不支持，已按 none 处理", name, b.Mode))
			r.BodyType = "none"
		}
	}

	applyAuth(&r.AuthType, &r.AuthToken, &r.AuthUser, &r.AuthPass,
		&r.AuthKeyName, &r.AuthKeyValue, &r.AuthKeyPlace, req.Auth, "Inherit auth from parent")
	if req.Auth != nil && strings.EqualFold(req.Auth.Type, "digest") {
		*warns = append(*warns, "请求 "+name+" 使用 Digest 认证：可导入，但当前发送尚不支持")
	}

	pre, post := scripts(it.Event)
	r.Prescript, r.Postscript = pre, post

	return &model.Node{Type: "request", Name: name, Data: r}
}

// postmanURL 兼容 url 为字符串或对象两种写法。
func postmanURL(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj struct {
		Raw   string `json:"raw"`
		Query []pmKV `json:"query"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	if obj.Raw != "" {
		return obj.Raw
	}
	return ""
}

// applyAuth 把 Postman 的 auth 映射到我们的字段。
//
// Postman 的 item 没写 auth 时表示「继承父级」，而不是「无认证」；集合根节点
// 才用 No Auth。fallback 由调用方按层级传入，避免集合级 Bearer 被子请求覆盖掉。
func applyAuth(typ, token, user, pass, keyName, keyValue, keyPlace *string, a *pmAuthWrap, fallback string) {
	if a == nil {
		*typ = fallback
		return
	}
	switch strings.ToLower(a.Type) {
	case "bearer":
		*typ, *token = "Bearer Token", firstValue(a.Bearer)
	case "basic":
		*typ, *user, *pass = "Basic Auth", valueOf(a.Basic, "username"), valueOf(a.Basic, "password")
	case "apikey":
		*typ = "API Key"
		*keyName = valueOf(a.APIKey, "key")
		*keyValue = valueOf(a.APIKey, "value")
		in := strings.ToLower(valueOf(a.APIKey, "in"))
		if in == "query" {
			*keyPlace = "Query"
		} else {
			*keyPlace = "Header"
		}
	case "noauth", "":
		*typ = "No Auth"
	case "inherit":
		*typ = "Inherit auth from parent"
	default:
		*typ = "No Auth"
	}
}

func valueOf(list []pmKV, key string) string {
	for _, kv := range list {
		if strings.EqualFold(kv.Key, key) {
			return kv.Value
		}
	}
	return ""
}

func firstValue(list []pmKV) string {
	if len(list) == 0 {
		return ""
	}
	for _, kv := range list {
		if strings.EqualFold(kv.Key, "token") && kv.Value != "" {
			return kv.Value
		}
	}
	return list[0].Value
}

// scripts 把 event 的脚本数组拼成文本。
func scripts(events []pmEvent) (pre, post string) {
	for _, e := range events {
		code := eventCode(e)
		if code == "" {
			continue
		}
		switch e.Listen {
		case "prerequest":
			pre = joinCode(pre, code)
		case "test":
			post = joinCode(post, code)
		}
	}
	return pre, post
}

func eventCode(e pmEvent) string {
	if len(e.Script.Exec) == 0 {
		return ""
	}
	var one string
	if json.Unmarshal(e.Script.Exec, &one) == nil {
		return one
	}
	var lines []string
	if json.Unmarshal(e.Script.Exec, &lines) == nil {
		return strings.Join(lines, "\n")
	}
	return ""
}

func joinCode(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "\n" + b
}

func kvList(list []pmKV) []model.KV {
	out := make([]model.KV, 0, len(list))
	for _, kv := range list {
		if kv.Key == "" {
			continue
		}
		out = append(out, model.KV{Enabled: true, Key: kv.Key, Value: kv.Value})
	}
	return out
}
