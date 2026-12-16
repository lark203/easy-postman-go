// Package model 定义与 EasyPostman 工作区 JSON 1:1 对应的领域模型。
//
// 兼容性是重写的第一原则：collections.json / environments.json 的结构、
// 字段名、嵌套方式全部照抄 Java 版（见 easy-postman/docs/WORKSPACE_FILES_zh.md），
// 这样用户已有的工作区无需迁移即可打开。
package model

import "encoding/json"

// KV 是 headersList / paramsList / variables / variableList 的通用元素。
//
// description 是原版的固定字段（空值也写 ""），不能省略；type 只在 form-data
// 行里出现，用 omitempty 正好对齐原版。
type KV struct {
	Enabled     bool   `json:"enabled"`
	Key         string `json:"key"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Type        string `json:"type,omitempty"`
}

// Node 是 collections.json 的节点：group（集合/文件夹）或 request（请求）。
type Node struct {
	Type         string `json:"type"`
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Desc         string `json:"description,omitempty"`
	AuthType     string `json:"authType,omitempty"`
	AuthToken    string `json:"authToken,omitempty"`
	AuthUser     string `json:"authUsername,omitempty"`
	AuthPass     string `json:"authPassword,omitempty"`
	AuthKeyName  string `json:"authApiKeyName,omitempty"`
	AuthKeyValue string `json:"authApiKeyValue,omitempty"`
	AuthKeyPlace string `json:"authApiKeyPlacement,omitempty"`
	Prescript    string `json:"prescript,omitempty"`
	Postscript   string `json:"postscript,omitempty"`
	Variables    []KV   `json:"variables,omitempty"`
	// Headers 是 group 的公共请求头（Java 版 WORKSPACE_FILES_zh.md 明确「子请求继承」）。
	// 元素格式与 headersList 相同；用 omitempty 是因为原版该字段可选，
	// 空数组省略后语义等价（无公共头），不会破坏 1:1 读取。
	Headers  []KV     `json:"headers,omitempty"`
	Children []*Node  `json:"children,omitempty"`
	Data     *Request `json:"data,omitempty"`
}

// IsGroup 判断是否为集合/文件夹节点。
func (n *Node) IsGroup() bool { return n.Type == "group" }

// IsRequest 判断是否为请求节点。
func (n *Node) IsRequest() bool { return n.Type == "request" && n.Data != nil }

// Request 是请求节点的 data 部分。
//
// 字段名严格照抄 Java 的 HttpRequestItem：表格分别是 paramsList / headersList /
// pathVariablesList / formDataList / urlencodedList（注意 form-data 与 urlencoded
// 是两个独立列表，不是同一个 Form）。
type Request struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Desc        string `json:"description,omitempty"`
	Method      string `json:"method"`
	URL         string `json:"url"`
	Protocol    string `json:"protocol,omitempty"`
	HTTPVer     string `json:"httpVersion,omitempty"`
	ProxyPolicy string `json:"proxyPolicy,omitempty"`
	// RequestOptions 为 nil 表示跟随全局请求设置；非 nil 时使用请求自己的重定向 / TLS / 超时 / 代理。
	RequestOptions *RequestOptions `json:"requestOptions,omitempty"`
	// Crypto 为可选的请求体加密 / 响应体解密配置；nil 表示不启用。
	Crypto *CryptoConfig `json:"crypto,omitempty"`

	// 这五个列表是原版固定字段，即使为空也要写出 []（Java 版会直接遍历，
	// 写成 null 会 NPE），因此不能加 omitempty，写盘前由 NormalizeForSave 保证非 nil。
	Params        []KV `json:"paramsList"`
	PathVariables []KV `json:"pathVariablesList"`
	Headers       []KV `json:"headersList"`
	FormData      []KV `json:"formDataList"`
	Urlencoded    []KV `json:"urlencodedList"`

	BodyType string `json:"bodyType,omitempty"`
	Body     string `json:"body,omitempty"`
	// BodyLang 是 raw 请求体的语言（JSON / Text / XML / HTML），决定高亮与 Content-Type。
	BodyLang string `json:"bodyLang,omitempty"`

	AuthType     string `json:"authType,omitempty"`
	AuthToken    string `json:"authToken,omitempty"`
	AuthUser     string `json:"authUsername,omitempty"`
	AuthPass     string `json:"authPassword,omitempty"`
	AuthKeyName  string `json:"authApiKeyName,omitempty"`
	AuthKeyValue string `json:"authApiKeyValue,omitempty"`
	AuthKeyPlace string `json:"authApiKeyPlacement,omitempty"`

	Prescript  string `json:"prescript,omitempty"`
	Postscript string `json:"postscript,omitempty"`

	// 原版还会保存最近一次响应与「启用 Cookie」开关；用 RawMessage / 指针
	// 原样携带，避免导入或编辑后写盘把这些数据丢掉。
	Response         json.RawMessage `json:"response,omitempty"`
	CookieJarEnabled *bool           `json:"cookieJarEnabled,omitempty"`
}

// Environment 是 environments.json 的一项；active 为 true 的是当前环境（最多一个）。
type Environment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	Variables []KV   `json:"variableList"`
}

// NormalizeForSave 在写盘前把 nil 列表换成空数组。
//
// 这些列表字段没有 omitempty，nil 会被 encoding/json 写成 null；而 Java 版
// 反序列化后会直接 for-each，null 会抛 NPE。统一成 [] 才能与原版 1:1。
func NormalizeForSave(nodes []*Node, envs []Environment) {
	var walk func([]*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n == nil {
				continue
			}
			if r := n.Data; r != nil {
				if r.Params == nil {
					r.Params = []KV{}
				}
				if r.PathVariables == nil {
					r.PathVariables = []KV{}
				}
				if r.Headers == nil {
					r.Headers = []KV{}
				}
				if r.FormData == nil {
					r.FormData = []KV{}
				}
				if r.Urlencoded == nil {
					r.Urlencoded = []KV{}
				}
			}
			walk(n.Children)
		}
	}
	walk(nodes)
	for i := range envs {
		if envs[i].Variables == nil {
			envs[i].Variables = []KV{}
		}
	}
}
