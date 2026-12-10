// Package exporter 把工作区模型导出成外部工具可读的格式。
//
// 与 internal/importer 互为逆操作：这里产出的 Postman v2.1 集合 / 环境，
// 应能被 importer 原样读回；单测用 round-trip 断言这一点。
package exporter

import (
	"encoding/json"
	"errors"
	"strings"

	"easy-postman-go/internal/model"
)

const postmanSchema = "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"

// ---- Postman Collection v2.1 输出结构（只写用得到的字段） ----

type pmCollection struct {
	Info     pmInfo    `json:"info"`
	Item     []pmItem  `json:"item"`
	Variable []pmVar   `json:"variable,omitempty"`
	Event    []pmEvent `json:"event,omitempty"`
	Auth     *pmAuth   `json:"auth,omitempty"`
}

type pmInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Schema      string `json:"schema"`
}

type pmItem struct {
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Item        []pmItem  `json:"item,omitempty"`
	Request     *pmReq    `json:"request,omitempty"`
	Event       []pmEvent `json:"event,omitempty"`
	Auth        *pmAuth   `json:"auth,omitempty"`
}

type pmReq struct {
	Method      string  `json:"method"`
	URL         string  `json:"url"`
	Header      []pmKV  `json:"header,omitempty"`
	Body        *pmBody `json:"body,omitempty"`
	Auth        *pmAuth `json:"auth,omitempty"`
	Description string  `json:"description,omitempty"`
}

type pmBody struct {
	Mode       string `json:"mode"`
	Raw        string `json:"raw,omitempty"`
	URLEncoded []pmKV `json:"urlencoded,omitempty"`
	FormData   []pmKV `json:"formdata,omitempty"`
}

// pmKV 同时用于 header / urlencoded / formdata / auth 的键值列表。
type pmKV struct {
	Key         string `json:"key"`
	Value       string `json:"value,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
	Type        string `json:"type,omitempty"`
	Src         string `json:"src,omitempty"`
	Description string `json:"description,omitempty"`
}

type pmVar struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`
}

type pmEvent struct {
	Listen string   `json:"listen"`
	Script pmScript `json:"script"`
}

type pmScript struct {
	Type string   `json:"type"`
	Exec []string `json:"exec"`
}

type pmAuth struct {
	Type   string `json:"type"`
	Bearer []pmKV `json:"bearer,omitempty"`
	Basic  []pmKV `json:"basic,omitempty"`
	APIKey []pmKV `json:"apikey,omitempty"`
	Digest []pmKV `json:"digest,omitempty"`
}

// Collection 把一个集合节点导出为 Postman v2.1 集合 JSON。
// 返回 warnings 记录无法无损映射的字段（如尚未支持的 Digest 认证）。
func Collection(n *model.Node) ([]byte, []string, error) {
	if n == nil || !n.IsGroup() {
		return nil, nil, errors.New("只能导出集合（group）节点")
	}
	var warns []string
	out := pmCollection{
		Info:  pmInfo{Name: nameOf(n.Name), Description: n.Desc, Schema: postmanSchema},
		Item:  itemsOf(n.Children, &warns),
		Event: eventsOf(n.Prescript, n.Postscript),
	}
	if len(n.Variables) > 0 {
		out.Variable = varsOf(n.Variables)
	}
	out.Auth = authOf(n.AuthType, n.AuthToken, n.AuthUser, n.AuthPass,
		n.AuthKeyName, n.AuthKeyValue, n.AuthKeyPlace, &warns)
	buf, err := json.MarshalIndent(out, "", "    ")
	if err != nil {
		return nil, nil, err
	}
	return append(buf, '\n'), warns, nil
}

// Collections 以 EasyPostman 原生格式导出多个集合（顶层数组，可被 Java 版直接打开）。
func Collections(ns []*model.Node) ([]byte, error) {
	buf, err := json.MarshalIndent(ns, "", "    ")
	if err != nil {
		return nil, err
	}
	return append(buf, '\n'), nil
}

func itemsOf(ns []*model.Node, warns *[]string) []pmItem {
	out := make([]pmItem, 0, len(ns))
	for _, n := range ns {
		if n == nil {
			continue
		}
		if n.IsGroup() {
			it := pmItem{Name: nameOf(n.Name), Description: n.Desc, Item: itemsOf(n.Children, warns)}
			it.Event = eventsOf(n.Prescript, n.Postscript)
			it.Auth = authOf(n.AuthType, n.AuthToken, n.AuthUser, n.AuthPass,
				n.AuthKeyName, n.AuthKeyValue, n.AuthKeyPlace, warns)
			out = append(out, it)
			continue
		}
		if !n.IsRequest() {
			*warns = append(*warns, "跳过空节点："+n.Name)
			continue
		}
		r := n.Data
		it := pmItem{Name: nameOf(n.Name), Description: n.Desc}
		it.Request = &pmReq{
			Method:      methodOf(r.Method),
			URL:         r.URL,
			Header:      kvsOf(r.Headers, false),
			Body:        bodyOf(r, warns),
			Auth:        authOf(r.AuthType, r.AuthToken, r.AuthUser, r.AuthPass,
				r.AuthKeyName, r.AuthKeyValue, r.AuthKeyPlace, warns),
			Description: r.Desc,
		}
		it.Event = eventsOf(r.Prescript, r.Postscript)
		out = append(out, it)
	}
	return out
}

