package view

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func toolkitTestApp(t *testing.T) *App {
	t.Helper()
	app := New(tempWS(t))
	app.page = PageToolkit
	return app
}

func TestToolkitNavigationAndSearch(t *testing.T) {
	app := New(tempWS(t))
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("工具集"); err != nil {
		t.Fatalf("点击左侧「工具集」失败: %v", err)
	}
	if app.page != PageToolkit {
		t.Fatalf("page = %v, 期望 PageToolkit", app.page)
	}
	tt = ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("工具搜索"); !ok {
		t.Fatal("工具集页缺少搜索框")
	}
	if _, ok := tt.Find("工具标题"); !ok {
		t.Fatal("工具集页缺少当前工具标题")
	}

	app.tools.Query = "base64"
	tt = ui.NewTester(app.View, 1000, 640)
	if _, ok := tt.Find("工具项:Base64 编解码"); !ok {
		t.Fatal("搜索 base64 应显示 Base64 编解码")
	}
	if _, ok := tt.Find("工具项:JSON 格式化"); ok {
		t.Error("搜索 base64 不应显示 JSON 格式化")
	}

	app.tools.Query = "md5"
	if got := toolkitVisibleTools(app.tools.Query); len(got) != 1 || got[0].ID != "hash" {
		t.Errorf("关键字 md5 的搜索结果 = %+v", got)
	}
}

func TestToolkitJSONActionsAndCopy(t *testing.T) {
	app := toolkitTestApp(t)
	app.tools.JSON.Input = `{"b":1,"a":12345678901234567890}`
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("格式化"); err != nil {
		t.Fatalf("点击格式化失败: %v", err)
	}
	if app.tools.JSON.Err != "" {
		t.Fatalf("格式化报错: %s", app.tools.JSON.Err)
	}
	want := "{\n  \"b\": 1,\n  \"a\": 12345678901234567890\n}"
	if app.tools.JSON.Output != want {
		t.Fatalf("格式化结果 = %q, 期望 %q", app.tools.JSON.Output, want)
	}
	tt = ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("复制 JSON 结果"); err != nil {
		t.Fatalf("点击复制失败: %v", err)
	}
	if tt.Clipboard() != want {
		t.Errorf("剪贴板 = %q, 期望 %q", tt.Clipboard(), want)
	}

	app.tools.JSON.Input = `{"a":}`
	tt = ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("格式化"); err != nil {
		t.Fatalf("点击格式化失败: %v", err)
	}
	if app.tools.JSON.Err == "" || app.tools.JSON.Output != "" {
		t.Errorf("非法 JSON 应报错并清空结果: err=%q out=%q", app.tools.JSON.Err, app.tools.JSON.Output)
	}
	tt = ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("清空 JSON"); err != nil {
		t.Fatalf("点击清空失败: %v", err)
	}
	if app.tools.JSON.Input != "" || app.tools.JSON.Output != "" || app.tools.JSON.Err != "" {
		t.Errorf("清空后仍有内容: %+v", app.tools.JSON)
	}
}

func TestToolkitEncodingViews(t *testing.T) {
	t.Run("Base64", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "base64"
		app.tools.Base64.Input = "hello 世界"
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("编码"); err != nil {
			t.Fatalf("点击 Base64 编码失败: %v", err)
		}
		want := "aGVsbG8g5LiW55WM"
		if app.tools.Base64.Output != want {
			t.Fatalf("Base64 输出 = %q, 期望 %q", app.tools.Base64.Output, want)
		}
		app.tools.Base64.Input = want
		tt = ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("解码"); err != nil {
			t.Fatalf("点击 Base64 解码失败: %v", err)
		}
		if app.tools.Base64.Output != "hello 世界" {
			t.Errorf("Base64 解码输出 = %q", app.tools.Base64.Output)
		}
	})

	t.Run("URL", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "url"
		app.tools.URL.Input = "a b+c/中"
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("编码"); err != nil {
			t.Fatalf("点击 URL 编码失败: %v", err)
		}
		if app.tools.URL.Output != "a%20b%2Bc%2F%E4%B8%AD" {
			t.Errorf("URL 编码输出 = %q", app.tools.URL.Output)
		}
	})

	t.Run("HTML", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "html"
		app.tools.HTML.Input = "<a>&'"
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("转义"); err != nil {
			t.Fatalf("点击 HTML 转义失败: %v", err)
		}
		if !strings.Contains(app.tools.HTML.Output, "&lt;") || !strings.Contains(app.tools.HTML.Output, "&amp;") {
			t.Errorf("HTML 编码输出 = %q", app.tools.HTML.Output)
		}
	})

	t.Run("Unicode", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "unicode"
		app.tools.Unicode.Input = "中文😀"
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("转义"); err != nil {
			t.Fatalf("点击 Unicode 转义失败: %v", err)
		}
		want := `\u4e2d\u6587\ud83d\ude00`
		if app.tools.Unicode.Output != want {
			t.Fatalf("Unicode 转义输出 = %q, 期望 %q", app.tools.Unicode.Output, want)
		}
		app.tools.Unicode.Input = want
		tt = ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("还原"); err != nil {
			t.Fatalf("点击 Unicode 还原失败: %v", err)
		}
		if app.tools.Unicode.Output != "中文😀" {
			t.Errorf("Unicode 还原输出 = %q", app.tools.Unicode.Output)
		}
	})
}

