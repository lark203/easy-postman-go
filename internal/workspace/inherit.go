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

// ---------------------------------------------------------------------------
// P1：集合级 headers / 前后置脚本继承
//
// 对齐 Java 版 CollectionInheritance.apply 的全部规则（见 easy-postman 源码）：
//   深拷贝 → applyAuthInheritance → mergePreScripts(外层→内层→请求级)
//   → mergePostScripts(请求级→内层→外层) → mergeHeaders(按 key 小写去重)。
// ---------------------------------------------------------------------------

const scriptSeparator = "\n\n"

// ScriptPart 是一段待拼接的脚本；Source 用于生成 "// === 来源 ===" 分段注释。
type ScriptPart struct {
	Source  string
	Content string
}

// MergeScripts 与 Java 版 mergeScripts 一致：过滤空段；单段直接返回原文
// （不加注释）；多段每段前加来源注释，段间用两个换行分隔。
func MergeScripts(parts []ScriptPart) string {
	var valid []ScriptPart
	for _, p := range parts {
		if strings.TrimSpace(p.Content) != "" {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return ""
	}
	if len(valid) == 1 {
		return valid[0].Content
	}
	var b strings.Builder
	for i, p := range valid {
		if strings.TrimSpace(p.Source) != "" {
			b.WriteString("// === ")
			b.WriteString(p.Source)
			b.WriteString(" ===\n\n")
		}
		b.WriteString(p.Content)
		if i < len(valid)-1 {
			b.WriteString(scriptSeparator)
		}
	}
	return b.String()
}

// MergeHeaders 按 Java 版 mergeHeaders 合并公共请求头与请求头：
//   - 没有 group headers 时原样返回请求头副本（Java 版该分支不去重）；
//   - 有 group headers 时按 key 小写去重、保留首次出现位置、后写覆盖先写；
//   - 跳过空 key。Enabled 不在此过滤：禁用行仍占同名坑位，由 httpx.applyHeaders
//     在发送时统一判断，与 Java 版 putHeaderIfValid 行为一致。
func MergeHeaders(group, request []model.KV) []model.KV {
	if len(group) == 0 && len(request) == 0 {
		return nil
	}
	if len(group) == 0 {
		return append([]model.KV(nil), request...)
	}
	if len(request) == 0 {
		return append([]model.KV(nil), group...)
	}
	order := make([]string, 0, len(group)+len(request))
	merged := make(map[string]model.KV, len(group)+len(request))
	put := func(h model.KV) {
		k := strings.TrimSpace(h.Key)
		if k == "" {
			return
		}
		lk := strings.ToLower(k)
		if _, exists := merged[lk]; !exists {
			order = append(order, lk)
		}
		merged[lk] = h
	}
	for _, h := range group {
		put(h)
	}
	for _, h := range request {
		put(h)
	}
	out := make([]model.KV, 0, len(order))
	for _, k := range order {
		out = append(out, merged[k])
	}
	return out
}

func groupLabel(n *model.Node) string {
	if n == nil || strings.TrimSpace(n.Name) == "" {
		return "集合"
	}
	return n.Name
}

// ResolveScripts 按 Java 版顺序解析脚本：前置「外层→内层→请求级」，
// 后置「请求级→内层→外层」（反序）。
func (w *Workspace) ResolveScripts(chain []*model.Node, reqPre, reqPost string) (pre, post string) {
	var preParts []ScriptPart
	for _, n := range chain {
		if n == nil || strings.TrimSpace(n.Prescript) == "" {
			continue
		}
		preParts = append(preParts, ScriptPart{Source: groupLabel(n) + " PreScript", Content: n.Prescript})
	}
	if strings.TrimSpace(reqPre) != "" {
		preParts = append(preParts, ScriptPart{Source: "请求级脚本", Content: reqPre})
	}

	var postParts []ScriptPart
	if strings.TrimSpace(reqPost) != "" {
		postParts = append(postParts, ScriptPart{Source: "请求级脚本", Content: reqPost})
	}
	for i := len(chain) - 1; i >= 0; i-- {
		n := chain[i]
		if n == nil || strings.TrimSpace(n.Postscript) == "" {
			continue
		}
		postParts = append(postParts, ScriptPart{Source: groupLabel(n) + " PostScript", Content: n.Postscript})
	}
	return MergeScripts(preParts), MergeScripts(postParts)
}

// Inheritance 是继承解析结果，供调用方给出「父级未配置」等提示。
type Inheritance struct {
	ChainFound     bool // 请求是否在集合树里
	AuthConfigured bool // authType=Inherit 时，父链是否给出了明确认证
}

// ApplyInheritance 返回应用了父链继承的请求副本，绝不改动编辑态原对象。
//
// 请求不在树里（如历史重放的临时请求）时按无认证发送，且不注入父链内容。
func (w *Workspace) ApplyInheritance(requestID string, r *model.Request) (*model.Request, Inheritance) {
	if r == nil {
		return nil, Inheritance{}
	}
	cp := *r
	chain, found := w.ParentChain(requestID)
	info := Inheritance{ChainFound: found}

	wasInherit := strings.EqualFold(strings.TrimSpace(cp.AuthType), model.AuthTypeInherit)
	if wasInherit {
		cfg, _ := w.ResolveInheritedAuth(requestID)
		info.AuthConfigured = found && cfg != nil
		if cfg == nil {
			cp.AuthType = model.AuthTypeNone
		} else {
			cfg.ApplyTo(&cp)
		}
	}
	if !found {
		// 不注入父链内容，但 headers 也复制一份，避免调用方改副本影响原对象。
		cp.Headers = append([]model.KV(nil), r.Headers...)
		return &cp, info
	}

	var groupHeaders []model.KV
	for _, n := range chain {
		if n == nil {
			continue
		}
		groupHeaders = append(groupHeaders, n.Headers...)
	}
	cp.Headers = MergeHeaders(groupHeaders, r.Headers)
	cp.Prescript, cp.Postscript = w.ResolveScripts(chain, r.Prescript, r.Postscript)
	return &cp, info
}
