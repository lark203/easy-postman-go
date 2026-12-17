// EasyPostman 的 Go 重写：单二进制、原生 UI、无 JVM。
//
// 两种运行方式：
//
//	go run .                                     # 图形界面（默认用户数据目录）
//	go run . -send https://httpbingo.org/get     # 无界面冒烟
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
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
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
	"easy-postman-go/internal/workspaces"
)

//go:embed resources/icon.png
var appIconPNG []byte

func main() {
	var (
		dir     = flag.String("workspace", "", "工作区目录（默认用户数据目录；开发时可传 testdata/demo-workspace）")
		sendTo  = flag.String("send", "", "无界面模式：发送该 URL 并打印结果")
		method  = flag.String("method", "GET", "无界面模式的 HTTP 方法")
		body    = flag.String("body", "", "无界面模式的请求体")
		runID   = flag.String("run", "", "无界面模式：执行工作区里指定 id 的请求")
		mcpMode = flag.Bool("mcp", false, "以 MCP stdio 服务运行（供 Codex / Claude / Cursor 调用）")
	)
	flag.Parse()

	// GUI 模式只允许一个实例；-send / -run / -mcp 是无界面命令，不参与窗口单实例限制。
	// 第二个实例会把命令行转交给第一个实例并退出，同时唤起已有窗口。
	guiMode := *sendTo == "" && *runID == "" && !*mcpMode
	var mainWin atomic.Pointer[mygo.Window]
	if guiMode {
		if !mygo.App.RequestSingleInstanceLock() {
			return
		}
		mygo.App.OnSecondInstance(func([]string, string) {
			if w := mainWin.Load(); w != nil {
				w.Restore()
				w.Show()
			}
		})
	}

	// 不带 -workspace 时用用户数据目录（与 Java 版一致：<home>/EasyPostman/workspaces/default），
	// 并启用多工作区注册表（<root>/workspaces.json）；显式 -workspace 时保持单工作区模式。
	wsDir := *dir
	var wreg *workspaces.Registry
	if wsDir == "" {
		root := defaultDataRoot()
		reg, err := workspaces.Open(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "读取工作区列表失败:", err)
			os.Exit(1)
		}
		// 一次性迁移：旧默认工作区（%APPDATA%\EasyPostman\workspace 等）→ workspaces/default。
		if migrated, err := workspaces.MigrateDefault(reg.DefaultPath(), legacyWorkspaceDirs()...); err != nil {
			fmt.Fprintln(os.Stderr, "迁移旧工作区失败:", err)
		} else if migrated {
			fmt.Fprintln(os.Stderr, "已把旧默认工作区数据迁移到", reg.DefaultPath())
		}
		if _, err := reg.EnsureDefault(); err != nil {
			fmt.Fprintln(os.Stderr, "初始化默认工作区失败:", err)
			os.Exit(1)
		}
		wsDir = reg.Current().Path
		wreg = reg
	}
	created, err := workspace.Ensure(wsDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "准备工作区失败:", err)
		os.Exit(1)
	}
	if created {
		seedDemoWorkspace(wsDir)
	}

	ws, err := workspace.Open(wsDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开工作区失败:", err)
		os.Exit(1)
	}

	// MCP 模式：标准输入输出上跑 JSON-RPC，不建窗口。
	if *mcpMode {
		srv := &mcp.Server{DefaultWorkspace: wsDir}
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

	// Windows 默认使用 MyGo 的软件渲染器以降低常驻内存：
	// GPU 渲染器会加载 D3D11 / DXGI / DirectComposition 并创建 GPU 资源，
	// 实测生产构建工作集约 61 MB → 37 MB、专用工作集约 21 MB → 8 MB。
	// 需要 GPU 加速（大窗口 / 高 DPI 频繁重绘）时设置 MYGO_GPU=1 即可覆盖。
	if runtime.GOOS == "windows" {
		if _, ok := os.LookupEnv("MYGO_GPU"); !ok {
			_ = os.Setenv("MYGO_GPU", "0")
		}
	}
	view.SetAppIcon(appIconPNG)
	app := view.New(ws)
	// 区分用户关闭窗口与真正退出（托盘退出 / 系统关机 / 确认直接退出）：
	// 退出流程会先触发 OnBeforeQuit，再关闭窗口。
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { app.MarkAppQuitting() })
	mygo.App.OnQuitCanceled(func() { app.ClearAppQuitting() })
	if wreg != nil {
		app.SetWorkspaceRegistry(wreg)
	}
	mygo.App.WhenReady(func() {
		// 恢复上次保存的主题；没选过则跟随系统。
		if app.HasSavedTheme() {
			if app.DarkTheme() {
				mygo.Theme.SetSource(mygo.ThemeDark)
			} else {
				mygo.Theme.SetSource(mygo.ThemeLight)
			}
		}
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
		win.OnClose(func(e *mygo.CloseEvent) {
			switch app.HandleWindowClose() {
			case view.CloseActionTray:
				e.PreventDefault()
				win.Hide()
			case view.CloseActionAsk:
				e.PreventDefault()
			}
		})
		mainWin.Store(win)
		app.SetDark(mygo.Theme.IsDark())
		// 每次启动自动检查一次更新；运行期间仅手动「检查更新」触发。
		app.AutoCheckUpdates()

		_ = win.SetIcon(appIconPNG)

		// 系统托盘：关闭窗口后仍可从这里唤回。
		if tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "main",
			Icon:    appIconPNG,
			ToolTip: "EasyPostman",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { win.Restore(); win.Show() }},
				{Label: "隐藏窗口", Click: func(*mygo.MenuItem, *mygo.Window) { win.Hide() }},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			}),
		}); err == nil {
			// Windows 托盘左键回调（双击会触发两次）；单击/双击都恢复并显示主窗口。
			// 菜单仍保留在右键弹出（macOS/Linux 由系统按各自托盘规范处理）。
			tray.OnClick(func() {
				win.Restore()
				win.Show()
			})
			app.SetTrayAvailable(true)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// defaultDataRoot 返回用户数据根目录（与 Java 版一致：<用户主目录>/EasyPostman）。
// 可用 EASYPOSTMAN_HOME 覆盖（测试 / 便携场景）。
func defaultDataRoot() string {
	if v := strings.TrimSpace(os.Getenv("EASYPOSTMAN_HOME")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "EasyPostman"
	}
	return filepath.Join(home, "EasyPostman")
}

// defaultWorkspaceDir 返回默认工作区目录（<root>/workspaces/default，与 Java 版一致）。
func defaultWorkspaceDir() string {
	return filepath.Join(defaultDataRoot(), "workspaces", "default")
}

// legacyWorkspaceDirs 返回旧版本的默认工作区目录，用于一次性迁移到 workspaces/default。
func legacyWorkspaceDirs() []string {
	var out []string
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		out = append(out, filepath.Join(base, "EasyPostman", "workspace"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out, filepath.Join(home, ".easypostman", "workspace"))
	}
	return out
}

// seedDemoWorkspace 首次启动时若仓库里带演示工作区，复制一份到用户目录，
// 让从源码运行的人一打开就有数据；发布版没有 testdata，直接跳过。
// 只复制 collections / environments，运行时文件（history 等）不搬。
func seedDemoWorkspace(dst string) {
	src := filepath.Join("testdata", "demo-workspace")
	for _, name := range []string{"collections.json", "environments.json"} {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "复制演示工作区失败:", err)
			return
		}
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