func TestToolkitHashHMACAndAESViews(t *testing.T) {
	t.Run("Hash", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "hash"
		app.tools.Hash.Input = "abc"
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("计算哈希"); err != nil {
			t.Fatalf("点击计算哈希失败: %v", err)
		}
		if !strings.Contains(app.tools.Hash.Output, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") {
			t.Errorf("哈希输出缺少 SHA-256 向量: %s", app.tools.Hash.Output)
		}
		path := filepath.Join(t.TempDir(), "data.txt")
		if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
			t.Fatal(err)
		}
		app.tools.Hash.Mode = 1
		app.tools.Hash.FilePath = path
		tt = ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("计算哈希"); err != nil {
			t.Fatalf("点击文件哈希失败: %v", err)
		}
		if !strings.Contains(app.tools.Hash.Output, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") {
			t.Errorf("文件哈希输出缺少 SHA-256 向量: %s", app.tools.Hash.Output)
		}
	})

	t.Run("HMAC", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "hmac"
		app.tools.HMAC.Algorithm = "SHA-256"
		app.tools.HMAC.Encoding = "Hex"
		app.tools.HMAC.Key = "Jefe"
		app.tools.HMAC.Input = "what do ya want for nothing?"
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("计算 HMAC"); err != nil {
			t.Fatalf("点击计算 HMAC 失败: %v", err)
		}
		want := "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
		if app.tools.HMAC.Output != want {
			t.Errorf("HMAC 输出 = %q, 期望 %q", app.tools.HMAC.Output, want)
		}
	})

	t.Run("AES", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "aes"
		app.tools.AES.Mode = "AES-CBC"
		app.tools.AES.Encoding = "Base64"
		app.tools.AES.Key = "0123456789abcdef"
		app.tools.AES.IV = "abcdef0123456789"
		plain := "hello 世界"
		app.tools.AES.Input = plain
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("加密"); err != nil {
			t.Fatalf("点击 AES 加密失败: %v", err)
		}
		cipher := app.tools.AES.Output
		if cipher == "" || cipher == plain {
			t.Fatalf("AES 加密输出异常: %q", cipher)
		}
		app.tools.AES.Input = cipher
		tt = ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("解密"); err != nil {
			t.Fatalf("点击 AES 解密失败: %v", err)
		}
		if app.tools.AES.Output != plain {
			t.Errorf("AES 解密输出 = %q, 期望 %q", app.tools.AES.Output, plain)
		}
	})
}

func TestToolkitJWTView(t *testing.T) {
	app := toolkitTestApp(t)
	app.tools.Sel = "jwt"
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	app.tools.JWT.Input = enc(`{"alg":"HS256","typ":"JWT"}`) + "." +
		enc(`{"sub":"123","exp":1700000000}`) + ".c2ln"
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("解析 JWT"); err != nil {
		t.Fatalf("点击解析 JWT 失败: %v", err)
	}
	if app.tools.JWT.Err != "" {
		t.Fatalf("JWT 解析报错: %s", app.tools.JWT.Err)
	}
	out := app.tools.JWT.Output
	for _, want := range []string{"算法: HS256", "签名: 未校验", "Header", "Payload", `"sub": "123"`} {
		if !strings.Contains(out, want) {
			t.Errorf("JWT 输出缺少 %q: %s", want, out)
		}
	}
}

