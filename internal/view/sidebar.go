package view

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/exporter"
	"easy-postman-go/internal/model"
)

// collectionsPage：集合树 + 请求标签栏 + 请求/响应分割。
func (a *App) collectionsPage(c *ui.Context) {
	if a.sideHidden {
		a.workspaceArea(c)
		return
	}
	ui.Split(c, &a.sideW, func() { a.sidebar(c) }, func() { a.workspaceArea(c) }).
		SplitLimits(ui.SplitLimits{FirstMin: 150, FirstMax: 260}).Label("主分割").Fill().MinHeight(0)
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		// 头部只留「新建集合」+ 搜索框：导入导出不是高频操作，统一收进设置里，
		// 否则两个图标会把搜索框挤窄。
		ui.Row(c).Height(headerRowH).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconPlus, "新建集合").Clicked() {
				a.newGroup()
			}
			ui.SearchField(c, &a.query).Label("搜索框").Grow(1).Placeholder("搜索")
		})
		// MinHeight(0) 是 flex 滚动容器的必需项：否则集合变多时 Scroll 的最小内容高度
		// 会把整个主分割撑高，进而把底部控制台压缩（实测 170 → 34）。
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(4).Children(func() {
			rows := a.flattenNodes()
			if len(rows) == 0 {
				ui.Text(c, "没有匹配的集合").FontSize(11).TextColor(t.TextMuted).Padding(10, 8)
			}
			for _, f := range rows {
				a.treeRow(c, f.node, f.depth)
			}
		})

	})
}

type flatNode struct {
	node  *model.Node
	depth int
}

// flattenNodes 把树按展开状态与搜索词摊平成行。
func (a *App) flattenNodes() []flatNode {
	q := strings.ToLower(strings.TrimSpace(a.query))
	var out []flatNode
	var walk func(nodes []*model.Node, depth int)
	walk = func(nodes []*model.Node, depth int) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			name := n.Name
			if n.IsRequest() {
				name = n.Data.Name
			}
			match := q == "" || strings.Contains(strings.ToLower(name), q)
			if match {
				out = append(out, flatNode{node: n, depth: depth})
			}
			// 搜索时强制展开，便于直接看到命中项。
			if n.IsGroup() && (q != "" || a.open[n.ID]) {
				walk(n.Children, depth+1)
			}
		}
	}
	walk(a.ws.Collections, 0)
	return out
}

