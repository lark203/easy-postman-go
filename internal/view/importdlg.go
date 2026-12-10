package view

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/importer"
	"easy-postman-go/internal/model"
)

// importDialog 是「导入」弹窗：粘贴 JSON（EasyPostman 导出或 Postman v2.1）后写入工作区。
func (a *App) importDialog(c *ui.Context) {
	t := c.Theme()
	if !a.importOpen {
		return
	}

	ui.DialogBase(c, &a.importOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(640).Height(520).Background(t.Surface).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "导入集合 / 环境").FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭导入", 24, 13) {
						a.importOpen = false
					}
				})

				ui.Column(c).Grow(1).Padding(14, 16).Gap(10).Children(func() {
					ui.Text(c, "把下面任意一种内容粘贴进来：").
						FontSize(11).TextColor(t.TextMuted)
					ui.Column(c).Gap(2).Children(func() {
						for _, line := range []string{
							"· EasyPostman 导出的集合（顶层是数组，元素含 type/id/children）",
							"· EasyPostman 导出的环境（顶层是数组，元素含 variableList）",
						"· Postman Collection v2.1（含 info 与 item）",
						"· Postman 环境（含 name 与 values）",
						"· HAR 文件（浏览器导出，含 log.entries）",
						"· curl 命令（直接粘贴整条，支持引号与 \\ 续行）",
					} {
							ui.Text(c, line).FontSize(11).TextColor(t.TextMuted)
						}
					})
					// 输入框本身没有外观，套一层边框让它看起来像可编辑区域
					ui.Row(c).Grow(1).FillWidth().Background(t.Background).
						BorderWidth(1).BorderColor(t.Border).Radius(6).Padding(2).
						Children(func() {
							ui.TextAreaBase(c, &a.importText).Lines(9, 14).
								Label("导入内容").Font("monospace").FontSize(11).Fill()
						})
					if a.importErr != "" {
						ui.Text(c, "导入失败："+a.importErr).FontSize(11).
							TextColor(t.Danger).SingleLine()
					}
					if a.importMsg != "" {
						ui.Text(c, a.importMsg).FontSize(11).TextColor(t.Accent)
					}
				})

				ui.Row(c).Height(56).Padding(0, 14).Gap(10).AlignItems(ui.Center).
					Justify(ui.End).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
					Children(func() {
						if ui.Button(c, "取消").FontSize(12).Clicked() {
							a.importOpen = false
						}
						if ui.PrimaryButton(c, "导入").FontSize(12).Clicked() {
							a.doImport()
						}
					})
			})
	})
}

// doImport 解析输入并合并进工作区。
func (a *App) doImport() {
	a.importErr, a.importMsg = "", ""
	if strings.TrimSpace(a.importText) == "" {
		a.importErr = "内容为空"
		return
	}
	res, err := importer.Parse([]byte(a.importText))
	if err != nil {
		a.importErr = err.Error()
		return
	}

	addedNodes, addedEnvs := 0, 0
	existing := map[string]bool{}
	var collect func([]*model.Node)
	collect = func(ns []*model.Node) {
		for _, n := range ns {
			existing[n.ID] = true
			collect(n.Children)
		}
	}
	collect(a.ws.Collections)

	for _, n := range res.Collections {
		if existing[n.ID] {
			// 顶层同名/同 ID：换一个 ID 后追加，避免覆盖原集合
			n.ID = newIDForImport(existing)
		}
		existing[n.ID] = true
		a.ws.Collections = append(a.ws.Collections, n)
		addedNodes++
	}

	envNames := map[string]bool{}
	for _, e := range a.ws.Environments {
		envNames[e.Name] = true
	}
	for _, e := range res.Environments {
		if envNames[e.Name] {
			e.Name = e.Name + "（导入）"
		}
		envNames[e.Name] = true
		e.Active = false // 不抢占当前环境
		a.ws.Environments = append(a.ws.Environments, e)
		addedEnvs++
	}

	if addedNodes == 0 && addedEnvs == 0 {
		a.importErr = "没有可导入的集合或环境"
		return
	}
	if err := a.ws.Save(); err != nil {
		a.importErr = "写盘失败：" + err.Error()
		return
	}
	a.dirty = true

	msg := "导入成功"
	if addedNodes > 0 {
		msg += " · 集合 " + itoa(addedNodes)
	}
	if addedEnvs > 0 {
		msg += " · 环境 " + itoa(addedEnvs)
	}
	if len(res.Warnings) > 0 {
		msg += "（" + itoa(len(res.Warnings)) + " 条提示）"
		if tab := a.Cur(); tab != nil {
			for _, w := range res.Warnings {
				tab.Log = append(tab.Log, "导入提示："+w)
			}
		}
	}
	a.importMsg = msg + "，已写入工作区"
	a.importText = ""
	a.importOpen = false
}

// newIDForImport 生成一个不与 existing 冲突的 ID
func newIDForImport(existing map[string]bool) string {
	for {
		id := importer.NewID()
		if !existing[id] {
			return id
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
