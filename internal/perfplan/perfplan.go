// Package perfplan 持久化性能测试页的压测计划（模式、并发、时长等参数）。
//
// 计划保存在工作区运行时目录 <workspace>/.easypostman/perf-plan.json。
// 只保存输入参数，不保存一次性的执行结果。
package perfplan

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"easy-postman-go/internal/storefile"
)

// FileName 是计划文件名。
const FileName = "perf-plan.json"

// Plan 是一次压测的负载参数。
type Plan struct {
	Mode        string    `json:"mode"`
	Concurrency string    `json:"concurrency"`
	Duration    string    `json:"duration"`
	Steps       string    `json:"steps,omitempty"`
	Baseline    string    `json:"baseline,omitempty"`
	Timeout     string    `json:"timeout,omitempty"`
	ThinkMS     string    `json:"thinkMs,omitempty"`
	SavedAt     time.Time `json:"savedAt,omitempty"`
}

// Load 读取工作区里已保存的计划。文件不存在时 ok=false、err=nil。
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
	return p, true, nil
}

// Save 将计划写入工作区运行时目录（临时文件 + rename，避免写盘中断留下半个文件）。
func Save(workspaceDir string, p Plan) error {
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
