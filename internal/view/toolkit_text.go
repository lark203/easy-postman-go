package view

import (
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/toolkit"
)

// ---------- JSON ----------

func (a *App) toolkitJSONView(c *ui.Context) {
	s := &a.tools.JSON
	toolkitToolbar(c, func() {
		toolkitLabeled(c, "缩进", func() {
			ui.Select(c, &s.Indent, []string{"2 个空格", "4 个空格"}).
				Width(104).Shrink(0).Label("JSON 缩进")
		})
		if ui.PrimaryButton(c, "格式化").FontSize(11).Label("格式化 JSON").Shrink(0).Clicked() {
			a.runToolkitJSON("format")
		}
		if ui.Button(c, "压缩").FontSize(11).Label("压缩 JSON").Shrink(0).Clicked() {
			a.runToolkitJSON("minify")
		}
		if ui.Button(c, "校验").FontSize(11).Label("校验 JSON").Shrink(0).Clicked() {
			a.runToolkitJSON("validate")
		}
		if iconButton(c, iconTrash, "清空 JSON").Shrink(0).Clicked() {
			s.clear()
		}
	})
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "JSON 输入", "输入", "粘贴 JSON…", &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "JSON 输出", "结果", "", &s.Output, true, "复制 JSON 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitJSON(action string) {
	s := &a.tools.JSON
	indent := "  "
	if s.Indent == "4 个空格" {
		indent = "    "
	}
	var (
		out string
		err error
	)
	switch action {
	case "format":
		out, err = toolkit.FormatJSON(s.Input, indent)
	case "minify":
		out, err = toolkit.MinifyJSON(s.Input)
	case "validate":
		if err = toolkit.ValidateJSON(s.Input); err == nil {
			out = "JSON 语法有效"
		}
	}
	if err != nil {
		s.fail(err)
		return
	}
	s.succeed(out)
}

// ---------- Base64 ----------

func (a *App) toolkitBase64View(c *ui.Context) {
	s := &a.tools.Base64
	toolkitToolbar(c, func() {
		toolkitLabeled(c, "变体", func() {
			ui.Select(c, &s.Variant, []string{"标准 Base64", "URL-safe Base64"}).
				Width(150).Shrink(0).Label("Base64 变体")
		})
		if ui.PrimaryButton(c, "编码").FontSize(11).Label("Base64 编码").Shrink(0).Clicked() {
			a.runToolkitBase64(false)
		}
		if ui.Button(c, "解码").FontSize(11).Label("Base64 解码").Shrink(0).Clicked() {
			a.runToolkitBase64(true)
		}
		if iconButton(c, iconTrash, "清空 Base64").Shrink(0).Clicked() {
			s.clear()
		}
	})
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "Base64 输入", "输入", "输入原文，或粘贴要解码的 Base64…", &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "Base64 输出", "结果", "", &s.Output, true, "复制 Base64 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitBase64(decode bool) {
	s := &a.tools.Base64
	if s.Input == "" {
		s.failText("请输入要编码或解码的内容")
		return
	}
	if decode {
		out, err := toolkit.DecodeBase64Text(s.Input)
		if err != nil {
			s.fail(err)
			return
		}
		s.succeed(out)
		return
	}
	variant := toolkit.Base64Standard
	if s.Variant == "URL-safe Base64" {
		variant = toolkit.Base64URLSafe
	}
	out, err := toolkit.EncodeBase64(s.Input, variant)
	if err != nil {
		s.fail(err)
		return
	}
	s.succeed(out)
}

// ---------- URL ----------

func (a *App) toolkitURLView(c *ui.Context) {
	s := &a.tools.URL
	toolkitToolbar(c, func() {
		toolkitLabeled(c, "规则", func() {
			ui.Select(c, &s.Rule, []string{"组件（空格 → %20）", "表单 / 查询（空格 → +）"}).
				Width(190).Shrink(0).Label("URL 编码规则")
		})
		if ui.PrimaryButton(c, "编码").FontSize(11).Label("URL 编码").Shrink(0).Clicked() {
			a.runToolkitURL(false)
		}
		if ui.Button(c, "解码").FontSize(11).Label("URL 解码").Shrink(0).Clicked() {
			a.runToolkitURL(true)
		}
		if iconButton(c, iconTrash, "清空 URL").Shrink(0).Clicked() {
			s.clear()
		}
	})
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "URL 输入", "输入", "输入原文，或粘贴 URL 编码文本…", &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "URL 输出", "结果", "", &s.Output, true, "复制 URL 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitURL(decode bool) {
	s := &a.tools.URL
	if s.Input == "" {
		s.failText("请输入要编码或解码的内容")
		return
	}
	form := s.Rule != "组件（空格 → %20）"
	if decode {
		out, err := toolkit.DecodeURL(s.Input, form)
		if err != nil {
			s.fail(err)
			return
		}
		s.succeed(out)
		return
	}
	s.succeed(toolkit.EncodeURL(s.Input, form))
}

// ---------- HTML 实体 ----------

func (a *App) toolkitHTMLView(c *ui.Context) {
	s := &a.tools.HTML
	toolkitToolbar(c, func() {
		if ui.PrimaryButton(c, "转义").FontSize(11).Label("HTML 编码").Shrink(0).Clicked() {
			a.runToolkitHTML(false)
		}
		if ui.Button(c, "还原").FontSize(11).Label("HTML 解码").Shrink(0).Clicked() {
			a.runToolkitHTML(true)
		}
		if iconButton(c, iconTrash, "清空 HTML").Shrink(0).Clicked() {
			s.clear()
		}
	})
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "HTML 输入", "输入", "输入普通文本或 HTML 片段…", &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "HTML 输出", "结果", "", &s.Output, true, "复制 HTML 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitHTML(decode bool) {
	s := &a.tools.HTML
	if s.Input == "" {
		s.failText("请输入内容")
		return
	}
	if decode {
		s.succeed(toolkit.DecodeHTML(s.Input))
		return
	}
	s.succeed(toolkit.EncodeHTML(s.Input))
}

// ---------- Unicode 转义 ----------

func (a *App) toolkitUnicodeView(c *ui.Context) {
	s := &a.tools.Unicode
	toolkitToolbar(c, func() {
		if ui.PrimaryButton(c, "转义").FontSize(11).Label("Unicode 转义").Shrink(0).Clicked() {
			a.runToolkitUnicode(false)
		}
		if ui.Button(c, "还原").FontSize(11).Label("Unicode 还原").Shrink(0).Clicked() {
			a.runToolkitUnicode(true)
		}
		if iconButton(c, iconTrash, "清空 Unicode").Shrink(0).Clicked() {
			s.clear()
		}
	})
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "Unicode 输入", "输入", `输入中文或 \u4e2d\u6587 形式的转义文本…`, &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "Unicode 输出", "结果", "", &s.Output, true, "复制 Unicode 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitUnicode(unescape bool) {
	s := &a.tools.Unicode
	if s.Input == "" {
		s.failText("请输入内容")
		return
	}
	if unescape {
		out, err := toolkit.UnicodeUnescape(s.Input)
		if err != nil {
			s.fail(err)
			return
		}
		s.succeed(out)
		return
	}
	s.succeed(toolkit.UnicodeEscape(s.Input))
}
