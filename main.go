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
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/view"
	"easy-postman-go/internal/workspace"
)

func main() {
	var (
		dir    = flag.String("workspace", "testdata/demo-workspace", "工作区目录（含 collections.json）")
		sendTo = flag.String("send", "", "无界面模式：发送该 URL 并打印结果")
		method = flag.String("method", "GET", "无界面模式的 HTTP 方法")
		body   = flag.String("body", "", "无界面模式的请求体")
	)
	flag.Parse()

	ws, err := workspace.Open(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开工作区失败:", err)
		os.Exit(1)
	}

	// 无界面冒烟：验证 HTTP 链路，不依赖窗口与显示器。
	if *sendTo != "" {
		req := &model.Request{Method: *method, URL: *sendTo, BodyType: "raw", Body: *body}
		res, err := httpx.Send(context.Background(), req, ws.ActiveVariables(), httpx.Options{Timeout: 20 * time.Second})
		if err != nil {
			fmt.Fprintln(os.Stderr, "请求失败:", err)
			os.Exit(1)
		}
		fmt.Printf("%d %s · %s · %d B\n", res.Status, http.StatusText(res.Status), res.Duration.Round(time.Millisecond), len(res.Body))
		fmt.Println(string(res.Body))
		return
	}

	app := view.New(ws)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "EasyPostman (Go)",
			Width:     1280,
			Height:    800,
			MinWidth:  960,
			MinHeight: 600,
			StateKey:  "main",
			Content:   ui.View(app.View),
		})
		app.Attach(win)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
