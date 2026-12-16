// Package workspaces 管理本地工作区注册表（<root>/workspaces.json）。
//
// 与 Java 版一致：数据根为 <home>/EasyPostman；默认工作区目录为 <root>/workspaces/default/；
// 其它本地工作区为 <root>/workspaces/<id>/。注册表记录 current（当前工作区 ID）与 items。
// 支持本地工作区（type=local）与 Git 远程工作区（type=git）。
package workspaces

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"easy-postman-go/internal/gitx"
	"easy-postman-go/internal/storefile"
	"easy-postman-go/internal/workspace"
)

const (
	// FileName 是注册表文件名。
	FileName = "workspaces.json"
	// DefaultID / DefaultName / DefaultDesc 是默认工作区的固定身份。
	DefaultID        = "default"
	DefaultName      = "默认工作区"
	DefaultDesc      = "系统默认工作区，不可删除和重命名"
	TypeLocal        = "local"
	TypeGit          = "git"
	workspacesDir    = "workspaces"
	collectionsFile  = "collections.json"
	environmentsFile = "environments.json"
)

// gitIgnorePatterns 是本机运行数据，只写入 .git/info/exclude，不污染远端仓库。
var gitIgnorePatterns = []string{".easypostman/", "*.tmp"}

var (
	// ErrDefaultProtected 表示试图删除或重命名默认工作区。
	ErrDefaultProtected = errors.New("默认工作区不可删除或重命名")
	// ErrNotFound 表示工作区不存在。
	ErrNotFound = errors.New("工作区不存在")
)

