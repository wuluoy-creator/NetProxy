package host

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cgroupFixturePID = 1234

func TestEnsureRootCgroup(t *testing.T) {
	for _, tt := range []struct {
		name        string
		mountRoot   bool
		controlFile bool
	}{
		{name: "alternate root mount", mountRoot: true, controlFile: true},
		{name: "only subtree and read-only mounts"},
		{name: "root control file missing", mountRoot: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			proc := cgroupProcFixture(t, "2:cpu:/background\n0::/apps/uid_10000/pid_1234\n")
			root := filepath.Join(proc, "cgroup v2")
			subtree := filepath.Join(proc, "subtree")
			for _, dir := range []string{root, subtree, filepath.Join(proc, "self")} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			subtreeProcs := filepath.Join(subtree, "cgroup.procs")
			if err := os.WriteFile(subtreeProcs, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			mountInfo := fmt.Sprintf("11 1 0:20 /apps %s rw - cgroup2 cgroup rw\n12 1 0:20 / /readonly ro - cgroup2 cgroup rw\n", subtree)
			if tt.mountRoot {
				mountInfo += fmt.Sprintf("13 1 0:20 / %s rw,nosuid - cgroup2 cgroup rw\n", strings.ReplaceAll(root, " ", `\040`))
			}
			if err := os.WriteFile(filepath.Join(proc, "self", "mountinfo"), []byte(mountInfo), 0o600); err != nil {
				t.Fatal(err)
			}
			rootProcs := filepath.Join(root, "cgroup.procs")
			if tt.controlFile {
				if err := os.WriteFile(rootProcs, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			err := ensureRootCgroup(cgroupFixturePID, proc)
			if b, readErr := os.ReadFile(subtreeProcs); readErr != nil || len(b) != 0 {
				t.Fatalf("不应写入子树控制文件: %q, %v", b, readErr)
			}
			switch {
			case !tt.mountRoot:
				if err == nil || !strings.Contains(err.Error(), "未找到可写的根挂载") {
					t.Fatalf("期望报告没有可写根挂载，实际: %v", err)
				}
			case !tt.controlFile:
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("期望报告根控制文件缺失，实际: %v", err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if b, readErr := os.ReadFile(rootProcs); readErr != nil || string(b) != "1234\n" {
					t.Fatalf("根控制文件未收到目标 PID: %q, %v", b, readErr)
				}
			}
		})
	}
}

func TestEnsureRootCgroupSkipsMountLookup(t *testing.T) {
	for _, membership := range []string{"2:cpu:/background\n0::/\n", "2:cpu:/background\n"} {
		if err := ensureRootCgroup(cgroupFixturePID, cgroupProcFixture(t, membership)); err != nil {
			t.Fatalf("归属 %q 不应读取挂载信息: %v", membership, err)
		}
	}
}

func cgroupProcFixture(t *testing.T, membership string) string {
	t.Helper()
	proc := t.TempDir()
	pidDir := filepath.Join(proc, "1234")
	if err := os.Mkdir(pidDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pidDir, "cgroup"), []byte(membership), 0o600); err != nil {
		t.Fatal(err)
	}
	return proc
}
