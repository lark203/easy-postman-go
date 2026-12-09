// Package model 定义与 EasyPostman 工作区 JSON 1:1 对应的领域模型。
//
// 兼容性是重写的第一原则：collections.json / environments.json 的结构、
// 字段名、嵌套方式全部照抄 Java 版（见 easy-postman/docs/WORKSPACE_FILES_zh.md），
// 这样用户已有的工作区无需迁移即可打开。
package model

// KV 是 headersList / paramsList / variables / variableList 的通用元素。
type KV struct {
	Enabled     bool   `json:"enabled"`
	Key         string `json:"key"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
}

// Node 是 collections.json 的节点：group（集合/文件夹）或 request（请求）。
type Node struct {
	Type       string   `json:"type"`
	ID         string   `json:"id,omitempty"`
	Name       string   `json:"name,omitempty"`
	Desc       string   `json:"description,omitempty"`
	AuthType   string   `json:"authType,omitempty"`
	Prescript  string   `json:"prescript,omitempty"`
	Postscript string   `json:"postscript,omitempty"`
	Variables  []KV     `json:"variables,omitempty"`
	Children   []*Node  `json:"children,omitempty"`
	Data       *Request `json:"data,omitempty"`
}

// IsGroup 判断是否为集合/文件夹节点。
func (n *Node) IsGroup() bool { return n.Type == "group" }

// IsRequest 判断是否为请求节点。
func (n *Node) IsRequest() bool { return n.Type == "request" && n.Data != nil }

// Request 是请求节点的 data 部分。
type Request struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Desc       string `json:"description,omitempty"`
	Method     string `json:"method"`
	URL        string `json:"url"`
	Headers    []KV   `json:"headersList,omitempty"`
	Params     []KV   `json:"paramsList,omitempty"`
	Form       []KV   `json:"formList,omitempty"`
	BodyType   string `json:"bodyType,omitempty"`
	Body       string `json:"body,omitempty"`
	AuthType   string `json:"authType,omitempty"`
	AuthToken  string `json:"authToken,omitempty"`
	AuthUser   string `json:"authUsername,omitempty"`
	AuthPass   string `json:"authPassword,omitempty"`
	Prescript  string `json:"prescript,omitempty"`
	Postscript string `json:"postscript,omitempty"`
}

// Environment 是 environments.json 的一项；active 为 true 的是当前环境（最多一个）。
type Environment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	Variables []KV   `json:"variableList"`
}
