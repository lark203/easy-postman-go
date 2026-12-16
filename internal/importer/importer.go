// Package importer 把外部集合 / 环境 / 变量文件转换成工作区模型。
//
// 支持两种集合来源：
//   - EasyPostman 自身导出：顶层就是 []Node（type group/request）
//   - Postman Collection v2.1：{info, item[]}
//
// 两种环境来源：
//   - EasyPostman：[{id,name,variableList,active}]
//   - Postman：{name, values:[{key,value,enabled}]}
//
// 以及纯文本的 curl 命令（见 curl.go）。
//
// 变量文件来源：
//   - Postman globals：{name, values:[...], _postman_variable_scope:"globals"}
//   - EasyPostman 变量文件：全局变量数组、{"variables":[...]}，
//     以及旧版本导出的环境数组（id=globals、name=全局变量）
package importer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"easy-postman-go/internal/model"
)

// Result 是一次导入的结果与提示。
type Result struct {
	Collections  []*model.Node
	Environments []model.Environment
	// Globals 是导入的全局变量；与集合/环境不同，它没有名称维度，按 key 合并。
	Globals  []model.KV
	Warnings []string
}

// detect 判断 JSON 的形态，供 UI 自动识别。
type shape int

const (
	shapeUnknown shape = iota
	shapeEasyCollections
	shapeEasyEnvironments
	shapeEasyGlobals
	shapePostmanCollection
	shapePostmanEnvironment
	shapePostmanGlobals
	shapeHAR
)

func detect(raw []byte) shape {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return shapeUnknown
	}
	switch trimmed[0] {
	case '[':
		var arr []map[string]any
		if json.Unmarshal(raw, &arr) != nil || len(arr) == 0 {
			return shapeUnknown
		}
		if _, ok := arr[0]["variableList"]; ok {
			return shapeEasyEnvironments
		}
		if _, ok := arr[0]["type"]; ok {
			return shapeEasyCollections
		}
		if _, ok := arr[0]["key"]; ok {
			return shapeEasyGlobals
		}
	case '{':
		var obj map[string]any
		if json.Unmarshal(raw, &obj) != nil {
			return shapeUnknown
		}
		if scope, _ := obj["_postman_variable_scope"].(string); scope == "globals" {
			if _, ok := obj["values"]; ok {
				return shapePostmanGlobals
			}
		}
		if _, ok := obj["variables"]; ok {
			return shapeEasyGlobals
		}
		if _, ok := obj["item"]; ok {
			return shapePostmanCollection
		}
		if _, ok := obj["values"]; ok {
			return shapePostmanEnvironment
		}
		if _, ok := obj["log"]; ok {
			return shapeHAR
		}
	}
	return shapeUnknown
}

// Parse 自动识别并解析。返回的 Result 里可能同时含集合与环境。
func Parse(raw []byte) (*Result, error) {
	res := &Result{}
	if sh := detect(raw); sh != shapeUnknown {
		switch sh {
		case shapeEasyCollections:
			nodes, warns, err := ParseEasyCollections(raw)
			if err != nil {
				return nil, err
			}
			res.Collections, res.Warnings = nodes, warns
		case shapeEasyEnvironments:
			envs, err := ParseEasyEnvironments(raw)
			if err != nil {
				return nil, err
			}
			// 兼容旧版「全局变量」原生导出：它按环境数组格式写出，用固定 id/name 识别。
			for _, e := range envs {
				if e.ID == "globals" && e.Name == "全局变量" {
					res.Globals = append(res.Globals, e.Variables...)
					continue
				}
				res.Environments = append(res.Environments, e)
			}
		case shapeEasyGlobals:
			vars, err := ParseEasyGlobals(raw)
			if err != nil {
				return nil, err
			}
			res.Globals = vars
		case shapePostmanCollection:
			node, warns, err := ParsePostmanCollection(raw)
			if err != nil {
				return nil, err
			}
			res.Collections, res.Warnings = []*model.Node{node}, warns
		case shapePostmanEnvironment:
			env, err := ParsePostmanEnvironment(raw)
			if err != nil {
				return nil, err
			}
			res.Environments = []model.Environment{env}
		case shapePostmanGlobals:
			env, err := ParsePostmanEnvironment(raw)
			if err != nil {
				return nil, err
			}
			res.Globals = env.Variables
		case shapeHAR:
			node, warns, err := ParseHAR(raw)
			if err != nil {
				return nil, err
			}
			res.Collections, res.Warnings = []*model.Node{node}, warns
		}
		return res, nil
	}

	// 非 JSON 时尝试 curl 命令，包装成一个「cURL 导入」集合。
	if looksLikeCurl(raw) {
		r, warns, err := ParseCurl(string(raw))
		if err != nil {
			return nil, err
		}
		res.Collections = []*model.Node{{
			Type: "group", ID: NewID(), Name: "cURL 导入",
			Children: []*model.Node{{Type: "request", Name: r.Name, Data: r}},
		}}
		res.Warnings = warns
		return res, nil
	}
	return nil, errors.New("无法识别的内容：支持 EasyPostman / Postman 集合、环境与变量 JSON，或 curl 命令")
}