func TestToolkitTimePasswordAndUUIDViews(t *testing.T) {
	oldNow := toolNow
	t.Cleanup(func() { toolNow = oldNow })
	toolNow = func() time.Time { return time.Unix(1700000000, 0) }

	t.Run("Timestamp", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "timestamp"
		app.tools.Time.Mode = 0
		app.tools.Time.Unit = "自动识别"
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("填入当前时间"); err != nil {
			t.Fatalf("点击现在失败: %v", err)
		}
		if app.tools.Time.Input != "1700000000" {
			t.Fatalf("当前时间戳输入 = %q", app.tools.Time.Input)
		}
		if !strings.Contains(app.tools.Time.Output, "Unix 秒: 1700000000") {
			t.Errorf("时间转换输出 = %q", app.tools.Time.Output)
		}
	})

	t.Run("Password", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "password"
		app.tools.Password.Length = 16
		tt := ui.NewTester(app.View, 1000, 640)
		if err := tt.Click("生成随机密码"); err != nil {
			t.Fatalf("点击生成密码失败: %v", err)
		}
		if len(app.tools.Password.Output) != 16 {
			t.Errorf("密码长度 = %d, 期望 16", len(app.tools.Password.Output))
		}
		if app.tools.Password.Err != "" {
			t.Errorf("生成密码报错: %s", app.tools.Password.Err)
		}
	})

	t.Run("UUID", func(t *testing.T) {
		app := toolkitTestApp(t)
		app.tools.Sel = "uuid"
		tt := ui.NewTester(app.View, 1000, 640)
		first := app.tools.UUID.Output
		if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(first) {
			t.Fatalf("UUID 格式错误: %q", first)
		}
		if err := tt.Click("生成 UUID"); err != nil {
			t.Fatalf("点击生成 UUID 失败: %v", err)
		}
		if app.tools.UUID.Output == "" || app.tools.UUID.Output == first {
			t.Errorf("重新生成 UUID 应产生新值: %q", app.tools.UUID.Output)
		}
	})
}

func TestToolkitRegexView(t *testing.T) {
	app := toolkitTestApp(t)
	app.tools.Sel = "regex"
	app.tools.Regex.Pattern = `(\w+)@(\w+)\.com`
	app.tools.Regex.Input = "a@x.com b@y.com"
	app.tools.Regex.All = true
	tt := ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("执行正则匹配"); err != nil {
		t.Fatalf("点击执行正则匹配失败: %v", err)
	}
	if app.tools.Regex.Err != "" {
		t.Fatalf("正则匹配报错: %s", app.tools.Regex.Err)
	}
	for _, want := range []string{"第 1 个匹配", "组 1: a", "组 2: x", "第 2 个匹配"} {
		if !strings.Contains(app.tools.Regex.Output, want) {
			t.Errorf("匹配结果缺少 %q: %s", want, app.tools.Regex.Output)
		}
	}
	app.tools.Regex.Mode = 1
	app.tools.Regex.Replacement = `$2:$1`
	tt = ui.NewTester(app.View, 1000, 640)
	if err := tt.Click("执行正则替换"); err != nil {
		t.Fatalf("点击执行正则替换失败: %v", err)
	}
	if app.tools.Regex.Output != "x:a y:b" {
		t.Errorf("正则替换输出 = %q", app.tools.Regex.Output)
	}
}

func TestToolkitStateStaysInMemory(t *testing.T) {
	app := toolkitTestApp(t)
	const secret = "toolkit-secret-input-9f3a"
	app.tools.JSON.Input = secret
	app.tools.JSON.Output = secret
	app.tools.AES.Key = secret
	app.saveSettings()

	app2 := New(app.ws)
	if app2.tools.JSON.Input != "" || app2.tools.JSON.Output != "" || app2.tools.AES.Key != "" {
		t.Errorf("工具输入 / 结果不应持久化: %+v", app2.tools.JSON)
	}
	if app2.tools.Sel != "json" {
		t.Errorf("工具选择不应持久化: %q", app2.tools.Sel)
	}

	// 切换页面再回来时保留当前进程内的草稿。
	app.page = PageHistory
	_ = ui.NewTester(app.View, 1000, 640)
	app.page = PageToolkit
	_ = ui.NewTester(app.View, 1000, 640)
	if app.tools.JSON.Input != secret {
		t.Error("切换页面后本次会话内的工具输入应保留")
	}
}

// 13 个工具页在最小窗口且控制台打开时都必须能渲染，且控制台高度不被内容挤压。
func TestToolkitToolsKeepConsoleStable(t *testing.T) {
	for _, tool := range toolkitTools {
		t.Run(tool.ID, func(t *testing.T) {
			app := New(tempWS(t))
			app.page = PageToolkit
			app.consoleOpen = true
			app.consoleH = 170
			app.tools.Sel = tool.ID
			tt := ui.NewTester(app.View, 1000, 640)
			h, ok := consoleHeight(tt)
			if !ok {
				t.Fatal("找不到控制台面板")
			}
			if h < 150 {
				t.Errorf("工具页挤压控制台: H=%.1f, 期望约 170", h)
			}
		})
	}
}

