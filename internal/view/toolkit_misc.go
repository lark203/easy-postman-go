package view

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/toolkit"
)

// toolNow 便于界面测试固定时间；正常运行时就是 time.Now。
var toolNow = time.Now

// ---------- 时间戳 ----------

func (a *App) toolkitTimeView(c *ui.Context) {
	s := &a.tools.Time
	prevMode := s.Mode
	tabStrip(c, &s.Mode, "时间戳 → 时间", "时间 → 时间戳")
	if s.Mode != prevMode {
		s.Output, s.Err, s.Note = "", "", ""
	}
	if s.Mode == 0 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "时间戳").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
			ui.TextInput(c, &s.Input).Label("时间戳输入").Font("monospace").FontSize(12).
				Grow(1).MinWidth(0).Placeholder("例如 1700000000 或 1700000000000")
		})
	} else {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "时间").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
			ui.TextInput(c, &s.Input).Label("时间输入").Font("monospace").FontSize(12).
				Grow(1).MinWidth(0).Placeholder("例如 2024-01-02 03:04:05 或 ISO 8601")
		})
	}
	toolkitToolbar(c, func() {
		if s.Mode == 0 {
			ui.Text(c, "单位").FontSize(11).TextColor(c.Theme().TextMuted)
			ui.Select(c, &s.Unit, []string{"自动识别", "秒", "毫秒"}).Width(104).Label("时间戳单位")
		} else {
			ui.Text(c, "时区").FontSize(11).TextColor(c.Theme().TextMuted)
			ui.Select(c, &s.Zone, []string{"本地时区", "UTC"}).Width(104).Label("时间输入时区")
		}
		if ui.PrimaryButton(c, "转换").FontSize(11).Label("转换时间").Clicked() {
			a.runToolkitTime()
		}
		if ui.Button(c, "现在").FontSize(11).Label("填入当前时间").Clicked() {
			a.toolkitTimeNow()
		}
		if iconButton(c, iconTrash, "清空时间转换").Clicked() {
			s.clear()
		}
	})
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitTextPanel(c, "时间转换输出", "转换结果", "", &s.Output, true, "复制时间结果", func() {
		a.toolkitCopy(c, &s.toolIO)
	})
}

func (a *App) runToolkitTime() {
	s := &a.tools.Time
	var (
		t   time.Time
		err error
	)
	if s.Mode == 0 {
		unit := toolkit.TimeUnitAuto
		switch s.Unit {
		case "秒":
			unit = toolkit.TimeUnitSeconds
		case "毫秒":
			unit = toolkit.TimeUnitMillis
		}
		t, err = toolkit.TimestampToTime(s.Input, unit)
	} else {
		loc := time.Local
		if s.Zone == "UTC" {
			loc = time.UTC
		}
		t, err = toolkit.TimeFromString(s.Input, loc)
	}
	if err != nil {
		s.fail(err)
		return
	}
	s.succeed(toolkit.FormatTimeInfo(toolkit.DescribeTime(t)))
}

func (a *App) toolkitTimeNow() {
	s := &a.tools.Time
	now := toolNow()
	if s.Mode == 0 {
		if s.Unit == "毫秒" {
			s.Input = strconv.FormatInt(now.UnixMilli(), 10)
		} else {
			s.Input = strconv.FormatInt(now.Unix(), 10)
		}
	} else {
		loc := time.Local
		if s.Zone == "UTC" {
			loc = time.UTC
		}
		s.Input = now.In(loc).Format("2006-01-02 15:04:05")
	}
	a.runToolkitTime()
}

// ---------- 随机密码 ----------

func (a *App) toolkitPasswordView(c *ui.Context) {
	s := &a.tools.Password
	toolkitToolbar(c, func() {
		if ui.PrimaryButton(c, "生成密码").FontSize(11).Label("生成随机密码").Clicked() {
			a.runToolkitPassword()
		}
		if iconButton(c, iconTrash, "清空随机密码").Clicked() {
			s.Output, s.Err, s.Note = "", "", ""
		}
	})
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "长度").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
		ui.NumberInput(c, &s.Length, toolkit.MinPasswordLength, toolkit.MaxPasswordLength, 1).
			Width(86).Label("密码长度")
		ui.Checkbox(c, &s.Upper, "大写")
		ui.Checkbox(c, &s.Lower, "小写")
	})
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &s.Digits, "数字")
		ui.Checkbox(c, &s.Symbols, "符号")
		ui.Checkbox(c, &s.ExcludeAmbiguous, "排除易混淆字符")
	})
	toolkitHint(c, "排除易混淆字符会去掉 0 O 1 l I；密码只保留在内存中。")
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitTextPanel(c, "随机密码结果", "生成结果", "", &s.Output, true, "复制密码", func() {
		a.copyToolPassword(c)
	})
}

func (a *App) runToolkitPassword() {
	s := &a.tools.Password
	pw, err := toolkit.GeneratePassword(toolkit.PasswordOptions{
		Length:           int(s.Length),
		Upper:            s.Upper,
		Lower:            s.Lower,
		Digits:           s.Digits,
		Symbols:          s.Symbols,
		ExcludeAmbiguous: s.ExcludeAmbiguous,
	})
	if err != nil {
		s.Output, s.Err, s.Note = "", err.Error(), ""
		return
	}
	s.Output, s.Err, s.Note = pw, "", ""
}

func (a *App) copyToolPassword(c *ui.Context) {
	s := &a.tools.Password
	if s.Output == "" {
		s.Err, s.Note = "没有可复制的结果", ""
		return
	}
	c.WriteClipboard(s.Output)
	s.Err, s.Note = "", "已复制到剪贴板"
}

