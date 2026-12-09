package view

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// collectionsPage：集合树 + 请求标签栏 + 请求/响应分割。
func (a *App) collectionsPage(c *ui.Context) {
	ui.Split(c, &a.sideW, func() { a.sidebar(c) }, func() { a.workspaceArea(c) }).
		SplitLimits(ui.SplitLimits{FirstMin: 150, FirstMax: 260}).Fill()
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(8, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconPlus, "新建集合").Clicked() {
				a.newGroup()
			}
			ui.SearchField(c, &a.query).Grow(1).Placeholder("搜索")
		})
		ui.Scroll(c).Grow(1).Padding(4).Children(func() {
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
	row := ui.Row(c).Height(24).Gap(4).AlignItems(ui.Center).Radius(4)
	if depth > 0 {
		row.Children(func() { ui.Row(c).Width(float32(depth) * 12) })
	}
	row.Padding(2, 6)

	if n.IsGroup() {
		open := a.open[n.ID]
		row.Children(func() {
			if open {
				ui.Icon(c, iconChev).Size(12, 12).TextColor(t.TextMuted)
			} else {
				ui.Icon(c, iconChevR).Size(12, 12).TextColor(t.TextMuted)
			}
			ui.Icon(c, iconFolder).Size(13, 13).TextColor(t.TextMuted)
			ui.Text(c, n.Name).FontSize(12).SingleLine()
		})
		if row.Clicked() {
			a.open[n.ID] = !open
		}
		return
	}

	row.Children(func() {
		ui.Row(c).Width(12)
		methodBadge(c, n.Data.Method)
		label := n.Data.Name
		color := t.Text
		if a.Cur() != nil && a.Cur().Req != nil && a.Cur().Req.ID == n.Data.ID {
			color = t.Accent
			row.Background(t.SurfacePressed)
		}
		ui.Text(c, label).FontSize(12).TextColor(color).SingleLine()
	})
	if row.Clicked() {
		a.OpenRequest(n.Data)
	}
}

// workspaceArea：请求标签栏 + 请求/响应。
func (a *App) workspaceArea(c *ui.Context) {
	if len(a.tabs) == 0 {
		a.emptyState(c)
		return
	}
	ui.Column(c).Fill().Children(func() {
		a.tabBar(c)
		ui.SplitVerticalPercent(c, &a.editorPct,
			func() { a.requestPane(c) },
			func() { a.responsePane(c) },
		).Grow(1)
	})
}

// tabBar：已打开请求的标签，带关闭按钮。
func (a *App) tabBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(34).Gap(2).Padding(0, 6).AlignItems(ui.Center).
		Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		// 右键菜单里的选择只记下来，等循环结束再动 a.tabs，避免遍历中改切片。
		closeThis, closeOthersAt, closeRightAt, closeAll := -1, -1, -1, false

		for i, tab := range a.tabs {
			i, tab := i, tab
			item := ui.Row(c).Height(26).Gap(6).Padding(0, 8).Radius(5).AlignItems(ui.Center)
			if i == a.active {
				item.Background(t.Background)
			}
			// 关闭按钮只在鼠标停在标签上时构建：既省空间，也不干扰阅读。
			hovered := item.Hovered()
			closed := false
			item.Children(func() {
				methodBadge(c, tab.Method)
				ui.Text(c, tab.Title).FontSize(12).SingleLine()
				if hovered {
					if closeHit(c) {
						closed = true
					}
					return
				}
				ui.Row(c).Width(16)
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

		if iconButton(c, iconPlus, "新建请求").Clicked() {
			a.newRequest()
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

// newRequest 新建请求并同时写入第一个集合（没有集合则建一个）。
func (a *App) newRequest() {
	req := &model.Request{
		ID:       fmt.Sprintf("req-%d", len(a.tabs)+1),
		Name:     "新建请求",
		Method:   "GET",
		URL:      "https://httpbingo.org/get",
		BodyType: "none",
	}
	var target *model.Node
	a.ws.Walk(func(n *model.Node) {
		if target == nil && n.IsGroup() {
			target = n
		}
	})
	if target == nil {
		target = a.newGroup()
	}
	target.Children = append(target.Children, &model.Node{Type: "request", Data: req})
	a.dirty = true
	a.OpenRequest(req)
}

// newGroup 新建顶层集合。
func (a *App) newGroup() *model.Node {
	g := &model.Node{Type: "group", ID: fmt.Sprintf("group-%d", len(a.ws.Collections)+1), Name: "新建集合"}
	a.ws.Collections = append(a.ws.Collections, g)
	a.open[g.ID] = true
	a.dirty = true
	return g
}