func (a *App) treeRow(c *ui.Context, n *model.Node, depth int) {
	t := c.Theme()
	key := nodeKey(n)
	isGroup := n.IsGroup()

	selected := false
	if isGroup {
		selected = a.selectedGroup == n
	} else if cur := a.Cur(); cur != nil && cur.Req != nil {
		selected = cur.Req.ID == n.Data.ID
	}

	// 选中态是整行底色，与原版一致；行高 22，比原来的 24 更紧凑。
	row := ui.Row(c).Height(22).Gap(4).AlignItems(ui.Center)
	if selected {
		row.Background(selectionTint(t))
	}
	if depth > 0 {
		row.Children(func() { ui.Row(c).Width(float32(depth) * 12) })
	}
	row.Padding(2, 6)

	// 重命名：回车提交，或失去焦点提交——不再有确定/取消按钮。
	if a.renameKey == key {
		var input ui.Element
		row.Children(func() {
			input = ui.TextInput(c, &a.renameText).Label("重命名输入框").
				FontSize(12).Grow(1).AutoFocus()
		})
		if input.Focused() {
			a.renameSeen = true
		}
		if input.Submitted() || (a.renameSeen && !input.FocusWithin()) {
			a.CommitRename()
		}
		return
	}

	hovered := row.Hovered()

	if isGroup {
		open := a.open[n.ID]
		var toggle, addReq, del bool
		row.Children(func() {
			chev := ui.Row(c).Width(12).Height(12).Center()
			chev.Children(func() {
				if open {
					ui.Icon(c, iconChev).Size(11, 11).TextColor(t.TextMuted)
				} else {
					ui.Icon(c, iconChevR).Size(11, 11).TextColor(t.TextMuted)
				}
			})
			toggle = chev.Clicked()

			ui.Icon(c, iconFolder).Size(13, 13).TextColor(t.TextMuted)
			nameColor := t.Text
			if selected {
				nameColor = t.Accent
			}
			ui.Text(c, n.Name).FontSize(12).TextColor(nameColor).SingleLine()
			ui.Spacer(c)

			// 集合右侧快捷按钮：悬停或选中时出现。
			if hovered || selected {
				if tinyIconButton(c, iconPlus, "在此集合新建请求").Clicked() {
					addReq = true
				}
				if tinyIconButton(c, iconTrash, "删除集合").Clicked() {
					del = true
				}
			}
		})
		row.ContextMenu(func(m *ui.Menu) {
			if m.Item("新建请求").Chosen() {
				a.newRequestIn(n, true)
			}
			if m.Item("新建集合").Chosen() {
				a.newGroupIn(n)
			}
			m.Separator()
			if m.Item("导出集合（Postman v2.1）").Chosen() {
				a.exportForGroup(n)
			}
			m.Separator()
			if m.Item("重命名").Chosen() {
				a.StartRename(n, n.Name)
			}
			if m.Item("删除").Chosen() {
				a.RequestDelete(n)
			}
		})
		switch {
		case addReq:
			a.newRequestIn(n, true)
		case del:
			a.RequestDelete(n)
		case toggle:
			a.open[n.ID] = !open
			a.saveSettings()
		case row.Clicked():
			a.CommitRename()
			a.selectedGroup = n
			a.open[n.ID] = true
			a.saveSettings()
		}
		return
	}

	var del bool
	row.Children(func() {
		ui.Row(c).Width(12)
		methodBadge(c, n.Data.Method)
		color := t.Text
		if selected {
			color = t.Accent
		}
		ui.Text(c, n.Data.Name).FontSize(12).TextColor(color).SingleLine()
		ui.Spacer(c)
		if hovered {
			if tinyIconButton(c, iconTrash, "删除请求").Clicked() {
				del = true
			}
		}
	})
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("打开").Chosen() {
			a.OpenRequest(n.Data)
		}
		if m.Item("复制为 cURL").Chosen() {
			c.WriteClipboard(exporter.Curl(a.inheritedRequest(n.Data)))
			a.aboutMsg = "已复制 cURL 命令"
		}
		m.Separator()
		if m.Item("重命名").Chosen() {
			a.StartRename(n, n.Data.Name)
		}
		if m.Item("删除").Chosen() {
			a.RequestDelete(n)
		}
	})
	switch {
	case del:
		a.RequestDelete(n)
	case row.Clicked():
		a.CommitRename()
		a.OpenRequest(n.Data)
	}
}

// workspaceArea：请求标签栏 + 请求/响应。
func (a *App) workspaceArea(c *ui.Context) {
	if len(a.tabs) == 0 {
		a.emptyState(c)
		return
	}
	ui.Column(c).Fill().Label("请求工作区").Children(func() {
		a.tabBar(c)
		if a.layoutSide {
			ui.SplitPercent(c, &a.reqPercent,
				func() { a.requestPane(c) },
				func() { a.responsePane(c) },
			).Grow(1)
			return
		}
		ui.SplitVerticalPercent(c, &a.editorPct,
			func() { a.requestPane(c) },
			func() { a.responsePane(c) },
		).Grow(1)
	})
}

