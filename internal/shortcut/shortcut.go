// Package shortcut 定义应用的可自定义快捷键：动作清单、默认键位与键位字符串解析/格式化。
//
// 存储格式（settings.json 的 shortcuts 字段，动作 id → 键位字符串）：
//
//	"cmd+s"        平台主修饰键（macOS ⌘，其它 Ctrl）+ S
//	"cmd+shift+s"  组合键
//	"f5"           单键
//	""             禁用该动作
package shortcut

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Action 是一个可绑定快捷键的动作。
type Action struct {
	ID    string // 稳定标识（配置键，不翻译）
	Label string // 设置页展示的动作名
	Def   string // 默认键位（存储格式）
}

// Actions 全部动作，顺序即设置页展示顺序。
var Actions = []Action{
	{ID: "tab.save", Label: "保存当前标签", Def: "cmd+s"},
	{ID: "tab.save-all", Label: "保存所有标签", Def: "cmd+shift+s"},
	{ID: "tab.close", Label: "关闭当前标签", Def: "cmd+w"},
	{ID: "request.new", Label: "新建请求", Def: "cmd+n"},
	{ID: "request.send", Label: "发送当前请求", Def: "cmd+enter"},
	{ID: "view.layout", Label: "切换请求/响应布局", Def: "cmd+shift+l"},
	{ID: "view.console", Label: "切换控制台", Def: "cmd+j"},
	{ID: "nav.history", Label: "打开历史", Def: "cmd+h"},
	{ID: "nav.settings", Label: "打开设置", Def: "cmd+comma"},
}

// ByID 按动作 id 查找。
func ByID(id string) (Action, bool) {
	for _, a := range Actions {
		if a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

// Binding 是解析后的键位。
type Binding struct {
	Mods   ui.Modifiers
	Key    ui.Key
	String string
}

// Zero 报告绑定是否为空（禁用）。
func (b Binding) Zero() bool { return b.Key == ui.KeyUnknown }

// Parse 解析存储格式的键位（空串 = 禁用，返回零值且无错误）。
func Parse(s string) (Binding, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return Binding{}, nil
	}
	parts := strings.Split(s, "+")
	keyName := parts[len(parts)-1]
	var mods ui.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "cmd":
			mods |= ui.Cmd
		case "ctrl", "control":
			mods |= ui.Ctrl
		case "shift":
			mods |= ui.Shift
		case "alt", "option":
			mods |= ui.Alt
		case "super", "win", "meta":
			mods |= ui.Super
		default:
			return Binding{}, fmt.Errorf("未知修饰键 %q", p)
		}
	}
	key, ok := keyByName(keyName)
	if !ok {
		return Binding{}, fmt.Errorf("未知按键 %q", keyName)
	}
	return Binding{Mods: mods, Key: key, String: Format(mods, key)}, nil
}

// FromInput 把一次按键事件转成绑定；不支持的键或仅修饰键返回 ok=false。
func FromInput(mods ui.Modifiers, key ui.Key) (Binding, bool) {
	if key == ui.KeyUnknown {
		return Binding{}, false
	}
	if _, ok := nameOfKey(key); !ok {
		return Binding{}, false
	}
	return Binding{Mods: mods, Key: key, String: Format(mods, key)}, true
}

