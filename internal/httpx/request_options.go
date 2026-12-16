package httpx

import (
	"strings"
	"time"

	"easy-postman-go/internal/model"
)

// applyRequestOptions 用请求模型里保存的单请求覆盖项更新执行选项。
// CookieJarEnabled=false 时同时关闭该次请求对 Cookie Jar 的读写。
func applyRequestOptions(opt Options, req *model.Request) Options {
	if req == nil {
		return opt
	}
	if req.CookieJarEnabled != nil && !*req.CookieJarEnabled {
		opt.Jar = nil
	}
	opts := req.RequestOptions
	if opts == nil {
		return opt
	}
	opt.FollowRedirects = opts.FollowRedirects
	opt.Insecure = !opts.VerifyTLS
	if opts.TimeoutSec > 0 {
		opt.Timeout = time.Duration(opts.TimeoutSec) * time.Second
	}
	opt.Proxy = strings.TrimSpace(opts.Proxy)
	return opt
}
