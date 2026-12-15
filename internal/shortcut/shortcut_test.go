package shortcut

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseFormatRoundTrip(t *testing.T) {
	cases := []string{"cmd+s", "cmd+shift+s", "cmd+enter", "cmd+comma", "f5", "shift+alt+left"}
	for _, c := range cases {
		b, err := Parse(c)
		if err != nil {
			t.Fatalf("Parse(%q) 失败: %v", c, err)
		}
		if b.Zero() {
			t.Fatalf("Parse(%q) 不应为空", c)
		}
		if b.String != c {
			t.Errorf("往返不一致: %q → %q", c, b.String)
		}
	}
}

func TestEmptyDisables(t *testing.T) {
	b, err := Parse("")
	if err != nil || !b.Zero() {
		t.Fatalf("空串应为禁用: %+v err=%v", b, err)
	}
	if got := Label(""); got != "未设置" {
		t.Errorf("禁用展示应为未设置: %q", got)
	}
}

func TestLabel(t *testing.T) {
	if got := Label("cmd+s"); got != "Ctrl+S" && got != "⌘S" {
		t.Errorf("cmd+s 展示不对: %q", got)
	}
	if got := Label("cmd+comma"); got != "Ctrl+," && got != "⌘," {
		t.Errorf("cmd+comma 展示不对: %q", got)
	}
}

func TestResolveDefaultsAndOverride(t *testing.T) {
	res := Resolve(map[string]string{
		"tab.save":     "cmd+alt+s",
		"tab.save-all": "",
		"unknown.id":   "cmd+1",
	})
	if res["tab.save"] != "cmd+alt+s" {
		t.Errorf("用户覆盖未生效: %q", res["tab.save"])
	}
	if res["tab.save-all"] != "" {
		t.Errorf("空串应覆盖为禁用: %q", res["tab.save-all"])
	}
	if _, ok := res["unknown.id"]; ok {
		t.Error("未知动作不应合入")
	}
	if res["tab.close"] != "cmd+w" {
		t.Errorf("未覆盖动作应保留默认: %q", res["tab.close"])
	}
}

func TestFromInput(t *testing.T) {
	b, ok := FromInput(ui.Cmd|ui.Shift, ui.KeyS)
	if !ok || b.String != "cmd+shift+s" {
		t.Fatalf("FromInput 结果不对: %+v ok=%v", b, ok)
	}
	if _, ok := FromInput(0, ui.KeyUnknown); ok {
		t.Error("未知按键不能绑定")
	}
}
