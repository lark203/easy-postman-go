package view

import (
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/exporter"
	"easy-postman-go/internal/model"
)

var (
	exportTargets = []string{"选中集合", "全部集合", "全部环境变量", "当前环境变量", "全局变量", "当前请求"}
	exportFormats = []string{"Postman v2.1", "EasyPostman 原生", "cURL"}
)

// exportDialog 是「导出」弹窗：选目标与格式 → 生成文本 → 复制到剪贴板或保存到文件。
func (a *App) exportDialog(c *ui.Context) {
	t := c.Theme()
	if !a.exportOpen {
		return
	}

	ui.DialogBase(c, &a.exportOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(720).Height(560).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "导出集合 / 环境变量 / 全局变量 / cURL").FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭导出", 24, 13) {
						a.exportOpen = false
					}
				})

				ui.Column(c).Grow(1).Padding(14, 16).Gap(10).Children(func() {
					ui.Text(c, "选择要导出的内容与格式，点「生成」后可复制到剪贴板或保存到文件。").
						FontSize(11).TextColor(t.TextMuted)
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "目标").FontSize(11).TextColor(t.TextMuted)
						ui.Select(c, &a.exportTarget, exportTargets).Width(140)
						ui.Text(c, "格式").FontSize(11).TextColor(t.TextMuted)
						ui.Select(c, &a.exportFormat, exportFormats).Width(160)
						ui.Spacer(c)
						if ui.PrimaryButton(c, "生成").FontSize(12).Clicked() {
							a.generateExport()
						}
					})

					ui.Row(c).Grow(1).FillWidth().Background(t.Background).
						BorderWidth(1).BorderColor(t.Border).Radius(6).Padding(2).
						Children(func() {
							ui.TextAreaBase(c, &a.exportText).Lines(10, 16).
								Label("导出内容").Font("monospace").FontSize(11).Fill()
						})
					if a.exportErr != "" {
						ui.Text(c, "导出失败："+a.exportErr).FontSize(11).
							TextColor(t.Danger).SingleLine()
					}
					if a.exportMsg != "" {
						ui.Text(c, a.exportMsg).FontSize(11).TextColor(t.Accent).SingleLine()
					}
				})

				ui.Row(c).Height(56).Padding(0, 14).Gap(10).AlignItems(ui.Center).
					Justify(ui.End).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
					Children(func() {
						if ui.Button(c, "复制到剪贴板").FontSize(12).Clicked() {
							if strings.TrimSpace(a.exportText) == "" {
								a.exportErr = "请先点「生成」"
							} else {
								c.WriteClipboard(a.exportText)
								a.exportErr = ""
								a.exportMsg = "已复制到剪贴板"
							}
						}
						if ui.PrimaryButton(c, "保存到文件…").FontSize(12).Clicked() {
							a.saveExportToFile()
						}
						if ui.Button(c, "关闭").FontSize(12).Clicked() {
							a.exportOpen = false
						}
					})
			})
	})
}

