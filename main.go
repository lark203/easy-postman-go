// EasyPostman 的 Go 重写：单二进制、原生 UI、无 JVM。
//
// 两种运行方式：
//
//	go run . -workspace testdata/demo-workspace        # 图形界面
//	go run . -workspace testdata/demo-workspace -send https://httpbingo.org/get
//
// 后者用于无界面冒烟：不建窗口，直接跑一次请求并打印结果，便于 CI 与本地验证。
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/mcp"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/runner"
	"easy-postman-go/internal/script"
	"easy-postman-go/internal/view"
	"easy-postman-go/internal/workspace"
)

//go:embed resources/icon.png
var appIconPNG []byte

func main() {
	var (
		dir     = flag.String("workspace", "testdata/demo-workspace", "工作区目录（含 collections.json）")
		sendTo  = flag.String("send", "", "无界面模式：发送该 URL 并打印结果")
		method  = flag.String("method", "GET", "无界面模式的 HTTP 方法")
		body    = flag.String("body", "", "无界面模式的请求体")
		runID   = flag.String("run", "", "无界面模式：执行工作区里指定 id 的请求")
		mcpMode = flag.Bool("mcp", false, "以 MCP stdio 服务运行（供 Codex / Claude / Cursor 调用）")
	)
	flag.Parse()

	ws, err := workspace.Open(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开工作区失败:", err)
		os.Exit(1)
	}

	// MCP 模式：标准输入输出上跑 JSON-RPC，不建窗口。
	if *mcpMode {
		srv := &mcp.Server{DefaultWorkspace: *dir}
		if err := srv.Serve(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "MCP 服务退出:", err)
			os.Exit(1)
		}
		return
	}

	// 按 id 执行工作区里的请求：与 GUI 共用 runner 的变量/继承/脚本语义。
	if *runID != "" {
		r := ws.FindRequest(*runID)
		if r == nil {
			fmt.Fprintln(os.Stderr, "找不到请求:", *runID)
			os.Exit(1)
		}
		req, scope, logs := runner.Prepare(ws, r)
		res, err := httpx.Send(context.Background(), req, scope, httpx.Options{Timeout: 30 * time.Second, FollowRedirects: true})
		if err != nil {
			fmt.Fprintln(os.Stderr, "请求失败:", err)
			os.Exit(1)
		}
		assertions, postLogs := runner.Finish(req, scope, res)
		printResult(res)
		printScriptOutput(append(logs, postLogs...), assertions)
		return
	}

	// 无界面冒烟：验证 HTTP 链路，不依赖窗口与显示器。
	// 临时请求没有集合父链，但仍会合并全局变量与激活环境变量。
	if *sendTo != "" {
		raw := &model.Request{Method: *method, URL: *sendTo, BodyType: "raw", Body: *body}
		req, scope, logs := runner.Prepare(ws, raw)
		res, err := httpx.Send(context.Background(), req, scope, httpx.Options{Timeout: 20 * time.Second})
		if err != nil {
			fmt.Fprintln(os.Stderr, "请求失败:", err)
			os.Exit(1)
		}
		assertions, postLogs := runner.Finish(req, scope, res)
		printResult(res)
		printScriptOutput(append(logs, postLogs...), assertions)
		return
	}

	view.SetAppIcon(appIconPNG)
	app := view.New(ws)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "EasyPostman",
			Width:     1000,
			Height:    640,
			MinWidth:  1000,
			MinHeight: 640,
			StateKey:  "main-v6",
			// 标题栏交给视图绘制：保存状态 / 工作区 / 环境放在窗口标题栏里。
			TitleBarStyle: mygo.TitleBarHidden,
			Content:       ui.View(app.View),
		})
		app.Attach(win)
		app.SetDark(mygo.Theme.IsDark())

		_ = win.SetIcon(appIconPNG)

		// 系统托盘：关闭窗口后仍可从这里唤回。
		if tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "main",
			Icon:    appIconPNG,
			ToolTip: "EasyPostman",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { win.Show() }},
				{Label: "隐藏窗口", Click: func(*mygo.MenuItem, *mygo.Window) { win.Hide() }},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			}),
		}); err == nil {
			_ = tray
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// printResult 保持原有的 stdout 格式（状态行 + 响应体），不破坏 CI 解析。
func printResult(res *httpx.Result) {
	fmt.Printf("%d %s · %s · %d B\n", res.Status, http.StatusText(res.Status), res.Duration.Round(time.Millisecond), len(res.Body))
	fmt.Println(string(res.Body))
}

// printScriptOutput 把脚本日志与断言打到 stderr，避免污染 stdout 的响应体。
func printScriptOutput(logs []string, assertions []script.Assertion) {
	for _, line := range logs {
		fmt.Fprintln(os.Stderr, "[script]", line)
	}
	for _, a := range assertions {
		mark := "PASS"
		if !a.Passed {
			mark = "FAIL"
		}
		fmt.Fprintf(os.Stderr, "[test] %s %s %s\n", mark, a.Name, a.Message)
	}
}
