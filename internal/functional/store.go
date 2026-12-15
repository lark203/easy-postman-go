// Package functional 持久化功能测试的请求配置。
//
// 与 Java 版一致：只保存集合里请求的 ID 引用与勾选状态，不保存请求副本，
// 这样集合里改了请求后，功能测试表格下次打开就是最新的。
// 文件放在 <workspace>/.easypostman/functional.json（Go 版运行时目录）。
package functional

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"easy-postman-go/internal/storefile"
)

const (
	// DirName 是运行时文件所在子目录（与 storefile.DirName 一致，单独暴露便于测试）。
	DirName = storefile.DirName
	// FileName 是配置文件名。
	FileName = "functional.json"
)

// Row 是一行配置：引用集合请求的 ID + 是否参与运行。
type Row struct {
	RequestID string `json:"requestItemId"`
	Selected  bool   `json:"selected"`
}

// file 是落盘结构，顶层对象便于以后扩展（Java 版也有 version 字段）。
type file struct {
	Version string `json:"version"`
	Rows    []Row  `json:"rows"`
}

// Store 是线程安全的配置存储。损坏文件回退空列表并另存 .corrupt，
// 与 history / globals 的处理方式一致，不阻断启动。
type Store struct {
	mu   sync.Mutex
	path string
	rows []Row
	warn string
}

// Open 加载配置。文件缺失按空处理；兼容 {"rows":[...]} 与裸数组两种写法。
func Open(dir string) *Store {
	s := &Store{path: storefile.Ensure(dir, FileName)}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) || err != nil {
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			s.warn = FileName + " 读取失败: " + err.Error()
		}
		return s
	}

	var f file
	if json.Unmarshal(raw, &f) == nil && f.Rows != nil {
		s.rows = f.Rows
		return s
	}
	var list []Row
	if json.Unmarshal(raw, &list) == nil && list != nil {
		s.rows = list
		return s
	}

	_ = os.WriteFile(s.path+".corrupt", raw, 0o644)
	s.warn = FileName + " 损坏，已回退为空并另存 .corrupt"
	return s
}

// All 返回全部行的副本。
func (s *Store) All() []Row {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Row(nil), s.rows...)
}

// Replace 原子写回全部行（临时文件 + rename）。
func (s *Store) Replace(rows []Row) error {
	buf, err := json.MarshalIndent(file{Version: "1.0", Rows: rows}, "", "    ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return fmt.Errorf("写 %s 失败: %w", FileName, err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("更新 %s 失败: %w", FileName, err)
	}
	s.rows = append([]Row(nil), rows...)
	return nil
}

// Clear 删除配置文件并清空内存，用于「清空」按钮。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除 %s 失败: %w", FileName, err)
	}
	s.rows = nil
	return nil
}

// Warning 返回加载时的警告（文件损坏等）。
func (s *Store) Warning() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warn
}
