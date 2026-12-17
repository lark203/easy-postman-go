# 项目约定

## 发布与打 tag（MyGo 要求）

- 打发布 tag 前必须同时修改：
  1. `mygo.json` 的 `version`；
  2. `CHANGELOG.md`，把 `## 未发布` 下的条目整理到对应 `## <version>` 章节下（mygo 取该章节作为发布说明与更新窗口内容）；
  3. `internal/appmeta/appmeta.go` 的 `Version`（本地开发兜底显示，保持同版本）。
- tag 必须等于 `v` + `mygo.json.version`，`.github/workflows/release.yml` 会校验；校验不通过不会发布。
- 发布顺序：先提交 main，再创建 tag，然后推送 main 与 tag（`git push origin main`、`git push origin vX.Y.Z`）。
- 没有明确要求发布时不要打 tag；普通改动的变更记录先写在 `CHANGELOG.md` 的 `## 未发布` 下。

## 提交与推送

- 用户已授权：完成改动后直接提交并推送 `main`（无需每次询问）；打 tag / 发布仍需明确要求。
