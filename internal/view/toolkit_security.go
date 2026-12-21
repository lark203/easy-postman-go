package view

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/toolkit"
)

// ---------- 哈希 ----------

func (a *App) toolkitHashView(c *ui.Context) {
	s := &a.tools.Hash
	prevMode := s.Mode
	toolkitToolbar(c, func() {
		toolkitTabStrip(c, &s.Mode, "文本", "文件")
		if ui.PrimaryButton(c, "计算哈希").FontSize(11).Label("计算哈希").Shrink(0).Clicked() {
			a.runToolkitHash()
		}
		if iconButton(c, iconTrash, "清空哈希").Shrink(0).Clicked() {
			s.clear()
			s.FilePath = ""
		}
	})
	if s.Mode != prevMode {
		// 切换输入方式后，旧模式的结果不再对应当前输入。
		s.Output, s.Err, s.Note = "", "", ""
	}
	toolkitHint(c, "MD5 / SHA-1 仅用于校验，不适合密码或签名；文件采用流式读取。")
	if s.Mode == 1 {
		a.toolkitFileRow(c)
		toolkitStatus(c, s.Err, s.Note)
		a.toolkitTextPanel(c, "哈希输出", "哈希结果", "", &s.Output, true, "复制哈希结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
		return
	}
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "哈希输入", "输入", "输入要计算摘要的文本…", &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "哈希输出", "哈希结果", "", &s.Output, true, "复制哈希结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitHash() {
	s := &a.tools.Hash
	var (
		results []toolkit.HashResult
		err     error
	)
	if s.Mode == 1 {
		results, err = toolkit.HashFile(s.FilePath)
	} else {
		results = toolkit.HashText(s.Input)
	}
	if err != nil {
		s.fail(err)
		return
	}
	s.succeed(toolkit.FormatHashResults(results))
}

// ---------- HMAC ----------

func (a *App) toolkitHMACView(c *ui.Context) {
	s := &a.tools.HMAC
	toolkitToolbar(c, func() {
		toolkitLabeled(c, "算法", func() {
			ui.Select(c, &s.Algorithm, []string{"MD5", "SHA-1", "SHA-256", "SHA-384", "SHA-512"}).
				Width(104).Shrink(0).Label("HMAC 算法")
		})
		toolkitLabeled(c, "输出", func() {
			ui.Select(c, &s.Encoding, []string{"Hex", "Base64"}).
				Width(88).Shrink(0).Label("HMAC 输出编码")
		})
		if ui.PrimaryButton(c, "计算 HMAC").FontSize(11).Label("计算 HMAC").Shrink(0).Clicked() {
			a.runToolkitHMAC()
		}
		if iconButton(c, iconTrash, "清空 HMAC").Shrink(0).Clicked() {
			s.clear()
			s.Key = ""
		}
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "密钥").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
		ui.TextInput(c, &s.Key).Label("HMAC 密钥").Font("monospace").FontSize(11).
			Grow(1).MinWidth(0).Placeholder("UTF-8 文本密钥，可为空")
	})
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "HMAC 消息", "消息", "输入要计算 HMAC 的消息…", &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "HMAC 输出", "结果", "", &s.Output, true, "复制 HMAC 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitHMAC() {
	s := &a.tools.HMAC
	sum, err := toolkit.HMAC(s.Algorithm, []byte(s.Key), []byte(s.Input))
	if err != nil {
		s.fail(err)
		return
	}
	out, err := toolkit.EncodeBytes(sum, strings.ToLower(s.Encoding))
	if err != nil {
		s.fail(err)
		return
	}
	s.succeed(out)
}

// ---------- AES ----------

