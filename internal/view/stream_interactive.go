package view

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// streamInteractionBar 在 SSE / WebSocket 连接期间显示消息输入框。
// WebSocket 通过当前连接发送文本帧；SSE 是服务端单向流，消息会作为独立 HTTP POST 发到同一地址。
func (a *App) streamInteractionBar(c *ui.Context, tab *OpenTab) {
	t := c.Theme()
	hint := "输入消息，回车或点「发送消息」通过当前 WebSocket 连接发送"
	if tab.Protocol == "SSE" {
		hint = "SSE 为服务端单向推送；这里通过独立 HTTP POST 把消息发送到同一地址"
	}
	ui.Row(c).FillWidth().Padding(6, 10).Gap(8).AlignItems(ui.Center).Children(func() {
		in := ui.TextInput(c, &tab.streamInput).Label("流式消息输入框").FontSize(12).Grow(1).
			Placeholder(hint).Tooltip(hint)
		// 用户重新编辑后清除上一次发送结果/错误，让状态回到「待发送」。
		if in.Changed() && tab.streamInputMsg != "发送中…" {
			tab.streamInputMsg = ""
		}
		trimmed := strings.TrimSpace(tab.streamInput)
		status := tab.streamInputMsg
		switch {
		case status == "发送中…":
		case strings.HasPrefix(status, "发送失败"):
		case trimmed != "":
			status = "待发送"
		case status == "":
			status = "请输入消息"
		}
		sending := tab.streamInputMsg == "发送中…"
		if status != "" {
			ui.Text(c, status).FontSize(11).TextColor(t.TextMuted).
				SingleLine().MaxWidth(170).Tooltip(status)
		}
		btn := ui.PrimaryButton(c, "发送消息").FontSize(11)
		if tab.Canceled {
			btn.Disabled(true).Tooltip("正在取消")
		} else if tab.Protocol == "WebSocket" && tab.wsConn == nil {
			btn.Disabled(true).Tooltip("WebSocket 连接成功后可发送消息")
		} else if trimmed == "" {
			btn.Disabled(true).Tooltip("输入消息后才能发送")
		} else if sending {
			btn.Disabled(true).Tooltip("消息发送中")
		}
		if in.Submitted() || btn.Clicked() {
			a.sendStreamMessage(tab)
			c.Invalidate()
		}
	})
}

// sendStreamMessage 把交互输入框里的消息发给当前流式连接。
func (a *App) sendStreamMessage(tab *OpenTab) {
	if tab == nil || !tab.Sending {
		return
	}
	msg := tab.streamInput
	if strings.TrimSpace(msg) == "" {
		return
	}
	switch tab.Protocol {
	case "WebSocket":
		conn := tab.wsConn
		if conn == nil {
			tab.streamInputMsg = "WebSocket 尚未连接"
			return
		}
		tab.streamInputMsg = "发送中…"
		sent := msg
		seq := tab.sendSeq
		go func() {
			err := conn.Send(sent)
			a.uiUpdate(func() {
				if tab.sendSeq != seq {
					return
				}
				if err != nil {
					tab.streamInputMsg = "发送失败：" + err.Error()
					a.log(tab, "发送失败："+err.Error())
					appendWSLine(tab, tab.streamStarted, "发送失败："+err.Error())
					return
				}
				if tab.streamInput == sent {
					tab.streamInput = ""
				}
				tab.streamInputMsg = "已发送"
				a.log(tab, "→ "+sent)
				appendWSLine(tab, tab.streamStarted, "→ "+sent)
			})
		}()
	case "SSE":
		a.sendSSEInput(tab, msg)
	}
}

// sendSSEInput 把交互消息作为独立 HTTP POST 发往 SSE 的同一地址；
// SSE 流本身只能服务端→客户端，客户端消息由服务端通过该 POST 接收后再广播到事件流。
func (a *App) sendSSEInput(tab *OpenTab, msg string) {
	base := tab.modelRequest()
	req := a.inheritedRequest(base)
	if req == nil {
		req = base
	}
	req.Method = "POST"
	req.BodyType = "raw"
	req.BodyLang = "Text"
	req.Body = msg
	req.FormData = nil
	req.Urlencoded = nil
	removeHeader(&req.Headers, "Content-Type")
	req.Headers = append(req.Headers, model.KV{
		Enabled: true, Key: "Content-Type", Value: "text/plain; charset=utf-8",
	})
	vars := a.activeVariables()
	opts := a.optionsFor(tab)
	target := resolvedURL(req, vars)
	tab.streamInputMsg = "发送中…"
	sent := msg
	seq := tab.sendSeq
	parent := tab.sendCtx
	if parent == nil {
		parent = context.Background()
	}
	go func() {
		res, err := httpx.Send(parent, req, vars, opts)
		a.uiUpdate(func() {
			if tab.sendSeq != seq {
				return
			}
			if err != nil {
				tab.streamInputMsg = "发送失败：" + err.Error()
				a.log(tab, "SSE 消息发送失败："+err.Error())
				return
			}
			if tab.streamInput == sent {
				tab.streamInput = ""
			}
			tab.streamInputMsg = "已发送"
			a.log(tab, fmt.Sprintf("POST %s → %d · %s", target, res.Status, res.Duration.Round(time.Millisecond)))
		})
	}()
}