func looksLikeCurl(raw []byte) bool {
	s := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff")))
	return strings.HasPrefix(s, "curl ") || strings.HasPrefix(s, "curl\t") ||
		strings.HasPrefix(s, "curl.exe") || s == "curl"
}

// ParseEasyCollections 解析 EasyPostman 导出的集合数组。
func ParseEasyCollections(raw []byte) ([]*model.Node, []string, error) {
	var nodes []*model.Node
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return nil, nil, fmt.Errorf("解析集合 JSON 失败: %w", err)
	}
	if len(nodes) == 0 {
		return nil, nil, errors.New("集合文件里没有任何节点")
	}
	var warns []string
	seen := map[string]bool{}
	for _, n := range nodes {
		normalizeNode(n, seen, &warns)
	}
	return nodes, warns, nil
}

// ParseEasyEnvironments 解析 EasyPostman 导出的环境数组。
func ParseEasyEnvironments(raw []byte) ([]model.Environment, error) {
	var envs []model.Environment
	if err := json.Unmarshal(raw, &envs); err != nil {
		return nil, fmt.Errorf("解析环境 JSON 失败: %w", err)
	}
	if len(envs) == 0 {
		return nil, errors.New("环境文件里没有任何环境")
	}
	active := 0
	for i := range envs {
		if envs[i].ID == "" {
			envs[i].ID = newID()
		}
		if envs[i].Name == "" {
			envs[i].Name = "未命名环境"
		}
		if envs[i].Active {
			active++
			if active > 1 {
				envs[i].Active = false
			}
		}
	}
	return envs, nil
}

// ParseEasyGlobals 解析 EasyPostman 全局变量文件：变量数组或 {"variables":[...]}。
func ParseEasyGlobals(raw []byte) ([]model.KV, error) {
	var vars []model.KV
	if err := json.Unmarshal(raw, &vars); err == nil {
		if len(vars) == 0 {
			return nil, errors.New("变量文件里没有任何变量")
		}
		return vars, nil
	}
	var obj struct {
		Variables []model.KV `json:"variables"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("解析变量 JSON 失败: %w", err)
	}
	if len(obj.Variables) == 0 {
		return nil, errors.New("变量文件里没有任何变量")
	}
	return obj.Variables, nil
}

// normalizeNode 补全缺失的 ID 并去重，同时校验节点形态。
//
// 注意：原版 collections.json 里 request 节点只有 data.id，**没有节点级 id**；
// 只有 group 节点才带 id。给 request 凭空补一个 id 会破坏 1:1，并让重复导入
// 同一文件产生随机不同的结构，因此这里只规范化 group 的节点 ID 与请求的 data.id。
func normalizeNode(n *model.Node, seen map[string]bool, warns *[]string) {
	if n == nil {
		return
	}
	switch n.Type {
	case "", "group":
		n.Type = "group"
	case "request":
		if n.Data == nil {
			*warns = append(*warns, "跳过 data 为空的请求节点："+n.Name)
			return
		}
	default:
		*warns = append(*warns, fmt.Sprintf("未知节点类型 %q，按集合处理", n.Type))
		n.Type = "group"
	}

	if n.IsGroup() {
		if n.ID == "" {
			n.ID = newID()
		}
		for seen[n.ID] {
			n.ID = newID()
		}
		seen[n.ID] = true
	} else if n.Data.ID == "" {
		n.Data.ID = newID()
	}

	if n.Data != nil && n.Data.Method == "" {
		n.Data.Method = "GET"
	}
	for _, c := range n.Children {
		normalizeNode(c, seen, warns)
	}
}

// NewID 生成一个 UUID v4 形式的字符串（与原版 id 风格一致）。
func NewID() string { return newID() }

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "id-" + strings.Repeat("0", 30)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b[:])
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}