func bodyOf(r *model.Request, warns *[]string) *pmBody {
	switch r.BodyType {
	case "raw":
		return &pmBody{Mode: "raw", Raw: r.Body}
	case "x-www-form-urlencoded":
		return &pmBody{Mode: "urlencoded", URLEncoded: kvsOf(r.Urlencoded, false)}
	case "form-data":
		return &pmBody{Mode: "formdata", FormData: formOf(r.FormData)}
	case "", "none":
		return nil
	default:
		*warns = append(*warns, "请求 "+r.Name+" 的请求体类型 "+r.BodyType+" 无法导出，已按 none 处理")
		return nil
	}
}

// kvsOf 转 header / urlencoded。form=true 时按 Postman formdata 的规则处理文件字段。
func kvsOf(list []model.KV, form bool) []pmKV {
	out := make([]pmKV, 0, len(list))
	for _, kv := range list {
		if kv.Key == "" {
			continue
		}
		item := pmKV{
			Key:         kv.Key,
			Value:       kv.Value,
			Disabled:    !kv.Enabled,
			Description: kv.Description,
		}
		if form {
			if strings.EqualFold(kv.Type, "File") {
				item.Type, item.Src, item.Value = "file", kv.Value, ""
			} else {
				item.Type = "text"
			}
		}
		out = append(out, item)
	}
	return out
}

func formOf(list []model.KV) []pmKV { return kvsOf(list, true) }

func varsOf(list []model.KV) []pmVar {
	out := make([]pmVar, 0, len(list))
	for _, kv := range list {
		if kv.Key == "" {
			continue
		}
		out = append(out, pmVar{Key: kv.Key, Value: kv.Value})
	}
	return out
}

// authOf 把我们的认证字段映射回 Postman。
// 「继承父级」在 Postman 里就是「不写 auth」，所以返回 nil。
func authOf(typ, token, user, pass, keyName, keyValue, keyPlace string, warns *[]string) *pmAuth {
	switch typ {
	case "Bearer Token":
		return &pmAuth{Type: "bearer", Bearer: []pmKV{{Key: "token", Value: token}}}
	case "Basic Auth":
		return &pmAuth{Type: "basic", Basic: []pmKV{
			{Key: "username", Value: user}, {Key: "password", Value: pass},
		}}
	case "API Key":
		in := "header"
		if strings.EqualFold(keyPlace, "Query") {
			in = "query"
		}
		return &pmAuth{Type: "apikey", APIKey: []pmKV{
			{Key: "key", Value: keyName},
			{Key: "value", Value: keyValue},
			{Key: "in", Value: in},
		}}
	case "No Auth":
		return &pmAuth{Type: "noauth"}
	case "Inherit auth from parent", "":
		return nil
	default:
		// Digest 等尚未完整支持的类型：保留结构并提示，避免静默丢失。
		*warns = append(*warns, "认证类型 "+typ+" 无法完整导出（当前发送尚不支持）")
		if strings.Contains(strings.ToLower(typ), "digest") {
			return &pmAuth{Type: "digest", Digest: []pmKV{
				{Key: "username", Value: user}, {Key: "password", Value: pass},
			}}
		}
		return nil
	}
}

func eventsOf(pre, post string) []pmEvent {
	var out []pmEvent
	if strings.TrimSpace(pre) != "" {
		out = append(out, pmEvent{Listen: "prerequest", Script: pmScript{
			Type: "text/javascript", Exec: strings.Split(pre, "\n"),
		}})
	}
	if strings.TrimSpace(post) != "" {
		out = append(out, pmEvent{Listen: "test", Script: pmScript{
			Type: "text/javascript", Exec: strings.Split(post, "\n"),
		}})
	}
	return out
}

func nameOf(s string) string {
	if strings.TrimSpace(s) == "" {
		return "未命名"
	}
	return s
}

func methodOf(s string) string {
	if strings.TrimSpace(s) == "" {
		return "GET"
	}
	return strings.ToUpper(strings.TrimSpace(s))
}