func (a *App) toolkitAESView(c *ui.Context) {
	s := &a.tools.AES
	toolkitToolbar(c, func() {
		toolkitLabeled(c, "模式", func() {
			ui.Select(c, &s.Mode, []string{"AES-CBC", "AES-ECB", "AES-GCM"}).
				Width(104).Shrink(0).Label("AES 模式")
		})
		toolkitLabeled(c, "编码", func() {
			ui.Select(c, &s.Encoding, []string{"Base64", "Hex"}).
				Width(88).Shrink(0).Label("AES 密文编码")
		})
		if ui.PrimaryButton(c, "加密").FontSize(11).Label("AES 加密").Shrink(0).Clicked() {
			a.runToolkitAES(false)
		}
		if ui.Button(c, "解密").FontSize(11).Label("AES 解密").Shrink(0).Clicked() {
			a.runToolkitAES(true)
		}
		if iconButton(c, iconTrash, "清空 AES").Shrink(0).Clicked() {
			s.clear()
			s.Key, s.IV = "", ""
		}
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "密钥").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
		ui.TextInput(c, &s.Key).Label("AES 密钥").Font("monospace").FontSize(11).
			Grow(1).MinWidth(0).Placeholder("16 / 24 / 32 字节，或 base64: / hex:")
	})
	if s.Mode != "AES-ECB" {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "IV / Nonce").FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
			ui.TextInput(c, &s.IV).Label("AES IV / Nonce").Font("monospace").FontSize(11).
				Grow(1).MinWidth(0).Placeholder("CBC 16 字节；GCM 12 字节；也可用 base64: / hex:")
		})
	}
	toolkitHint(c, "密钥 / IV 支持纯文本、base64: 与 hex: 前缀；ECB 不需要 IV。")
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "AES 输入", "输入（明文或密文）", "输入要加密的明文，或粘贴要解密的密文…",
			&s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "AES 输出", "结果", "", &s.Output, true, "复制 AES 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitAES(decrypt bool) {
	s := &a.tools.AES
	if s.Input == "" {
		if decrypt {
			s.failText("请输入要解密的密文")
		} else {
			s.failText("请输入要加密的明文")
		}
		return
	}
	opt := toolkit.AESOptions{Mode: s.Mode, Encoding: s.Encoding, Key: s.Key, IV: s.IV}
	if s.Mode == "AES-ECB" {
		opt.IV = ""
	}
	if decrypt {
		out, err := toolkit.AESDecrypt(s.Input, opt)
		if err != nil {
			s.fail(err)
			return
		}
		s.succeed(out)
		return
	}
	out, err := toolkit.AESEncrypt(s.Input, opt)
	if err != nil {
		s.fail(err)
		return
	}
	s.succeed(out)
}

// ---------- JWT ----------

func (a *App) toolkitJWTView(c *ui.Context) {
	s := &a.tools.JWT
	toolkitToolbar(c, func() {
		if ui.PrimaryButton(c, "解析 JWT").FontSize(11).Label("解析 JWT").Shrink(0).Clicked() {
			a.runToolkitJWT()
		}
		if iconButton(c, iconTrash, "清空 JWT").Shrink(0).Clicked() {
			s.clear()
		}
	})
	toolkitHint(c, "只解析内容，不校验签名；结果不会写入历史或日志。")
	toolkitStatus(c, s.Err, s.Note)
	a.toolkitSplit(c, func() {
		a.toolkitTextPanel(c, "JWT 输入", "JWT", "粘贴 JWT，可带 Bearer 前缀…", &s.Input, false, "", nil)
	}, func() {
		a.toolkitTextPanel(c, "JWT 输出", "解析结果", "", &s.Output, true, "复制 JWT 结果", func() {
			a.toolkitCopy(c, &s.toolIO)
		})
	})
}

func (a *App) runToolkitJWT() {
	s := &a.tools.JWT
	info, err := toolkit.DecodeJWT(s.Input, toolNow())
	if err != nil {
		s.fail(err)
		return
	}
	s.succeed(formatJWTInfo(info))
}

func formatJWTInfo(info toolkit.JWTInfo) string {
	var b strings.Builder
	alg := info.Algorithm
	if alg == "" {
		alg = "未声明"
	}
	fmt.Fprintf(&b, "算法: %s\n", alg)
	if info.HasExp {
		state := "未过期"
		if info.Expired {
			state = "已过期"
		}
		fmt.Fprintf(&b, "有效期: %s（%s）\n", info.ExpiresAt.Local().Format("2006-01-02 15:04:05 MST"), state)
	} else {
		b.WriteString("有效期: 未设置 exp\n")
	}
	b.WriteString("签名: 未校验（本工具只解析内容）\n\nHeader\n")
	b.WriteString(info.Header)
	b.WriteString("\n\nPayload\n")
	b.WriteString(info.Payload)
	return b.String()
}