// generateExport 按「目标 × 格式」生成导出文本。不支持的组合给出明确提示。
func (a *App) generateExport() {
	a.exportErr, a.exportMsg, a.exportFile, a.exportText = "", "", "", ""
	var (
		buf []byte
		err error
	)

	switch a.exportTarget {
	case "选中集合":
		n := a.selectedGroup
		if n == nil && len(a.ws.Collections) > 0 {
			n = a.ws.Collections[0]
		}
		if n == nil || !n.IsGroup() {
			a.exportErr = "没有选中的集合"
			return
		}
		switch a.exportFormat {
		case "Postman v2.1":
			buf, _, err = exporter.Collection(n)
			a.exportFile = fileSafe(n.Name) + ".postman_collection.json"
		case "EasyPostman 原生":
			buf, err = exporter.Collections([]*model.Node{n})
			a.exportFile = fileSafe(n.Name) + ".collections.json"
		default:
			a.exportErr = "集合不能用 cURL 格式导出，请把目标改成「当前请求」"
			return
		}

	case "全部集合":
		switch a.exportFormat {
		case "Postman v2.1":
			if len(a.ws.Collections) != 1 {
				a.exportErr = "Postman v2.1 一次只能导出一个集合，请把目标改成「选中集合」"
				return
			}
			buf, _, err = exporter.Collection(a.ws.Collections[0])
			a.exportFile = "collections.postman_collection.json"
		case "EasyPostman 原生":
			buf, err = exporter.Collections(a.ws.Collections)
			a.exportFile = "collections.json"
		default:
			a.exportErr = "集合不能用 cURL 格式导出，请把目标改成「当前请求」"
			return
		}

	case "全部环境变量":
		switch a.exportFormat {
		case "Postman v2.1":
			if len(a.ws.Environments) == 0 {
				a.exportErr = "工作区里没有环境"
				return
			}
			if len(a.ws.Environments) > 1 {
				a.exportErr = "Postman v2.1 一次只能导出一个环境，请改用「当前环境变量」或「EasyPostman 原生」"
				return
			}
			buf, err = exporter.Environment(a.ws.Environments[0])
			a.exportFile = "environment.postman_environment.json"
		case "EasyPostman 原生":
			buf, err = exporter.Environments(a.ws.Environments)
			a.exportFile = "environments.json"
		default:
			a.exportErr = "环境变量不能用 cURL 格式导出"
			return
		}

	case "当前环境变量":
		env := a.activeEnvironment()
		if env == nil {
			a.exportErr = "工作区里没有激活的环境，请先在环境页设为当前环境"
			return
		}
		switch a.exportFormat {
		case "Postman v2.1":
			buf, err = exporter.Environment(*env)
			a.exportFile = fileSafe(env.Name) + ".postman_environment.json"
		case "EasyPostman 原生":
			buf, err = exporter.Environments([]model.Environment{*env})
			a.exportFile = fileSafe(env.Name) + ".environments.json"
		default:
			a.exportErr = "环境变量不能用 cURL 格式导出"
			return
		}

	case "全局变量":
		if len(a.gvars) == 0 {
			a.exportErr = "工作区里没有全局变量"
			return
		}
		switch a.exportFormat {
		case "Postman v2.1":
			buf, err = exporter.Globals(a.gvars)
			a.exportFile = "globals.postman_globals.json"
		case "EasyPostman 原生":
			buf, err = exporter.GlobalsEnvironments(a.gvars)
			a.exportFile = "globals.json"
		default:
			a.exportErr = "全局变量不能用 cURL 格式导出"
			return
		}

	case "当前请求":
		if a.exportFormat != "cURL" {
			a.exportErr = "当前请求只支持 cURL 格式"
			return
		}
		tab := a.Cur()
		if tab == nil {
			a.exportErr = "没有打开的请求"
			return
		}
		// 与实际发送一致：带上父集合的公共请求头 / 继承认证。
		buf = []byte(exporter.Curl(a.inheritedRequest(tab.modelRequest())))
		a.exportFile = "request-curl.sh"

	default:
		a.exportErr = "未知的导出目标"
		return
	}

	if err != nil {
		a.exportErr = err.Error()
		return
	}
	a.exportText = string(buf)
	a.exportMsg = "已生成，可复制或保存到文件"
}

// activeEnvironment 返回当前激活的环境；没有激活环境时返回 nil。
func (a *App) activeEnvironment() *model.Environment {
	for i := range a.ws.Environments {
		if a.ws.Environments[i].Active {
			return &a.ws.Environments[i]
		}
	}
	// 兼容只更新了界面 envName、尚未回写 Active 标记的调用方。
	for i := range a.ws.Environments {
		if a.envName != "" && a.envName != "无环境" && a.ws.Environments[i].Name == a.envName {
			return &a.ws.Environments[i]
		}
	}
	return nil
}

// openExportDialog 从设置里打开导出弹窗，并按当前选择预生成内容。
func (a *App) openExportDialog() {
	a.exportErr, a.exportMsg = "", ""
	a.exportOpen = true
	a.generateExport()
	a.settingsOpen = false
	a.settingsDraftInited = false
}

// saveExportFile 用系统保存对话框选路径。
// 写成变量是为了在测试里替换成固定路径，不弹真实对话框。
var saveExportFile = func(defaultName string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       "导出到文件",
		DefaultPath: defaultName,
		Filters: []mygo.FileFilter{
			{Name: "所有文件", Extensions: []string{"*"}},
		},
	})
}

// saveExportToFile 让用户选择保存位置后写入生成结果。
func (a *App) saveExportToFile() {
	if strings.TrimSpace(a.exportText) == "" {
		a.exportErr = "请先点「生成」"
		return
	}
	name := a.exportFile
	if name == "" {
		name = "export.txt"
	}
	path, err := saveExportFile(name)
	if err != nil {
		a.exportErr = "打开保存对话框失败：" + err.Error()
		return
	}
	if path == "" {
		return // 用户取消
	}
	if err := os.WriteFile(path, []byte(a.exportText), 0o644); err != nil {
		a.exportErr = "写盘失败：" + err.Error()
		return
	}
	a.exportErr = ""
	a.exportMsg = "已保存到 " + path
}

// exportForGroup 供集合树右键菜单调用：直接生成该集合的 Postman 导出并打开弹窗。
func (a *App) exportForGroup(n *model.Node) {
	a.selectedGroup = n
	a.exportTarget = "选中集合"
	a.exportFormat = "Postman v2.1"
	a.exportOpen = true
	a.generateExport()
}

// fileSafe 把集合名里的路径分隔符与保留字符换成下划线，避免写到工作区外。
func fileSafe(s string) string {
	repl := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_", "?", "_",
		"\"", "_", "<", "_", ">", "_", "|", "_",
	)
	s = repl.Replace(strings.TrimSpace(s))
	if s == "" {
		return "export"
	}
	return s
}
