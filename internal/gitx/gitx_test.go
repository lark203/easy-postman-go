package gitx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitStatusCommit(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	// 避免继承外层的 git 身份配置问题：显式给仓库设一个作者。
	for _, kv := range [][2]string{{"user.name", "test"}, {"user.email", "test@example.com"}} {
		if _, err := run(dir, "config", kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "collections.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := StatusOf(dir)
	if err != nil {
		t.Fatalf("StatusOf 失败: %v", err)
	}
	if st.Clean || len(st.Files) == 0 {
		t.Fatalf("新文件应显示为未提交: %+v", st)
	}

	if _, err := CommitAll(dir, "初始化工作区"); err != nil {
		t.Fatalf("CommitAll 失败: %v", err)
	}
	st, err = StatusOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Clean {
		t.Errorf("提交后应干净: %+v", st)
	}

	logs, err := Log(dir, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("提交数 = %d, 期望 1: %v", len(logs), logs)
	}
}
