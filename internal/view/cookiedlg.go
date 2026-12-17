package view

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/cookies"
)

// cookieForm 是「新增 / 编辑」表单的草稿。
type cookieForm struct {
	Name, Value, Domain, Path, Expires string
	Secure                             bool
}

func (v CookieView) key() string { return v.Name + "|" + v.Domain + "|" + v.Path }

// cookieManagerDialog 是可编辑的 Cookie 管理器：搜索 + 工具栏 + 表单 + 列表。
func (a *App) cookieManagerDialog(c *ui.Context) {
	t := c.Theme()
	all := a.currentCookies()
	matched := make([]CookieView, 0, len(all))
	for _, ck := range all {
		q := strings.ToLower(a.cookiesQuery)
		if q == "" || strings.Contains(strings.ToLower(ck.Name), q) ||
			strings.Contains(strings.ToLower(ck.Value), q) ||
			strings.Contains(strings.ToLower(ck.Domain), q) {
			matched = append(matched, ck)
		}
	}

	ui.DialogBase(c, &a.cookiesOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(760).Height(520).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				// 标题栏
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "Cookie 管理器").FontSize(13).Bold()
					ui.Text(c, fmt.Sprintf("%d 条", len(all))).FontSize(10).TextColor(t.TextMuted)
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭 Cookie", 24, 13) {
						a.cookiesOpen = false
					}
				})

				// 工具栏：新增 / 编辑 / 删除 / 刷新 / 复制 / 清空
				ui.Row(c).Height(44).Padding(0, 14).Gap(8).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.SearchField(c, &a.cookiesQuery).Label("搜索 Cookie").
						Placeholder("搜索 Cookie（名称/值/域名）").Width(230)
					ui.Spacer(c)
					if plainIconButton(c, iconPlus, "新增 Cookie", 26, 15) {
						a.startNewCookie()
					}
					if plainIconButton(c, iconEdit, "编辑 Cookie", 26, 15) {
						a.editSelectedCookie()
					}
					if plainIconButton(c, iconTrash, "删除 Cookie", 26, 15) {
						a.deleteSelectedCookie()
					}
					if plainIconButton(c, iconRefresh, "刷新", 26, 15) {
						a.cookiesRefresh++
					}
					if plainIconButton(c, iconCopy, "复制全部", 26, 15) {
						c.WriteClipboard(a.cookiesAsHeader(all))
					}
					if ui.Button(c, "清空").FontSize(11).Clicked() {
						a.cookieConfirmClear = true
					}
				})

				// 编辑表单（仅新增/编辑时展开）
				if a.cookieEditKey != "" {
					a.cookieFormPane(c)
				}

				if len(matched) == 0 {
					ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Icon(c, iconCookie).Size(56, 56).TextColor(t.TextMuted)
						ui.Text(c, "暂无 Cookie").FontSize(13).Bold().TextColor(t.TextMuted)
						ui.Text(c, "发送请求后自动保存，也可以点「新增 Cookie」手动添加").
							FontSize(11).TextColor(t.TextMuted)
					})
				} else {
					// 表头与行用同一套列宽：值列自适应，其余固定；过期时间精确到秒，Secure 单独一列。
					const (
						ckNameW    float32 = 110
						ckDomainW  float32 = 120
						ckPathW    float32 = 45
						ckExpiresW float32 = 150
						ckSecureW  float32 = 44
					)
					ui.Row(c).Height(28).Padding(0, 26).Gap(8).AlignItems(ui.Center).
						BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
						ui.Text(c, "名称").FontSize(10).TextColor(t.TextMuted).Width(ckNameW)
						ui.Text(c, "值").FontSize(10).TextColor(t.TextMuted).Grow(1)
						ui.Text(c, "域名").FontSize(10).TextColor(t.TextMuted).Width(ckDomainW)
						ui.Text(c, "路径").FontSize(10).TextColor(t.TextMuted).Width(ckPathW)
						ui.Text(c, "过期时间").FontSize(10).TextColor(t.TextMuted).Width(ckExpiresW)
						ui.Text(c, "HTTPS").FontSize(10).TextColor(t.TextMuted).Width(ckSecureW)
					})
					// Scroll 默认垂直居中，Justify(Start) 让列表贴顶。
					ui.Scroll(c).Grow(1).MinHeight(0).Justify(ui.Start).Padding(10, 16).Children(func() {
						ui.Column(c).Gap(6).Children(func() {
							for _, ck := range matched {
								ck := ck
								row := ui.Row(c).Height(32).Padding(0, 10).Radius(6).Gap(8).
									AlignItems(ui.Center).Background(t.Surface).Label("Cookie:" + ck.Name)
								if a.cookieSel == ck.key() {
									row.Background(selectionTint(t))
								}
								row.Children(func() {
									ui.Text(c, ck.Name).FontSize(12).Width(ckNameW).SingleLine().Tooltip(ck.Name)
									ui.Text(c, ck.Value).FontSize(12).Grow(1).SingleLine().Tooltip(ck.Value)
									ui.Text(c, ck.Domain).FontSize(11).TextColor(t.TextMuted).Width(ckDomainW).SingleLine().Tooltip(ck.Domain)
									ui.Text(c, ck.Path).FontSize(11).TextColor(t.TextMuted).Width(ckPathW).SingleLine().Tooltip(ck.Path)
									exp := cookieExpiresLabel(ck)
									ui.Row(c).Width(ckExpiresW).AlignItems(ui.Center).
										Label("Cookie过期:" + ck.Name).Children(func() {
										ui.Text(c, exp).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(exp)
									})
									ui.Row(c).Width(ckSecureW).AlignItems(ui.Center).
										Label("Cookie安全:" + ck.Name).Children(func() {
										ui.Text(c, boolText(ck.Secure)).FontSize(11)
									})
								})
								if row.Clicked() {
									a.cookieSel = ck.key()
								}
							}
						})
					})
				}

				// 底部状态
				ui.Row(c).Height(30).Padding(0, 14).AlignItems(ui.Center).
					BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
					msg := a.cookieMsg
					if msg == "" {
						msg = a.cookieWarn
					}
					if msg == "" && a.cookieStore != nil {
						msg = "文件：" + a.cookieStore.Path()
					}
					ui.Text(c, msg).FontSize(10).TextColor(t.TextMuted).SingleLine()
				})
			})
	})
}