// 右侧功能面板展开时，每个工具页都不能把面板或最右功能栏顶出窗口。
func TestToolkitKeepsRightPanelWithEveryTool(t *testing.T) {
	for _, tool := range toolkitTools {
		t.Run(tool.ID, func(t *testing.T) {
			app := New(tempWS(t))
			app.page = PageToolkit
			app.tools.Sel = tool.ID
			app.rightPanel = 1
			tt := ui.NewTester(app.View, 1000, 640)
			rightPanelBounds(t, tt, 1000)
		})
	}
}

// 宽屏时，选项和主要操作按钮应尽量合并到同一行，而不是固定各占一行。
func TestToolkitWideToolbarMergesActions(t *testing.T) {
	cases := []struct {
		tool   string
		option string
		action string
	}{
		{"json", "JSON 缩进", "格式化 JSON"},
		{"base64", "Base64 变体", "Base64 编码"},
		{"url", "URL 编码规则", "URL 编码"},
		{"hmac", "HMAC 输出编码", "计算 HMAC"},
		{"aes", "AES 密文编码", "AES 加密"},
		{"hash", "文本", "计算哈希"},
		{"password", "密码长度", "生成随机密码"},
		{"timestamp", "时间戳单位", "转换时间"},
		{"regex", "忽略大小写", "执行正则匹配"},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			app := New(tempWS(t))
			app.page = PageToolkit
			app.tools.Sel = tc.tool
			tt := ui.NewTester(app.View, 1400, 900)
			opt, okOpt := tt.Find(tc.option)
			act, okAct := tt.Find(tc.action)
			if !okOpt || !okAct {
				t.Fatalf("缺少控件：选项=%v 操作=%v", okOpt, okAct)
			}
			optMid := opt.Y + opt.H/2
			actMid := act.Y + act.H/2
			if diff := optMid - actMid; diff > 2 || diff < -2 {
				t.Errorf("选项和操作按钮未在同一行：选项中线=%.1f 按钮中线=%.1f", optMid, actMid)
			}
		})
	}
}

// 密码长度由 NumberInput 的输入框和 −/+ 两个按钮组成，必须给足宽度。
func TestToolkitPasswordLengthInputWidth(t *testing.T) {
	app := New(tempWS(t))
	app.page = PageToolkit
	app.tools.Sel = "password"
	app.consoleOpen = true
	app.consoleH = 170
	app.rightPanel = 1
	tt := ui.NewTester(app.View, 1000, 640)
	r, ok := tt.Find("密码长度")
	if !ok {
		t.Fatal("找不到密码长度输入框")
	}
	if r.W < 140 {
		t.Errorf("密码长度输入框过窄：W=%.1f，期望至少 140", r.W)
	}
}

// 最小窗体且控制台、右侧面板都打开时，每个工具的主要操作和清空按钮都必须可点击。
func TestToolkitActionsAtMinimumWindow(t *testing.T) {
	cases := []struct {
		tool   string
		action string
		clear  string
	}{
		{"json", "格式化 JSON", "清空 JSON"},
		{"base64", "Base64 编码", "清空 Base64"},
		{"url", "URL 编码", "清空 URL"},
		{"html", "HTML 编码", "清空 HTML"},
		{"unicode", "Unicode 转义", "清空 Unicode"},
		{"hash", "计算哈希", "清空哈希"},
		{"hmac", "计算 HMAC", "清空 HMAC"},
		{"aes", "AES 加密", "清空 AES"},
		{"jwt", "解析 JWT", "清空 JWT"},
		{"timestamp", "转换时间", "清空时间转换"},
		{"password", "生成随机密码", "清空随机密码"},
		{"uuid", "生成 UUID", "清空 UUID"},
		{"regex", "执行正则匹配", "清空正则"},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			app := New(tempWS(t))
			app.page = PageToolkit
			app.tools.Sel = tc.tool
			app.consoleOpen = true
			app.consoleH = 170
			app.rightPanel = 1
			tt := ui.NewTester(app.View, 1000, 640)
			rightPanelBounds(t, tt, 1000)
			if h, ok := consoleHeight(tt); !ok || h < 150 {
				t.Fatalf("控制台高度异常：ok=%v h=%.1f", ok, h)
			}
			if err := tt.Click(tc.action); err != nil {
				t.Fatalf("最小窗体下操作按钮不可点击: %v", err)
			}
			tt = ui.NewTester(app.View, 1000, 640)
			if err := tt.Click(tc.clear); err != nil {
				t.Fatalf("最小窗体下清空按钮不可点击: %v", err)
			}
		})
	}
}
