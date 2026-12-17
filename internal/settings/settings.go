// Package settings 持久化界面偏好与布局调整：主题、导航文字、请求/响应布局、
// 控制台开关与高度、环境分栏高度、集合栏宽、左右布局比例。
//
// 文件放在 <workspace>/.easypostman/settings.json，与 history / cookies / globals 同处。
// 字段用指针区分「从未设置」与「设为 false / 0」：未设置的项保持默认行为（如主题跟随系统）。
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"time"

	"easy-postman-go/internal/storefile"
)

// FileName 是工作区运行时目录里的设置文件名。
const FileName = "settings.json"

// Data 是持久化的界面偏好；nil 表示该项从未设置。
type Data struct {
	Dark        *bool    `json:"dark,omitempty"`
	RailLabels  *bool    `json:"railLabels,omitempty"`
	LayoutSide  *bool    `json:"layoutSide,omitempty"`
	ConsoleOpen *bool    `json:"consoleOpen,omitempty"`
	ConsoleH    *float32 `json:"consoleH,omitempty"`
	EnvSplit    *float32 `json:"envSplit,omitempty"`
	SideW       *float32 `json:"sideW,omitempty"`
	ReqPercent  *float32 `json:"reqPercent,omitempty"`
	// 字体：UIFont/EditorFont 为空串表示系统默认 / 自动选择；EditorSize 0 表示默认 13。
	UIFont     *string  `json:"uiFont,omitempty"`
	EditorFont *string  `json:"editorFont,omitempty"`
	EditorSize *float32 `json:"editorSize,omitempty"`
	// RestoreTabs 控制启动时是否恢复上次打开的标签（nil 视为开启）。
	RestoreTabs *bool `json:"restoreTabs,omitempty"`
	// CloseBehavior 控制关闭主窗口时的行为：ask（每次询问）/ tray（最小化到托盘）/ quit（直接关闭）。
	CloseBehavior *string `json:"closeBehavior,omitempty"`
	// BackgroundOpacity 是背景图透明度（0..1）；nil 使用默认值。
	BackgroundOpacity *float32 `json:"backgroundOpacity,omitempty"`
	// OpenGroups 记录左侧集合树中展开的分组 ID；未列出的分组视为收起。
	OpenGroups []string `json:"openGroups,omitempty"`

	// 全局请求设置：单个标签未单独配置时使用（nil 保持默认值）。
	ReqFollowRedirects *bool   `json:"reqFollowRedirects,omitempty"`
	ReqVerifyTLS       *bool   `json:"reqVerifyTLS,omitempty"`
	ReqTimeoutSec      *int    `json:"reqTimeoutSec,omitempty"`
	ReqProxy           *string `json:"reqProxy,omitempty"`

	// Shortcuts 用户自定义快捷键：动作 id → 键位字符串（没写的用默认，空串表示禁用）。
	Shortcuts map[string]string `json:"shortcuts,omitempty"`

	// IgnoredVersion 用户选择忽略的更新版本号。
	IgnoredVersion *string `json:"ignoredVersion,omitempty"`
	// LastUpdateCheck 最近一次自动检查更新的时间（用于跨重启的 24 小时间隔节流）。
	LastUpdateCheck *time.Time `json:"lastUpdateCheck,omitempty"`
}

// Store 读写单个工作区的 settings.json。
type Store struct {
	path string
	data Data
}

// Open 读取设置文件；文件不存在或损坏时返回空设置（不阻断启动）。
func Open(workspaceDir string) (*Store, error) {
	s := &Store{path: storefile.Ensure(workspaceDir, FileName)}
	buf, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if len(buf) > 0 {
		// 损坏时保持空设置：下次保存会覆盖，不会让界面起不来。
		_ = json.Unmarshal(buf, &s.data)
	}
	return s, nil
}

// Get 返回当前设置。
func (s *Store) Get() Data { return s.data }

// MarkUpdateChecked 记录最近一次自动检查时间并单独落盘。
// 单独写盘避免把主题等偏好顺带标记为「用户已设置」。
func (s *Store) MarkUpdateChecked(t time.Time) error {
	d := s.data
	d.LastUpdateCheck = &t
	return s.Save(d)
}

// Save 写盘并更新内存。
func (s *Store) Save(d Data) error {
	buf, err := json.MarshalIndent(d, "", "    ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')
	if err := os.WriteFile(s.path, buf, 0o644); err != nil {
		return err
	}
	s.data = d
	return nil
}
