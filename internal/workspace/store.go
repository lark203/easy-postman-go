// Package workspace 读写 EasyPostman 工作区目录。
//
// 一个工作区就是一个目录：collections.json 必需，environments.json 可选。
// 写盘用「临时文件 + rename」保证原子性，避免桌面端崩溃时留下半个 JSON。
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"easy-postman-go/internal/model"
)

const (
	collectionsFile  = "collections.json"
	environmentsFile = "environments.json"
)

// Workspace 是一个已加载的工作区。
type Workspace struct {
	Dir          string
	Collections  []*model.Node
	Environments []model.Environment
}

// Open 加载工作区目录。collections.json 必须存在且合法。
func Open(dir string) (*Workspace, error) {
	ws := &Workspace{Dir: dir}

	raw, err := os.ReadFile(filepath.Join(dir, collectionsFile))
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w", collectionsFile, err)
	}
	if err := json.Unmarshal(raw, &ws.Collections); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", collectionsFile, err)
	}

	// environments.json 可选：缺失按空处理（与 Java 版一致，不自动补建）。
	envRaw, err := os.ReadFile(filepath.Join(dir, environmentsFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(envRaw, &ws.Environments); err != nil {
			return nil, fmt.Errorf("解析 %s 失败: %w", environmentsFile, err)
		}
	case errors.Is(err, os.ErrNotExist):
		// 允许缺失
	default:
		return nil, fmt.Errorf("读取 %s 失败: %w", environmentsFile, err)
	}

	return ws, nil
}

// Ensure 保证目录存在且含 collections.json；缺失时创建空工作区。
// 返回 created=true 表示这是新建的工作区（供首次启动决定是否复制演示数据）。
func Ensure(dir string) (created bool, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	p := filepath.Join(dir, collectionsFile)
	if _, statErr := os.Stat(p); statErr == nil {
		return false, nil
	}
	if err := os.WriteFile(p, []byte("[]\n"), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// Save 原子写回 collections.json 与 environments.json（4 空格缩进，UTF-8）。
func (w *Workspace) Save() error {
	// 与原版保持 1:1：固定列表字段不能写成 null。
	model.NormalizeForSave(w.Collections, w.Environments)
	if err := writeJSON(filepath.Join(w.Dir, collectionsFile), w.Collections); err != nil {
		return err
	}
	if len(w.Environments) == 0 {
		return nil
	}
	return writeJSON(filepath.Join(w.Dir, environmentsFile), w.Environments)
}

// SaveEnvironments 只写 environments.json。
// 环境变量编辑是按键级高频操作，不能每次都重写可能很大的 collections.json。
func (w *Workspace) SaveEnvironments() error {
	if len(w.Environments) == 0 {
		return nil
	}
	model.NormalizeForSave(nil, w.Environments)
	return writeJSON(filepath.Join(w.Dir, environmentsFile), w.Environments)
}

func writeJSON(path string, v any) error {
	buf, err := json.MarshalIndent(v, "", "    ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Walk 深度优先遍历所有节点。
func (w *Workspace) Walk(fn func(*model.Node)) {
	var walk func(nodes []*model.Node)
	walk = func(nodes []*model.Node) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			fn(n)
			walk(n.Children)
		}
	}
	walk(w.Collections)
}

// FindRequest 按请求 ID 查找。
func (w *Workspace) FindRequest(id string) *model.Request {
	var found *model.Request
	w.Walk(func(n *model.Node) {
		if found == nil && n.IsRequest() && n.Data.ID == id {
			found = n.Data
		}
	})
	return found
}

// FirstRequest 返回工作区里第一个请求，用于启动时占位。
func (w *Workspace) FirstRequest() *model.Request {
	var first *model.Request
	w.Walk(func(n *model.Node) {
		if first == nil && n.IsRequest() {
			first = n.Data
		}
	})
	return first
}

// ActiveVariables 返回当前环境的变量表（active=true 的那一个）。
// 未启用的变量不参与替换。
func (w *Workspace) ActiveVariables() map[string]string {
	vars := make(map[string]string)
	for _, env := range w.Environments {
		if !env.Active {
			continue
		}
		for _, kv := range env.Variables {
			if kv.Enabled && kv.Key != "" {
				vars[kv.Key] = kv.Value
			}
		}
		break
	}
	return vars
}