// Format 把修饰键与按键转成存储格式（修饰键顺序固定）。
func Format(mods ui.Modifiers, key ui.Key) string {
	name, ok := nameOfKey(key)
	if !ok {
		return ""
	}
	var parts []string
	if mods&ui.Cmd != 0 {
		parts = append(parts, "cmd")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "shift")
	}
	if mods&ui.Ctrl != 0 && ui.Cmd != ui.Ctrl {
		parts = append(parts, "ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "alt")
	}
	if mods&ui.Super != 0 && ui.Cmd != ui.Super {
		parts = append(parts, "super")
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// Label 把存储格式转成给人看的文本（"ctrl+shift+s" → "Ctrl+Shift+S"）。
func Label(s string) string {
	b, err := Parse(s)
	if err != nil {
		return s
	}
	if b.Zero() {
		return "未设置"
	}
	var parts []string
	if b.Mods&ui.Cmd != 0 {
		if runtime.GOOS == "darwin" {
			parts = append(parts, "⌘")
		} else {
			parts = append(parts, "Ctrl")
		}
	}
	if b.Mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if b.Mods&ui.Ctrl != 0 && ui.Cmd != ui.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if b.Mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if b.Mods&ui.Super != 0 && ui.Cmd != ui.Super {
		parts = append(parts, "Win")
	}
	name, _ := nameOfKey(b.Key)
	if friendly, ok := keyDisplayNames[name]; ok {
		name = friendly
	} else {
		name = strings.ToUpper(name)
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// Defaults 返回「动作 → 默认键位」的副本。
func Defaults() map[string]string {
	out := make(map[string]string, len(Actions))
	for _, a := range Actions {
		if a.Def != "" {
			out[a.ID] = a.Def
		}
	}
	return out
}

// Resolve 合并默认键位与用户覆盖：用户显式写了就覆盖（空串 = 禁用）。
func Resolve(overrides map[string]string) map[string]string {
	out := Defaults()
	for id, v := range overrides {
		if _, ok := ByID(id); ok {
			out[id] = strings.ToLower(strings.TrimSpace(v))
		}
	}
	return out
}

// keyDisplayNames 让标点键在界面里更自然（存储仍用名字）。
var keyDisplayNames = map[string]string{
	"comma": ",", "period": ".", "slash": "/", "minus": "-", "equal": "=",
	"backquote": "`", "semicolon": ";", "quote": "'",
	"bracketleft": "[", "bracketright": "]", "backslash": "\\",
}

// keyNameToKey 是按键名 ↔ Key 的对照表（存储与展示都用小写名）。
var keyNameToKey = func() map[string]ui.Key {
	m := map[string]ui.Key{
		"enter": ui.KeyEnter, "escape": ui.KeyEscape, "tab": ui.KeyTab,
		"space": ui.KeySpace, "backspace": ui.KeyBackspace, "delete": ui.KeyDelete,
		"insert": ui.KeyInsert, "home": ui.KeyHome, "end": ui.KeyEnd,
		"pageup": ui.KeyPageUp, "pagedown": ui.KeyPageDown,
		"left": ui.KeyLeft, "right": ui.KeyRight, "up": ui.KeyUp, "down": ui.KeyDown,
		"minus": ui.KeyMinus, "equal": ui.KeyEqual, "comma": ui.KeyComma,
		"period": ui.KeyPeriod, "slash": ui.KeySlash, "semicolon": ui.KeySemicolon,
		"quote": ui.KeyQuote, "bracketleft": ui.KeyBracketLeft,
		"bracketright": ui.KeyBracketRight, "backslash": ui.KeyBackslash,
		"backquote": ui.KeyBackquote,
	}
	digits := []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	for i, k := range digits {
		m[fmt.Sprintf("%d", i)] = k
	}
	letters := []ui.Key{
		ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI,
		ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM, ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR,
		ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ,
	}
	for i, k := range letters {
		m[string(rune('a'+i))] = k
	}
	fkeys := []ui.Key{
		ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6,
		ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12,
	}
	for i, k := range fkeys {
		m[fmt.Sprintf("f%d", i+1)] = k
	}
	return m
}()

var keyNames = func() map[ui.Key]string {
	m := make(map[ui.Key]string, len(keyNameToKey))
	for name, k := range keyNameToKey {
		m[k] = name
	}
	return m
}()

func keyByName(name string) (ui.Key, bool) {
	k, ok := keyNameToKey[name]
	return k, ok
}

func nameOfKey(k ui.Key) (string, bool) {
	name, ok := keyNames[k]
	return name, ok
}