// cookieFormPane 是新增 / 编辑的表单区。
func (a *App) cookieFormPane(c *ui.Context) {
	t := c.Theme()
	title := "新增 Cookie"
	if a.cookieEditKey != "new" {
		title = "编辑 Cookie"
	}
	ui.Column(c).Padding(10, 14).Gap(8).Background(t.Background).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(12).Bold()
			ui.Spacer(c)
			if ui.Button(c, "取消").FontSize(11).Clicked() {
				a.cancelCookieEdit()
			}
			if ui.PrimaryButton(c, "保存").FontSize(11).Clicked() {
				a.saveCookieForm()
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "名称").FontSize(11).Width(40)
			ui.TextInput(c, &a.cookieForm.Name).Label("Cookie 名称").Width(170).FontSize(11)
			ui.Text(c, "值").FontSize(11).Width(24)
			ui.TextInput(c, &a.cookieForm.Value).Label("Cookie 值").Grow(1).FontSize(11)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "域名").FontSize(11).Width(40)
			ui.TextInput(c, &a.cookieForm.Domain).Label("Cookie 域名").Width(170).FontSize(11)
			ui.Text(c, "路径").FontSize(11).Width(24)
			ui.TextInput(c, &a.cookieForm.Path).Label("Cookie 路径").Width(80).FontSize(11)
			ui.Text(c, "过期").FontSize(11).Width(24)
			ui.TextInput(c, &a.cookieForm.Expires).Label("Cookie 过期").Grow(1).
				FontSize(11).Placeholder("留空 = 不过期")
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c, &a.cookieForm.Secure, "仅 HTTPS")
			ui.Text(c, "过期时间支持 2026-12-31 23:59:59、2026-12-31 或 RFC3339，留空表示不过期").
				FontSize(10).TextColor(t.TextMuted)
		})
	})
}

func (a *App) selectedCookie() (CookieView, bool) {
	if a.cookieSel == "" {
		return CookieView{}, false
	}
	for _, v := range a.currentCookies() {
		if v.key() == a.cookieSel {
			return v, true
		}
	}
	return CookieView{}, false
}

