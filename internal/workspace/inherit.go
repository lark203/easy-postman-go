package workspace

import (
	"strings"

	"easy-postman-go/internal/model"
)

// AuthConfig 是一份可复制到请求上的认证配置。
//
// 字段与 model.Node / model.Request 的 auth* 一一对应，避免继承时把集合节点的
// 其它属性（脚本、子节点）误带到请求里。
type AuthConfig struct {
	Type     string
	Token    string
	User     string
	Pass     string
	KeyName  string
	KeyValue string
	KeyPlace string
}

// ApplyTo 只覆盖认证字段，不动请求的其它内容。
func (c *AuthConfig) ApplyTo(r *model.Request) {
	if c == nil || r == nil {
		return
	}
	r.AuthType = c.Type
	r.AuthToken = c.Token
	r.AuthUser = c.User
	r.AuthPass = c.Pass
	r.AuthKeyName = c.KeyName
	r.AuthKeyValue = c.KeyValue
	r.AuthKeyPlace = c.KeyPlace
}

// ParentChain 返回请求节点的所有祖先，顺序为「最外层集合 → 最内层文件夹」。
//
// 与 Java 版 CollectionInheritance.apply(item, groupChain) 的 groupChain 顺序一致，
// 内层覆盖外层。找不到请求或 id 为空时返回 false。
func (w *Workspace) ParentChain(requestID string) ([]*model.Node, bool) {
	if requestID == "" {
		return nil, false
	}
	var found []*model.Node
	var walk func(nodes []*model.Node, chain []*model.Node) bool
	walk = func(nodes []*model.Node, chain []*model.Node) bool {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			next := append(append([]*model.Node(nil), chain...), n)
			if n.IsRequest() && n.Data.ID == requestID {
				found = next[:len(next)-1] // 去掉请求节点自身，只留祖先
				return true
			}
			if walk(n.Children, next) {
				return true
			}
		}
		return false
	}
	if !walk(w.Collections, nil) {
		return nil, false
	}
	return found, true
}

// ResolveInheritedAuth 解析「Inherit auth from parent」的祖先认证。
//
// 规则照抄 Java 版 applyAuthInheritance：从最内层往外找，跳过 Inherit / 空，
// 遇到 No Auth 立即短路（父级显式关闭认证，不再往外找 Bearer）。
// 返回值：
//   - found=false：请求不在树里（例如历史重放生成的临时请求）
//   - cfg=nil, found=true：整条父链都没配置明确的认证
func (w *Workspace) ResolveInheritedAuth(requestID string) (*AuthConfig, bool) {
	chain, found := w.ParentChain(requestID)
	if !found {
		return nil, false
	}
	for i := len(chain) - 1; i >= 0; i-- {
		n := chain[i]
		if n == nil {
			continue
		}
		typ := strings.TrimSpace(n.AuthType)
		if typ == "" || strings.EqualFold(typ, model.AuthTypeInherit) {
			continue
		}
		if strings.EqualFold(typ, model.AuthTypeNone) {
			return &AuthConfig{Type: model.AuthTypeNone}, true
		}
		return &AuthConfig{
			Type:     typ,
			Token:    n.AuthToken,
			User:     n.AuthUser,
			Pass:     n.AuthPass,
			KeyName:  n.AuthKeyName,
			KeyValue: n.AuthKeyValue,
			KeyPlace: n.AuthKeyPlace,
		}, true
	}
	return nil, true
}

// CollectionVariables 合并祖先链上的集合变量（T5.3 变量优先级用）。
//
// 内层覆盖外层、只取启用的行，顺序照抄 Java 版 mergeGroupVariables：
// 外层先放，内层后放并覆盖同名 key。
func (w *Workspace) CollectionVariables(requestID string) map[string]string {
	out := make(map[string]string)
	chain, found := w.ParentChain(requestID)
	if !found {
		return out
	}
	for _, n := range chain {
		if n == nil {
			continue
		}
		for _, kv := range n.Variables {
			if kv.Enabled && strings.TrimSpace(kv.Key) != "" {
				out[kv.Key] = kv.Value
			}
		}
	}
	return out
}
