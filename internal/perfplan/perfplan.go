// Package perfplan 持久化性能测试场景：测试计划、用户组负载配置与请求副本。
//
// 场景保存在工作区运行时目录 <workspace>/.easypostman/perf-plan.json。
// 请求在场景里保存为集合请求的副本，避免把性能测试的临时修改直接写回集合；
// SourceRequestID 用于从集合刷新副本。
package perfplan

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
)

// FileName 是计划文件名。
const FileName = "perf-plan.json"

// Version 是当前场景文件格式版本。
const Version = 2

// 执行方式。
const (
	ExecutionTime  = "time"
	ExecutionLoops = "loops"
)

// Plan 是顶层测试计划，包含若干用户组。
//
// Mode / Concurrency / Duration 等旧字段用于兼容早期单用户组版本，新格式只写 Groups。
type Plan struct {
	Version int       `json:"version,omitempty"`
	Groups  []Group   `json:"groups,omitempty"`
	SavedAt time.Time `json:"savedAt,omitempty"`

	Mode        string `json:"mode,omitempty"`
	Concurrency string `json:"concurrency,omitempty"`
	Duration    string `json:"duration,omitempty"`
	Steps       string `json:"steps,omitempty"`
	Baseline    string `json:"baseline,omitempty"`
	Timeout     string `json:"timeout,omitempty"`
	ThinkMS     string `json:"thinkMs,omitempty"`
}

// Group 是一个用户组：独立的负载配置 + 按顺序执行的请求副本。
type Group struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Enabled     bool      `json:"enabled"`
	Mode        string    `json:"mode,omitempty"`
	Concurrency string    `json:"concurrency,omitempty"`
	Execution   string    `json:"execution,omitempty"` // time / loops
	Loops       string    `json:"loops,omitempty"`
	Duration    string    `json:"duration,omitempty"`
	Steps       string    `json:"steps,omitempty"`
	Baseline    string    `json:"baseline,omitempty"`
	Timeout     string    `json:"timeout,omitempty"`
	ThinkMS     string    `json:"thinkMs,omitempty"`
	Requests    []Request `json:"requests,omitempty"`
}

// Request 是用户组里的一个请求副本。
type Request struct {
	ID        string        `json:"id"`
	SourceID  string        `json:"sourceRequestId,omitempty"`
	Name      string        `json:"name"`
	Enabled   bool          `json:"enabled"`
	TimerMS   string        `json:"timerMs,omitempty"`
	Assertion string        `json:"assertion,omitempty"`
	Request   model.Request `json:"request"`
}

// Load 读取工作区里已保存的场景。文件不存在时 ok=false、err=nil。
func Load(workspaceDir string) (p Plan, ok bool, err error) {
	path := storefile.Ensure(workspaceDir, FileName)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Plan{}, false, nil
	}
	if err != nil {
		return Plan{}, false, err
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return Plan{}, false, fmt.Errorf("解析 %s 失败: %w", FileName, err)
	}
	if len(p.Groups) == 0 && (p.Mode != "" || p.Concurrency != "" || p.Duration != "") {
		// 早期版本只有一个隐式用户组：迁移成场景树中的一个组。
		p.Groups = []Group{{
			ID: "group-migrated", Name: "用户组 1", Enabled: true,
			Mode: p.Mode, Concurrency: p.Concurrency, Execution: ExecutionTime,
			Duration: p.Duration, Steps: p.Steps, Baseline: p.Baseline,
			Timeout: p.Timeout, ThinkMS: p.ThinkMS,
		}}
	}
	p.Version = Version
	return p, true, nil
}

// Save 将场景写入工作区运行时目录（临时文件 + rename）。
func Save(workspaceDir string, p Plan) error {
	p.Version = Version
	// 新格式只保留 Groups；清掉旧单组字段，避免以后读取时歧义。
	p.Mode, p.Concurrency, p.Duration, p.Steps, p.Baseline, p.Timeout, p.ThinkMS = "", "", "", "", "", "", ""
	p.SavedAt = time.Now()
	buf, err := json.MarshalIndent(p, "", "    ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')
	path := storefile.Ensure(workspaceDir, FileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return fmt.Errorf("写 %s 失败: %w", FileName, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("更新 %s 失败: %w", FileName, err)
	}
	return nil
}