// tabBar：已打开请求的标签，带关闭按钮；标签区可横向滚动，右侧下拉列出全部标签 + 新建请求。
func (a *App) tabBar(c *ui.Context) {
	t := c.Theme()
	// active 变化（下拉选择 / 新建 / 关闭）时把选中标签自动滚入可视区。
	if a.active != a.tabSeen {
		a.tabSeen = a.active
		a.tabScrollPending = true
	}
	ui.Row(c).Height(headerRowH).Gap(2).Padding(0, 6).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		// 标签区可横向滚动但不显示滚动条：标签再多也不压缩「方法 + 名称」，
		// 靠右侧下拉切换后自动滚到对应位置。
		ui.ScrollHorizontal(c).Grow(1).Height(headerRowH).AlignItems(ui.Center).
			Scrollbars(false).Label("标签滚动区").Children(func() {
			ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
				// 右键菜单里的选择只记下来，等循环结束再动 a.tabs，避免遍历中改切片。
				closeThis, closeOthersAt, closeRightAt, closeAll := -1, -1, -1, false

				for i, tab := range a.tabs {
					i, tab := i, tab
					// Label 只用于无障碍与测试定位（"标签:<标题>"），不参与绘制。
					item := ui.Row(c).Height(26).Gap(6).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Label("标签:" + tab.Title)
					active := i == a.active
					if active {
						// 选中态：强调色 tint 底 + 底部强调线 + 名称加粗；暗色模式下与 Surface 对比明显。
						item.Background(selectionTint(t)).
							BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
						if a.tabScrollPending {
							item.ScrollIntoView(ui.ScrollIntoViewOptions{
								Block: ui.ScrollCenter, Inline: ui.ScrollCenter,
							})
						}
					}
					// 关闭按钮只在鼠标停在标签上时构建：既省空间，也不干扰阅读。
					hovered := item.Hovered()
					if hovered && !active {
						item.Background(t.SurfaceHover)
					}
					closed := false
					item.Children(func() {
						methodBadge(c, tab.Method)
						name := ui.Text(c, tab.Title).FontSize(12).SingleLine()
						if active {
							name.Bold()
						}
						if hovered {
							if closeHit(c) {
								closed = true
							}
							return
						}
						// 未悬停时：有未保存改动显示小圆点，否则留白占位。
						ui.Row(c).Width(16).Height(16).Center().Label("未保存").Children(func() {
							if tab.isDirty() {
								ui.Row(c).Width(6).Height(6).Radius(3).Background(t.Accent)
							}
						})
					})
					item.ContextMenu(func(m *ui.Menu) {
						if m.Item("关闭").Chosen() {
							closeThis = i
						}
						if m.Item("关闭其他").Disabled(len(a.tabs) <= 1).Chosen() {
							closeOthersAt = i
						}
						if m.Item("关闭右侧").Disabled(i >= len(a.tabs)-1).Chosen() {
							closeRightAt = i
						}
						m.Separator()
						if m.Item("关闭所有").Chosen() {
							closeAll = true
						}
					})

					if closed {
						closeThis = i
						continue
					}
					if item.Clicked() && i != a.active {
						a.active = i
					}
				}
				switch {
				case closeAll:
					a.closeAllTabs()
				case closeOthersAt >= 0:
					a.closeOthers(closeOthersAt)
				case closeRightAt >= 0:
					a.closeRight(closeRightAt)
				case closeThis >= 0:
					a.CloseTab(closeThis)
				}
				a.tabScrollPending = false
			})
		})

		// 右侧下拉箭头：列出全部标签（点击切换），最下面「新建请求」。
		menu := ui.Button(c, "").Label("标签列表").Tooltip("全部标签").
			Width(24).Height(24).Padding(0, 0).Center()
		menu.Children(func() {
			ui.Icon(c, iconChev).Size(12, 12).TextColor(t.TextMuted)
		})
		if menu.Clicked() {
			a.tabMenuOpen = !a.tabMenuOpen
		}
		ui.Popover(c, menu, &a.tabMenuOpen, func() { a.tabMenuPanel(c) })
	})
}

