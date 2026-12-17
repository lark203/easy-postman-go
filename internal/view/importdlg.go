package view

import (
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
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
		panel.Width(640).Height(520).Background(dialogSurface(t)).Radius(10).
			BorderWidth(1).BorderColor(t.Border).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Row(c).Height(40).Padding(0, 14).AlignItems(ui.Center).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, "导入集合 / 环境 / 变量").FontSize(13).Bold()
					ui.Spacer(c)
					if plainIconButton(c, iconClose, "关闭导入", 24, 13) {
						a.importOpen = false
					}
				})

				ui.Column(c).Grow(1).Padding(14, 16).Gap(10).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "把下面任意一种内容粘贴进来，或直接选择文件（重复内容会自动跳过）：").
							FontSize(11).TextColor(t.TextMuted).Grow(1)
						if ui.Button(c, "选择文件…").FontSize(11).Clicked() {
							a.pickImportFile()
						}
					})
					ui.Column(c).Gap(2).Children(func() {
						for _, line := range []string{
							"· EasyPostman 导出的集合（顶层是数组，元素含 type/id/children）",
							"· EasyPostman 导出的环境（顶层是数组，元素含 variableList）",
							"· 变量文件：Postman 全局变量（_postman_variable_scope=globals）、",
							"  EasyPostman 变量（变量数组 / {\"variables\":[...]} / 全局变量导出）",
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
					BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
					Children(func() {
						ui.Checkbox(c, &a.allowDupImport, "允许重复导入（创建副本）")
						ui.Spacer(c)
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
//
// 集合 / 环境默认按「ID 或内容指纹」判重并跳过，避免同一份文件反复导入产生副本；
// 勾选「允许重复导入」时恢复建副本行为（仍会换新 ID 防止撞车）。
// 全局变量按 key 合并：已有 key 更新为导入值，新 key 追加，相同内容跳过。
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

	// 已有集合：全树 ID（防撞车）+ 顶层集合内容指纹（判重）。
	existingIDs := map[string]bool{}
	a.ws.Walk(func(n *model.Node) {
		if n != nil {
			existingIDs[n.ID] = true
		}
	})
	existingFPs := map[string]bool{}
	for _, n := range a.ws.Collections {
		if fp := importer.FingerprintNode(n); fp != "" {
			existingFPs[fp] = true
		}
	}

	addedNodes, skippedNodes, changedNodes := 0, 0, 0
	var skippedColls []string
	for _, n := range res.Collections {
		fp := importer.FingerprintNode(n)
		if !a.allowDupImport {
			if existingIDs[n.ID] || (fp != "" && existingFPs[fp]) {
				skippedNodes++
				skippedColls = append(skippedColls, nodeDisplayName(n))
				if fp != "" && !existingFPs[fp] {
					changedNodes++ // 同 ID 但内容变了
				}
				continue
			}
		}
		if existingIDs[n.ID] {
			n.ID = newIDForImport(existingIDs)
		}
		existingIDs[n.ID] = true
		if fp != "" {
			existingFPs[fp] = true
		}
		a.ws.Collections = append(a.ws.Collections, n)
		addedNodes++
	}

	// 已有环境：ID + 「名称 → 指纹」。
	existingEnvIDs := map[string]bool{}
	envFPByName := map[string]string{}
	envNames := map[string]bool{}
	for _, e := range a.ws.Environments {
		existingEnvIDs[e.ID] = true
		envFPByName[e.Name] = importer.FingerprintEnvironment(e)
		envNames[e.Name] = true
	}

	addedEnvs, skippedEnvs, conflictEnvs := 0, 0, 0
	for _, e := range res.Environments {
		fp := importer.FingerprintEnvironment(e)
		if !a.allowDupImport {
			if existingEnvIDs[e.ID] {
				skippedEnvs++
				continue
			}
			if oldFP, ok := envFPByName[e.Name]; ok {
				skippedEnvs++
				if oldFP != fp {
					conflictEnvs++ // 同名但变量不同
				}
				continue
			}
		}
		if existingEnvIDs[e.ID] || envNames[e.Name] {
			e.Name = uniqueEnvName(e.Name, envNames)
		}
		e.Active = false // 不抢占当前环境
		existingEnvIDs[e.ID] = true
		envNames[e.Name] = true
		envFPByName[e.Name] = fp
		a.ws.Environments = append(a.ws.Environments, e)
		addedEnvs++
	}

	// 全局变量没有名称维度，按 key 合并到当前工作区全局变量。
	addedGlobals, updatedGlobals, skippedGlobals := 0, 0, 0
	if len(res.Globals) > 0 {
		globalIdx := make(map[string]int, len(a.gvars))
		for i, g := range a.gvars {
			if g.Key != "" {
				globalIdx[g.Key] = i
			}
		}
		for _, gv := range res.Globals {
			if strings.TrimSpace(gv.Key) == "" {
				continue
			}
			if idx, ok := globalIdx[gv.Key]; ok {
				if a.gvars[idx] == gv {
					skippedGlobals++
					continue
				}
				a.gvars[idx] = gv
				updatedGlobals++
				continue
			}
			globalIdx[gv.Key] = len(a.gvars)
			a.gvars = append(a.gvars, gv)
			addedGlobals++
		}
	}

	if addedNodes == 0 && addedEnvs == 0 && addedGlobals == 0 && updatedGlobals == 0 {
		if skippedNodes > 0 || skippedEnvs > 0 || skippedGlobals > 0 {
			// 全部重复不算导入失败：保留弹窗，让用户看到跳过明细。
			a.importMsg = "没有新内容：已跳过重复 " + skipSummary(skippedNodes, skippedEnvs, skippedGlobals)
			if s := namesPreview(skippedColls); s != "" {
				a.importMsg += "（" + s + "）"
			}
			if changedNodes > 0 {
				a.importMsg += "；其中 " + itoa(changedNodes) + " 个集合内容有变化，如需更新请先删除原集合"
			}
			if conflictEnvs > 0 {
				a.importMsg += "；其中 " + itoa(conflictEnvs) + " 个环境同名但内容不同，如需更新请先删除原环境"
			}
			return
		}
		a.importErr = "没有可导入的集合、环境或变量"
		return
	}
	if err := a.ws.Save(); err != nil {
		a.importErr = "写盘失败：" + err.Error()
		return
	}
	if (addedGlobals > 0 || updatedGlobals > 0) && a.gstore != nil {
		if err := a.gstore.Replace(a.gvars); err != nil {
			a.importErr = "全局变量写盘失败：" + err.Error()
			return
		}
	}
	a.dirty = true

	msg := "导入成功"
	if addedNodes > 0 {
		msg += " · 集合 " + itoa(addedNodes)
	}
	if addedEnvs > 0 {
		msg += " · 环境 " + itoa(addedEnvs)
	}
	if addedGlobals > 0 {
		msg += " · 全局变量新增 " + itoa(addedGlobals)
	}
	if updatedGlobals > 0 {
		msg += " · 全局变量更新 " + itoa(updatedGlobals)
	}
	if skippedNodes > 0 {
		msg += " · 跳过重复集合 " + itoa(skippedNodes)
	}
	if skippedEnvs > 0 {
		msg += " · 跳过重复环境 " + itoa(skippedEnvs)
	}
	if skippedGlobals > 0 {
		msg += " · 跳过相同全局变量 " + itoa(skippedGlobals)
	}
	if changedNodes > 0 {
		msg += "（" + itoa(changedNodes) + " 个集合内容有变化，如需更新请先删除原集合）"
	}
	if conflictEnvs > 0 {
		msg += "（" + itoa(conflictEnvs) + " 个环境同名但内容不同，如需更新请先删除原环境）"
	}
	if len(res.Warnings) > 0 {
		msg += "（" + itoa(len(res.Warnings)) + " 条提示）"
		if tab := a.Cur(); tab != nil {
			for _, w := range res.Warnings {
				a.log(tab, "导入提示："+w)
			}
		}
	}
	a.importMsg = msg + "，已写入工作区"
	a.importText = ""
	a.importOpen = false
}

// nodeDisplayName 取节点显示名（集合用 Name，请求用 Data.Name）。
func nodeDisplayName(n *model.Node) string {
	if n == nil {
		return ""
	}
	if n.IsRequest() && n.Data != nil && n.Data.Name != "" {
		return n.Data.Name
	}
	return n.Name
}

// uniqueEnvName 在已有名称集合里找一个不冲突的环境名。
func uniqueEnvName(name string, used map[string]bool) string {
	if !used[name] {
		return name
	}
	base := name + "（导入）"
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		candidate := base + "·" + itoa(i)
		if !used[candidate] {
			return candidate
		}
	}
}

func skipSummary(nodes, envs, globals int) string {
	var parts []string
	if nodes > 0 {
		parts = append(parts, "集合 "+itoa(nodes))
	}
	if envs > 0 {
		parts = append(parts, "环境 "+itoa(envs))
	}
	if globals > 0 {
		parts = append(parts, "全局变量 "+itoa(globals))
	}
	return strings.Join(parts, "、")
}

// namesPreview 最多列 3 个名称，超出用「等」。
func namesPreview(names []string) string {
	if len(names) == 0 {
		return ""
	}
	const max = 3
	out := strings.Join(names[:min(len(names), max)], "、")
	if len(names) > max {
		out += " 等"
	}
	return out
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

// openImportDialog 从设置里打开导入弹窗（设置随即收起）。
func (a *App) openImportDialog() {
	a.importErr, a.importMsg = "", ""
	a.importOpen = true
	a.settingsOpen = false
	a.settingsDraftInited = false
}

// openImportFile 用系统文件对话框选一个文件。
// 写成变量是为了在测试里替换成固定路径，不弹真实对话框。
var openImportFile = func() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "导入集合 / 环境 / 变量",
		Filters: []mygo.FileFilter{
			{Name: "集合 / 环境 / 变量 / HAR", Extensions: []string{"json", "har"}},
			{Name: "cURL 文本", Extensions: []string{"txt", "sh"}},
			{Name: "所有文件", Extensions: []string{"*"}},
		},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil // 用户取消
	}
	return paths[0], nil
}

// pickImportFile 选文件 → 读入 → 直接尝试导入。
// 失败时内容仍留在文本框里，便于检查或手工修正。
func (a *App) pickImportFile() {
	path, err := openImportFile()
	if err != nil {
		a.importErr = "选择文件失败：" + err.Error()
		return
	}
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.importErr = "读取文件失败：" + err.Error()
		return
	}
	a.importErr, a.importMsg = "", ""
	a.importText = string(data)
	a.doImport()
}