// ---------- UUID v4 ----------

func (a *App) toolkitUUIDView(c *ui.Context) {
	s := &a.tools.UUID
	if !s.Generated {
		a.generateToolkitUUID()
	}
	toolkitToolbar(c, func() {
		if ui.PrimaryButton(c, "生成 UUID").FontSize(11).Label("生成 UUID").Clicked() {
			a.generateToolkitUUID()
		}
		if iconButton(c, iconTrash, "清空 UUID").Clicked() {
			s.Output, s.Err, s.Note = "", "", ""
		}
	})
	toolkitHint(c, "版本 4，随机生成；结果只保留在内存中。")
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitTextPanel(c, "UUID 结果", "UUID v4", "", &s.Output, true, "复制 UUID", func() {
		a.copyToolUUID(c)
	})
}

func (a *App) generateToolkitUUID() {
	s := &a.tools.UUID
	s.Generated = true
	id, err := toolkit.GenerateUUIDv4()
	if err != nil {
		s.Output, s.Err, s.Note = "", err.Error(), ""
		return
	}
	s.Output, s.Err, s.Note = id, "", ""
}

func (a *App) copyToolUUID(c *ui.Context) {
	s := &a.tools.UUID
	if s.Output == "" {
		s.Err, s.Note = "没有可复制的结果", ""
		return
	}
	c.WriteClipboard(s.Output)
	s.Err, s.Note = "", "已复制到剪贴板"
}

// ---------- 正则 ----------

func (a *App) toolkitRegexView(c *ui.Context) {
	s := &a.tools.Regex
	prevMode := s.Mode
	tabStrip(c, &s.Mode, "匹配", "替换")
	if s.Mode != prevMode {
		s.Output, s.Err, s.Note, s.Summary = "", "", "", ""
	}
	ui.TextInput(c, &s.Pattern).Label("正则表达式").Font("monospace").FontSize(12).
		FillWidth().Placeholder(`输入正则表达式，例如 (\w+)@(\w+)\.com`)
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &s.IgnoreCase, "忽略大小写").Tooltip("i")
		ui.Checkbox(c, &s.Multiline, "多行").Tooltip("m：^ / $ 匹配每行")
		ui.Checkbox(c, &s.Singleline, "点匹配换行").Tooltip("s：. 匹配换行")
		ui.Checkbox(c, &s.All, "全部匹配")
	})
	if s.Mode == 1 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "替换为").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
			ui.TextInput(c, &s.Replacement).Label("正则替换为").Font("monospace").FontSize(11).
				Grow(1).MinWidth(0).Placeholder(`$1 引用分组，$0 表示整个匹配；留空表示删除`)
		})
	}
	toolkitToolbar(c, func() {
		action, label := "匹配", "执行正则匹配"
		if s.Mode == 1 {
			action, label = "替换", "执行正则替换"
		}
		if ui.PrimaryButton(c, action).FontSize(11).Label(label).Clicked() {
			a.runToolkitRegex()
		}
		if iconButton(c, iconTrash, "清空正则").Clicked() {
			s.Pattern, s.Replacement, s.Summary = "", "", ""
			s.clear()
		}
	})
	if s.Summary != "" {
		ui.Text(c, s.Summary).FontSize(11).TextColor(c.Theme().Accent).SingleLine().Label("正则结果摘要")
	}
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "正则测试文本", "测试文本", "输入要匹配或替换的文本…", &s.Input, false, "", nil)
	}, func() {
		resultTitle := "匹配结果"
		if s.Mode == 1 {
			resultTitle = "替换结果"
		}
		a.toolkitTextPanel(c, "正则结果", resultTitle, "", &s.Output, true, "复制正则结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitRegex() {
	s := &a.tools.Regex
	opt := toolkit.RegexOptions{
		IgnoreCase: s.IgnoreCase,
		Multiline:  s.Multiline,
		Singleline: s.Singleline,
		All:        s.All,
	}
	if s.Mode == 1 {
		out, count, err := toolkit.RegexReplace(s.Pattern, s.Input, s.Replacement, opt)
		if err != nil {
			s.fail(err)
			s.Summary = ""
			return
		}
		s.Output, s.Err, s.Note = out, "", ""
		s.Summary = fmt.Sprintf("替换 %d 处", count)
		return
	}
	matches, err := toolkit.RegexMatches(s.Pattern, s.Input, opt)
	if err != nil {
		s.fail(err)
		s.Summary = ""
		return
	}
	s.Output, s.Err, s.Note = formatRegexMatches(matches), "", ""
	s.Summary = fmt.Sprintf("找到 %d 个匹配", len(matches))
}

func formatRegexMatches(matches []toolkit.RegexMatch) string {
	if len(matches) == 0 {
		return "没有匹配"
	}
	var b strings.Builder
	for i, m := range matches {
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "第 %d 个匹配 · 第 %d 行第 %d 列\n", i+1, m.Line, m.Column)
		fmt.Fprintf(&b, "匹配: %s", m.Text)
		for _, g := range m.Groups {
			name := fmt.Sprintf("组 %d", g.Index)
			if g.Name != "" {
				name = fmt.Sprintf("组 %d (%s)", g.Index, g.Name)
			}
			text := g.Text
			if !g.Matched {
				text = "（未参与）"
			}
			fmt.Fprintf(&b, "\n%s: %s", name, text)
		}
	}
	return b.String()
}