// tabMenuPanel 是标签栏右侧的下拉面板：列出全部标签（点击切换），底部「新建请求」。
// 悬停项用强调色底 + 反色文字，比较醒目。
func (a *App) tabMenuPanel(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(280).Padding(6).Gap(2).Children(func() {
		for i, tab := range a.tabs {
			i, tab := i, tab
			entry := ui.Row(c).Height(28).Padding(0, 8).Gap(6).AlignItems(ui.Center).Radius(5).
				Label("下拉标签:" + tab.Title)
			if i == a.active {
				entry.Background(t.SurfacePressed)
			}
			hovered := entry.Hovered()
			if hovered {
				entry.Background(t.Accent)
			}
			entry.Children(func() {
				if hovered {
					methodBadgeColor(c, tab.Method, t.AccentText)
					ui.Text(c, tab.Title).FontSize(12).SingleLine().TextColor(t.AccentText)
					return
				}
				methodBadge(c, tab.Method)
				ui.Text(c, tab.Title).FontSize(12).SingleLine()
			})
			if entry.Clicked() {
				a.active = i
				a.tabMenuOpen = false
			}
		}
		ui.Divider(c)
		entry := ui.Row(c).Height(28).Padding(0, 8).Gap(6).AlignItems(ui.Center).Radius(5).
			Label("下拉新建请求")
		hovered := entry.Hovered()
		if hovered {
			entry.Background(t.Accent)
		}
		entry.Children(func() {
			iconColor, textColor := t.TextMuted, t.Text
			if hovered {
				iconColor, textColor = t.AccentText, t.AccentText
			}
			ui.Icon(c, iconPlus).Size(12, 12).TextColor(iconColor)
			ui.Text(c, "新建请求").FontSize(12).TextColor(textColor)
		})
		if entry.Clicked() {
			a.tabMenuOpen = false
			a.newRequestForSelection()
		}
	})
}

func (a *App) emptyState(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(10).Children(func() {
		ui.Icon(c, iconGrid).Size(38, 38).TextColor(t.TextMuted)
		ui.Text(c, "从左侧选择一个请求，或新建一个").FontSize(13).TextColor(t.TextMuted)
	})
}

// newID 生成稳定唯一的节点 ID（毫秒级时间戳足够，避免按数量计数重复）。
var idSeq atomic.Uint64

func newID(prefix string) string {
	// Windows 上的时钟粒度可能较粗，同一毫秒连点添加多个请求 / 用户组时会拿到
	// 相同时间戳。加进程内序号保证 ID 唯一，否则场景树按 ID 选中会把多个节点
	// 同时高亮（选择 A 变成选中 A、B）。
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), idSeq.Add(1))
}

// newRequest 在第一个集合里新建请求（没有集合就先建一个）。
func (a *App) newRequest() {
	var target *model.Node
	a.ws.Walk(func(n *model.Node) {
		if target == nil && n.IsGroup() {
			target = n
		}
	})
	if target == nil {
		target = a.newGroup()
	}
	a.newRequestIn(target, false)
}

// newRequestIn 在指定集合里新建请求，并立即进入重命名，省一次右键。
func (a *App) newRequestIn(group *model.Node, startRename bool) {
	req := &model.Request{
		ID:       newID("req"),
		Name:     "新建请求",
		Method:   "GET",
		URL:      "https://httpbingo.org/get",
		BodyType: "none",
	}
	node := &model.Node{Type: "request", Data: req}
	group.Children = append(group.Children, node)
	if group.ID != "" {
		a.open[group.ID] = true
		a.saveSettings()
	}
	a.dirty = true
	a.persistStructure()
	a.OpenRequest(req)
	if startRename {
		a.StartRename(node, req.Name)
	}
}

// newGroupIn 在指定集合下新建子集合，并立即进入重命名。
func (a *App) newGroupIn(parent *model.Node) {
	g := &model.Node{Type: "group", ID: newID("group"), Name: "新建集合"}
	parent.Children = append(parent.Children, g)
	if parent.ID != "" {
		a.open[parent.ID] = true
		a.saveSettings()
	}
	a.dirty = true
	a.persistStructure()
	a.StartRename(g, g.Name)
}

// newGroup 新建顶层集合。
func (a *App) newGroup() *model.Node {
	g := &model.Node{Type: "group", ID: newID("group"), Name: "新建集合"}
	a.ws.Collections = append(a.ws.Collections, g)
	a.open[g.ID] = true
	a.saveSettings()
	a.dirty = true
	a.persistStructure()
	return g
}
