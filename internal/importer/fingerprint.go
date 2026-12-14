// 内容指纹：用于跨来源判断「是否同一份集合 / 环境」。
//
// 判重必须忽略两类不稳定字段：
//   - ID：Postman v2.1 导入时每个集合/请求都会生成新的 UUID；
//   - response：本地发送后写入的响应快照，同一份集合发过请求就会变。
// 其余字段（名称、方法、URL、headers、body、脚本、变量…）都参与指纹。
package importer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"easy-postman-go/internal/model"
)

// FingerprintNode 返回集合节点的内容指纹（sha256 十六进制）。
// 空节点返回空串，调用方应据此跳过判重。
func FingerprintNode(n *model.Node) string {
	if n == nil {
		return ""
	}
	buf, err := json.Marshal(nodeForFingerprint(n))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}

// nodeForFingerprint 复制一份去掉 ID / 响应快照的节点，供稳定序列化。
func nodeForFingerprint(n *model.Node) *model.Node {
	if n == nil {
		return nil
	}
	cp := *n
	cp.ID = ""
	cp.Variables = append([]model.KV(nil), n.Variables...)
	cp.Headers = append([]model.KV(nil), n.Headers...)
	cp.Children = make([]*model.Node, 0, len(n.Children))
	for _, c := range n.Children {
		cp.Children = append(cp.Children, nodeForFingerprint(c))
	}
	if n.Data != nil {
		d := *n.Data
		d.ID = ""
		d.Response = nil // 响应快照是本地运行产物，不参与内容判重
		d.Params = append([]model.KV(nil), n.Data.Params...)
		d.PathVariables = append([]model.KV(nil), n.Data.PathVariables...)
		d.Headers = append([]model.KV(nil), n.Data.Headers...)
		d.FormData = append([]model.KV(nil), n.Data.FormData...)
		d.Urlencoded = append([]model.KV(nil), n.Data.Urlencoded...)
		cp.Data = &d
	}
	return &cp
}

type envVarForFingerprint struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
}

// FingerprintEnvironment 返回环境的内容指纹：名称 + 按 key 排序后的变量。
// ID 与 Active 是本地状态，不参与判重。
func FingerprintEnvironment(e model.Environment) string {
	vars := make([]envVarForFingerprint, 0, len(e.Variables))
	for _, v := range e.Variables {
		vars = append(vars, envVarForFingerprint{Key: v.Key, Value: v.Value, Enabled: v.Enabled})
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Key < vars[j].Key })
	// 变量顺序不同（导出工具差异）不应改变指纹，所以先排序再序列化。
	buf, err := json.Marshal(struct {
		Name string                 `json:"name"`
		Vars []envVarForFingerprint `json:"vars"`
	}{Name: e.Name, Vars: vars})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}