// Workspace 是一个本地工作区（对齐 Java 版 Workspace 的本地字段）。
type Workspace struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Type        string    `json:"type"`
	Path        string    `json:"path"`
	Remote      string    `json:"remote,omitempty"`
	Branch      string    `json:"branch,omitempty"`
	LastSync    time.Time `json:"lastSync,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type file struct {
	Current string      `json:"current"`
	Items   []Workspace `json:"items"`
}

// Registry 是 workspaces.json 的读写封装。
type Registry struct {
	root string
	path string
	f    file
}

// Open 读取数据根下的 workspaces.json；不存在或损坏时返回只含默认工作区的注册表（尚未写盘）。
func Open(root string) (*Registry, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("工作区数据根为空")
	}
	r := &Registry{root: root, path: filepath.Join(root, FileName)}
	if raw, err := os.ReadFile(r.path); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &r.f); err != nil {
			// 兼容纯数组写法。
			var arr []Workspace
			if json.Unmarshal(raw, &arr) == nil {
				r.f = file{Items: arr}
			} else {
				r.f = file{}
			}
		}
	}
	r.normalize()
	return r, nil
}

// normalize 去重、补默认工作区（排首位）、其余按创建时间排序，并修正无效 current。
func (r *Registry) normalize() {
	byID := make(map[string]Workspace, len(r.f.Items))
	order := make([]string, 0, len(r.f.Items))
	for _, w := range r.f.Items {
		if w.ID == "" || w.Path == "" {
			continue
		}
		if _, dup := byID[w.ID]; dup {
			continue
		}
		if w.Type == "" {
			w.Type = TypeLocal
		}
		if w.CreatedAt.IsZero() {
			w.CreatedAt = time.Now()
		}
		if w.ID == DefaultID {
			w.Name, w.Description = DefaultName, DefaultDesc
			w.Path = r.DefaultPath()
		}
		byID[w.ID] = w
		order = append(order, w.ID)
	}
	def, ok := byID[DefaultID]
	if !ok {
		def = Workspace{
			ID: DefaultID, Name: DefaultName, Description: DefaultDesc,
			Type: TypeLocal, Path: r.DefaultPath(), CreatedAt: time.Now(),
		}
		byID[DefaultID] = def
	}
	rest := make([]Workspace, 0, len(order))
	for _, id := range order {
		if id == DefaultID {
			continue
		}
		rest = append(rest, byID[id])
	}
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].CreatedAt.Before(rest[j].CreatedAt) })
	r.f.Items = append([]Workspace{def}, rest...)
	if _, ok := byID[r.f.Current]; !ok {
		r.f.Current = DefaultID
	}
}

// Root 返回数据根目录。
func (r *Registry) Root() string { return r.root }

// DefaultPath 返回默认工作区目录（<root>/workspaces/default）。
func (r *Registry) DefaultPath() string { return filepath.Join(r.root, workspacesDir, DefaultID) }

// IsDefault 判断是否默认工作区。
func IsDefault(w Workspace) bool { return w.ID == DefaultID }

// List 返回工作区列表快照（默认工作区在前，其余按创建时间）。
func (r *Registry) List() []Workspace {
	out := make([]Workspace, len(r.f.Items))
	copy(out, r.f.Items)
	return out
}

// Current 返回当前工作区（找不到回退默认）。
func (r *Registry) Current() Workspace {
	for _, w := range r.f.Items {
		if w.ID == r.f.Current {
			return w
		}
	}
	return r.f.Items[0]
}

// Get 按 ID 查找工作区（返回副本）。
func (r *Registry) Get(id string) (Workspace, bool) {
	for _, w := range r.f.Items {
		if w.ID == id {
			return w, true
		}
	}
	return Workspace{}, false
}

// EnsureDefault 确保默认工作区目录存在并初始化空工作区，返回默认工作区。
func (r *Registry) EnsureDefault() (Workspace, error) {
	def, _ := r.Get(DefaultID)
	if err := os.MkdirAll(def.Path, 0o755); err != nil {
		return def, err
	}
	if _, err := workspace.Ensure(def.Path); err != nil {
		return def, err
	}
	return def, nil
}

// Create 新建本地工作区：ID 与目录名同为 ws-<nano>，目录 <root>/workspaces/<id>，
// 初始化空 collections.json；不自动切换当前工作区（由界面决定）。
func (r *Registry) Create(name string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "新工作区"
	}
	id := r.nextWorkspaceID()
	w := Workspace{
		ID: id, Name: name, Description: "本地工作区", Type: TypeLocal,
		Path: filepath.Join(r.root, workspacesDir, id), CreatedAt: time.Now(),
	}
	if err := os.MkdirAll(w.Path, 0o755); err != nil {
		return Workspace{}, err
	}
	if _, err := workspace.Ensure(w.Path); err != nil {
		return Workspace{}, err
	}
	r.f.Items = append(r.f.Items, w)
	if err := r.save(); err != nil {
		return Workspace{}, err
	}
	return w, nil
}

// nextWorkspaceID 生成不与注册表和磁盘目录冲突的新 ID（ws-<nano>，冲突时追加序号）。
func (r *Registry) nextWorkspaceID() string {
	ts := time.Now().UnixNano()
	base := filepath.Join(r.root, workspacesDir)
	for i := 0; i < 1000; i++ {
		id := fmt.Sprintf("ws-%d", ts)
		if i > 0 {
			id = fmt.Sprintf("ws-%d-%d", ts, i)
		}
		if _, exists := r.Get(id); exists {
			continue
		}
		if _, err := os.Stat(filepath.Join(base, id)); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		return id
	}
	return fmt.Sprintf("ws-%d-%d", ts, time.Now().UnixNano())
}

// gitNameFromRemote 从远程地址推断显示名：去掉末尾斜杠和 .git，取最后一段。
func gitNameFromRemote(remote string) string {
	s := strings.TrimSpace(remote)
	s = strings.TrimRight(s, "/\\")
	if s == "" {
		return ""
	}
	// 统一斜杠并兼容 Windows 本地路径、scp 风格地址（git@host:org/repo.git）。
	s = strings.ReplaceAll(s, "\\", "/")
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(s, ".git")
	s = strings.TrimSpace(s)
	if s == "" || s == "." || s == ".." {
		return ""
	}
	return s
}

// CreateGit 克隆远程仓库新建 Git 工作区：目录为 <root>/workspaces/<新 id>。
// 克隆失败、指定分支不存在、缺少 collections.json 或无法解析时都会清理本次新建的目录，
// 不写入注册表。
func (r *Registry) CreateGit(name, remote, branch string) (Workspace, error) {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return Workspace{}, fmt.Errorf("远程仓库地址不能为空")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = gitNameFromRemote(remote)
	}
	if name == "" {
		name = "Git 工作区"
	}
	branch = strings.TrimSpace(branch)
	id := r.nextWorkspaceID()
	wsDir := filepath.Join(r.root, workspacesDir, id)
	if err := os.MkdirAll(filepath.Dir(wsDir), 0o755); err != nil {
		return Workspace{}, err
	}
	cleanup := func() { _ = os.RemoveAll(wsDir) }

	if err := gitx.Clone(remote, wsDir); err != nil {
		cleanup()
		return Workspace{}, fmt.Errorf("克隆远程仓库失败: %w", err)
	}
	if branch != "" {
		if err := gitx.CheckoutBranch(wsDir, branch); err != nil {
			cleanup()
			return Workspace{}, err
		}
	}
	if cur, err := gitx.CurrentBranch(wsDir); err == nil {
		if cur = strings.TrimSpace(cur); cur != "" {
			branch = cur
		}
	}
	if branch == "" {
		branch = "main"
	}
	if _, err := os.Stat(filepath.Join(wsDir, collectionsFile)); err != nil {
		cleanup()
		return Workspace{}, fmt.Errorf("远程仓库中没有 %s，无法作为 EasyPostman 工作区", collectionsFile)
	}
	if _, err := workspace.Open(wsDir); err != nil {
		cleanup()
		return Workspace{}, fmt.Errorf("远程仓库中的 %s 无法作为 EasyPostman 工作区: %w", collectionsFile, err)
	}
	if err := gitx.AddLocalIgnore(wsDir, gitIgnorePatterns...); err != nil {
		cleanup()
		return Workspace{}, err
	}
	now := time.Now()
	w := Workspace{
		ID: id, Name: name, Description: "Git 工作区", Type: TypeGit,
		Path: wsDir, Remote: remote, Branch: branch, LastSync: now, CreatedAt: now,
	}
	r.f.Items = append(r.f.Items, w)
	if err := r.save(); err != nil {
		r.f.Items = r.f.Items[:len(r.f.Items)-1]
		cleanup()
		return Workspace{}, err
	}
	return w, nil
}

// LinkGit 把已有的本地工作区关联到 Git 远端：
//   - 远端分支已存在且包含 collections.json：拒绝，避免覆盖远端工作区数据；
//   - 远端分支已存在但不含 collections.json（如新建仓库自带的 README）：拉取并基于远端分支
//     建立本地分支，本地未跟踪的 collections.json / environments.json 会保留；
//   - 远端没有该分支：在本地初始化仓库并创建同名分支，登记后由 SyncGit 首次推送。
//
// 不在这里自动 push。所有 git 操作成功后才更新注册表并写盘。
func (r *Registry) LinkGit(id, remote, branch string) (Workspace, error) {
	w, ok := r.Get(id)
	if !ok {
		return Workspace{}, ErrNotFound
	}
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return Workspace{}, fmt.Errorf("远程仓库地址不能为空")
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = "main"
	}
	if strings.TrimSpace(w.Path) == "" {
		return Workspace{}, fmt.Errorf("工作区目录为空")
	}

	exists, err := gitx.RemoteBranchExistsAt(remote, branch)
	if err != nil {
		return Workspace{}, fmt.Errorf("检查远程分支 %s 失败: %w", branch, err)
	}
	if exists {
		hasCollections, err := gitx.RemoteBranchHasFile(remote, branch, collectionsFile)
		if err != nil {
			return Workspace{}, fmt.Errorf("检查远程分支 %s 内容失败: %w", branch, err)
		}
		if hasCollections {
			return Workspace{}, fmt.Errorf("远程仓库已有分支 %s 且包含 %s，请改用克隆远程工作区，避免覆盖", branch, collectionsFile)
		}
	}

	if err := gitx.Init(w.Path); err != nil {
		return Workspace{}, err
	}
	// gitx.Init 对「位于其它仓库内的子目录」不会新建 .git；这种目录不能当作独立工作区仓库。
	if _, err := os.Stat(filepath.Join(w.Path, ".git")); err != nil {
		return Workspace{}, fmt.Errorf("工作区目录 %s 无法初始化为独立的 Git 仓库（可能位于其它 Git 仓库内）: %w", w.Path, err)
	}
	if exists {
		// 本地已有提交时不能盲目 checkout -B 到远端分支，否则可能改写本地历史；
		// 在设置 origin 之前就拒绝，避免失败后留下被改过的远程配置。
		has, err := gitx.HasCommits(w.Path)
		if err != nil {
			return Workspace{}, err
		}
		if has {
			return Workspace{}, fmt.Errorf("本地仓库已有提交，无法基于远端分支 %s 重新建立本地分支，请先清理本地 .git 或改用克隆远程工作区", branch)
		}
	}
	if err := gitx.SetRemote(w.Path, remote); err != nil {
		return Workspace{}, err
	}
	if exists {
		// 远端仅有 README 等文件：基于远端分支建立本地分支，同时保留本地工作区文件。
		if err := gitx.CheckoutBranchFromRemote(w.Path, branch); err != nil {
			return Workspace{}, err
		}
	} else {
		if err := gitx.CheckoutBranch(w.Path, branch); err != nil {
			return Workspace{}, err
		}
	}
	if err := gitx.AddLocalIgnore(w.Path, gitIgnorePatterns...); err != nil {
		return Workspace{}, err
	}

	return r.updateItem(id, func(u *Workspace) {
		u.Type = TypeGit
		u.Remote = remote
		u.Branch = branch
		if strings.TrimSpace(u.Description) == "" || u.Description == "本地工作区" {
			u.Description = "Git 工作区"
		}
	})
}

// SyncGit 同步 Git 工作区：忽略本机运行数据，远端分支存在时先 pull --rebase --autostash，
// 确认无冲突后再提交本机改动并 push。
// 成功后更新 LastSync（以及结果中的 Branch）并写盘；失败时不改 LastSync。
func (r *Registry) SyncGit(id, message string) (gitx.SyncResult, Workspace, error) {
	w, ok := r.Get(id)
	if !ok {
		return gitx.SyncResult{}, Workspace{}, ErrNotFound
	}
	if w.Type != TypeGit {
		return gitx.SyncResult{}, w, fmt.Errorf("工作区不是 Git 工作区")
	}
	if strings.TrimSpace(w.Remote) == "" {
		return gitx.SyncResult{}, w, fmt.Errorf("Git 工作区未配置远程仓库")
	}
	if err := gitx.AddLocalIgnore(w.Path, gitIgnorePatterns...); err != nil {
		return gitx.SyncResult{}, w, err
	}
	res, err := gitx.Sync(w.Path, w.Branch, message)
	if err != nil {
		return gitx.SyncResult{}, w, err
	}
	updated, err := r.updateItem(id, func(u *Workspace) {
		u.LastSync = time.Now()
		if b := strings.TrimSpace(res.Branch); b != "" {
			u.Branch = b
		}
	})
	if err != nil {
		return res, w, err
	}
	return res, updated, nil
}

// MarkGitSynced 只更新 Git 工作区的同步状态，不执行 git 命令。供界面在后台完成
// gitx.Sync / Pull / Push 后，回到 UI 线程安全地写回 LastSync 与分支。
func (r *Registry) MarkGitSynced(id, branch string) (Workspace, error) {
	w, ok := r.Get(id)
	if !ok {
		return Workspace{}, ErrNotFound
	}
	if w.Type != TypeGit {
		return w, fmt.Errorf("工作区不是 Git 工作区")
	}
	return r.updateItem(id, func(u *Workspace) {
		u.LastSync = time.Now()
		if b := strings.TrimSpace(branch); b != "" {
			u.Branch = b
		}
	})
}

// updateItem 在注册表副本上修改指定工作区并写盘；写盘失败时回滚内存中的修改。
func (r *Registry) updateItem(id string, fn func(*Workspace)) (Workspace, error) {
	idx := -1
	for i := range r.f.Items {
		if r.f.Items[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Workspace{}, ErrNotFound
	}
	old := r.f.Items[idx]
	updated := old
	fn(&updated)
	r.f.Items[idx] = updated
	if err := r.save(); err != nil {
		r.f.Items[idx] = old
		return Workspace{}, err
	}
	return updated, nil
}

// Rename 改显示名（不改目录）；默认工作区不可重命名。
func (r *Registry) Rename(id, name string) error {
	w, ok := r.Get(id)
	if !ok {
		return ErrNotFound
	}
	if IsDefault(w) {
		return ErrDefaultProtected
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("名称不能为空")
	}
	for i := range r.f.Items {
		if r.f.Items[i].ID == id {
			r.f.Items[i].Name = name
		}
	}
	return r.save()
}

// Delete 删除工作区：移除注册项并删除其目录；默认工作区不可删除。
// 若删的是当前工作区，current 回退到默认工作区；目录仅在被管理的 workspaces/ 下才会删除。
func (r *Registry) Delete(id string) error {
	w, ok := r.Get(id)
	if !ok {
		return ErrNotFound
	}
	if IsDefault(w) {
		return ErrDefaultProtected
	}
	idx := -1
	for i := range r.f.Items {
		if r.f.Items[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	r.f.Items = append(r.f.Items[:idx], r.f.Items[idx+1:]...)
	if r.f.Current == id {
		r.f.Current = DefaultID
	}
	if err := r.save(); err != nil {
		return err
	}
	// 只删除 <root>/workspaces 下的目录，避免注册表被手改后误删外部路径。
	rootAbs, err1 := filepath.Abs(filepath.Join(r.root, workspacesDir))
	pathAbs, err2 := filepath.Abs(w.Path)
	if err1 == nil && err2 == nil {
		if rel, err := filepath.Rel(rootAbs, pathAbs); err == nil {
			if rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				_ = os.RemoveAll(pathAbs)
			}
		}
	}
	return nil
}

// SetCurrent 设置当前工作区并写盘。
func (r *Registry) SetCurrent(id string) error {
	if _, ok := r.Get(id); !ok {
		return ErrNotFound
	}
	r.f.Current = id
	return r.save()
}

func (r *Registry) save() error {
	if err := os.MkdirAll(r.root, 0o755); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(r.f, "", "    ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

// MigrateDefault 把旧版默认工作区（如 %APPDATA%/EasyPostman/workspace）一次性迁移到新默认目录：
// 仅当新目录还没有 collections.json、且某个旧目录存在 collections.json 时才复制
// （collections.json / environments.json + .easypostman 运行时目录）。返回是否发生迁移。
func MigrateDefault(dst string, legacyDirs ...string) (bool, error) {
	if dst == "" {
		return false, nil
	}
	if _, err := os.Stat(filepath.Join(dst, collectionsFile)); err == nil {
		return false, nil // 新目录已有数据：迁移只做一次
	}
	for _, src := range legacyDirs {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		if srcAbs, err1 := filepath.Abs(src); err1 == nil {
			if dstAbs, err2 := filepath.Abs(dst); err2 == nil && srcAbs == dstAbs {
				continue
			}
		}
		if _, err := os.Stat(filepath.Join(src, collectionsFile)); err != nil {
			continue
		}
		if err := copyWorkspace(src, dst); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

func copyWorkspace(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, name := range []string{collectionsFile, environmentsFile} {
		if err := copyFile(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
	}
	return copyTree(filepath.Join(src, storefile.DirName), filepath.Join(dst, storefile.DirName))
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if strings.HasSuffix(path, ".tmp") {
			return nil
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