// suggestCookieDomain 从当前标签的实际 URL（变量替换后）推断域名，方便手动新增。
func (a *App) suggestCookieDomain() string {
	if tab := a.Cur(); tab != nil {
		if u, err := url.Parse(a.displayURL(tab)); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	return ""
}

func (a *App) startNewCookie() {
	a.cookieForm = cookieForm{Path: "/", Domain: a.suggestCookieDomain()}
	a.cookieEditKey = "new"
	a.cookieMsg = ""
}

func (a *App) editSelectedCookie() {
	v, ok := a.selectedCookie()
	if !ok {
		a.cookieMsg = "请先选择一条 Cookie"
		return
	}
	a.cookieForm = cookieForm{
		Name: v.Name, Value: v.Value, Domain: v.Domain, Path: v.Path, Secure: v.Secure,
	}
	if !v.Expires.IsZero() {
		a.cookieForm.Expires = v.Expires.Local().Format("2006-01-02 15:04:05")
	}
	a.cookieEditKey = v.key()
	a.cookieMsg = ""
}

func (a *App) cancelCookieEdit() {
	a.cookieEditKey = ""
	a.cookieMsg = ""
}

func (a *App) deleteSelectedCookie() {
	v, ok := a.selectedCookie()
	if !ok {
		a.cookieMsg = "请先选择一条 Cookie"
		return
	}
	a.deleteCookie(v)
}

func (a *App) deleteCookie(v CookieView) {
	if a.cookieStore == nil {
		return
	}
	if _, err := a.cookieStore.Delete(v.Name, v.Domain, v.Path); err != nil {
		a.cookieMsg = "删除失败：" + err.Error()
		return
	}
	if a.cookieSel == v.key() {
		a.cookieSel = ""
	}
	if a.cookieEditKey == v.key() {
		a.cookieEditKey = ""
	}
	a.cookieMsg = "已删除 Cookie"
}

// cookieExpiresLabel 返回列表里的过期时间展示：会话 / 不过期 / 本地时间（精确到秒）。
func cookieExpiresLabel(v CookieView) string {
	if v.Session {
		return "会话"
	}
	if v.Expires.IsZero() {
		return "不过期"
	}
	return v.Expires.Local().Format("2006-01-02 15:04:05")
}

// saveCookieForm 校验并写入 store；编辑时先删旧条目，再以新值覆盖。
func (a *App) saveCookieForm() {
	if a.cookieStore == nil {
		a.cookieMsg = "Cookie 存储未就绪"
		return
	}
	f := a.cookieForm
	name := strings.TrimSpace(f.Name)
	domain := strings.TrimSpace(f.Domain)
	if name == "" {
		a.cookieMsg = "名称不能为空"
		return
	}
	if domain == "" {
		domain = a.suggestCookieDomain()
	}
	if domain == "" {
		a.cookieMsg = "域名不能为空（如 example.com）"
		return
	}
	path := strings.TrimSpace(f.Path)
	if path == "" {
		path = "/"
	}
	var exp time.Time
	if s := strings.TrimSpace(f.Expires); s != "" {
		if v, err := time.Parse(time.RFC3339, s); err == nil {
			exp = v
		} else if v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local); err == nil {
			exp = v
		} else if v, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
			exp = v
		}
		if exp.IsZero() {
			a.cookieMsg = "过期时间格式不对，请用 2026-12-31 23:59:59、2026-12-31 或 RFC3339"
			return
		}
		if !exp.After(time.Now()) {
			a.cookieMsg = "过期时间必须晚于当前时间"
			return
		}
	}

	if a.cookieEditKey != "" && a.cookieEditKey != "new" {
		parts := strings.SplitN(a.cookieEditKey, "|", 3)
		if len(parts) == 3 {
			_, _ = a.cookieStore.Delete(parts[0], parts[1], parts[2])
		}
	}
	if err := a.cookieStore.Add(cookies.Entry{
		Name: name, Value: f.Value, Domain: domain, Path: path,
		Expires: exp, Secure: f.Secure,
	}); err != nil {
		a.cookieMsg = "保存失败：" + err.Error()
		return
	}
	// store 会规范化 domain/path，选中态直接清空，避免出现对不上的 key。
	a.cookieSel = ""
	a.cookieEditKey = ""
	a.cookieMsg = "已保存 Cookie"
}

// cookieConfirmDialog 处理「清空」的二次确认。
func (a *App) cookieConfirmDialog(c *ui.Context) {
	if !a.cookieConfirmClear {
		return
	}
	switch ui.AlertDialog(c, &a.cookieConfirmClear, "请确认",
		"确定清空全部 Cookie？此操作无法撤销。", "取消", "确定") {
	case 1:
		if a.cookieStore != nil {
			_ = a.cookieStore.Clear()
		}
		a.cookieSel, a.cookieEditKey, a.cookieMsg = "", "", "已清空全部 Cookie"
	}
}
