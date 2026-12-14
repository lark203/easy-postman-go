// Package globals 持久化工作区的全局变量（<workspace>/globals.json）。
//
// 全局变量对所有环境生效，优先级最低（全局 < 环境 < 集合 < 本次发送临时变量）。
// 文件缺失按空处理；损坏时回退空列表并另存 .corrupt，不阻断启动。
package globals

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
)

const globalsFile = "globals.json"

// Store 是全局变量的持久化容器，读写并发安全。
type Store struct {
	mu   sync.Mutex
	path string
	vars []model.KV
	warn string
}

// Open 加载 globals.json。兼容纯数组与 {"variables":[...]} 两种写法。
func Open(dir string) (*Store, error) {
	s := &Store{path: storefile.Ensure(dir, globalsFile)}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		// 返回可用的空 store：调用方仍要能继续启动，不能因读文件失败拿到 nil 指针。
		return s, fmt.Errorf("读取 %s 失败: %w", globalsFile, err)
	}

	var list []model.KV
	if json.Unmarshal(raw, &list) == nil {
		s.vars = list
		return s, nil
	}
	var obj struct {
		Variables []model.KV `json:"variables"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		s.vars = obj.Variables
		return s, nil
	}

	_ = os.WriteFile(s.path+".corrupt", raw, 0o644)
	s.warn = globalsFile + " 损坏，已回退为空并另存 .corrupt"
	return s, nil
}

// All 返回全部行的副本（含禁用行，供界面编辑）。
func (s *Store) All() []model.KV {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]model.KV(nil), s.vars...)
}

// Map 只返回启用的非空变量，供请求替换使用。
func (s *Store) Map() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string)
	for _, kv := range s.vars {
		if kv.Enabled && kv.Key != "" {
			out[kv.Key] = kv.Value
		}
	}
	return out
}

// Len 返回行数（供测试与状态展示）。
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.vars)
}

// Replace 原子写回并更新内存。即使为空也写出 []，避免文件缺失造成歧义。
func (s *Store) Replace(vars []model.KV) error {
	buf, err := json.MarshalIndent(vars, "", "    ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.vars = append([]model.KV(nil), vars...)
	return nil
}

// Warning 返回加载时的非致命警告。
func (s *Store) Warning() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warn
}
