// Package appmeta 集中存放产品标识、版本与作者信息，供界面与更新功能统一引用。
package appmeta

import (
	"strings"

	"github.com/egoist/mygo"
)

const (
	// Name 应用名（与 mygo.json 的 name 保持一致）。
	Name = "EasyPostman"
	// Identifier 应用唯一标识（与 mygo.json 的 identifier 保持一致）。
	Identifier = "com.easypostman.go"
	// Version 是本地开发 / 未注入版本时的兜底版本号（与 mygo.json 的 version 保持一致）。
	Version = "1.10.0"

	// Author / Email 作者与联系邮箱。
	Author = "wangss"
	Email  = "1063889643@qq.com"
	// GitHub 项目主页；Sponsor 赞助入口；OriginalProject 原版 Java 项目。
	GitHub          = "https://github.com/lark203/easy-postman-go"
	Sponsor         = "https://github.com/sponsors/lark203"
	OriginalProject = "https://github.com/lakernote/easy-postman"
	// License 开源协议。
	License = "MIT"
)

// BuildVersion 返回构建版本号：打包后取 mygo.App.Version()，本地开发回退到 Version 常量。
func BuildVersion() string {
	if v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(mygo.App.Version()), "v")); v != "" {
		return v
	}
	return Version
}
