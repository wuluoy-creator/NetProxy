package host

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

var cgroupMountPathUnescaper = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

// EnsureRootCgroup 将 Android 进程迁出可能被冻结的应用 cgroup v2 子组。
func EnsureRootCgroup(pid int) error {
	if runtime.GOOS != "android" {
		return nil
	}
	return ensureRootCgroup(pid, "/proc")
}

func ensureRootCgroup(pid int, procRoot string) error {
	if pid <= 0 {
		return fmt.Errorf("无效的进程 PID: %d", pid)
	}
	membership, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "cgroup"))
	if err != nil {
		return fmt.Errorf("读取进程 cgroup 失败: %w", err)
	}
	for line := range strings.SplitSeq(string(membership), "\n") {
		group, v2 := strings.CutPrefix(line, "0::")
		if !v2 {
			continue
		}
		if group == "/" {
			return nil
		}
		procsPath, err := findRootCgroupProcs(procRoot)
		if err != nil {
			return err
		}
		return moveProcessToRootCgroup(pid, procsPath)
	}
	return nil
}

func findRootCgroupProcs(procRoot string) (string, error) {
	mountInfo, err := os.ReadFile(filepath.Join(procRoot, "self", "mountinfo"))
	if err != nil {
		return "", fmt.Errorf("读取 cgroup 挂载信息失败: %w", err)
	}
	for line := range strings.SplitSeq(string(mountInfo), "\n") {
		mount, filesystem, ok := strings.Cut(line, " - ")
		if !ok || !strings.HasPrefix(filesystem, "cgroup2 ") {
			continue
		}
		fields := strings.Split(mount, " ")
		// cgroup v2 子组的 bind mount 也有 cgroup.procs，不能当作层级根组。
		if len(fields) < 6 || fields[3] != "/" {
			continue
		}
		access, _, _ := strings.Cut(fields[5], ",")
		if access == "rw" {
			return filepath.Join(cgroupMountPathUnescaper.Replace(fields[4]), "cgroup.procs"), nil
		}
	}
	return "", errors.New("进程位于 cgroup v2 子组，但未找到可写的根挂载")
}

func moveProcessToRootCgroup(pid int, procsPath string) error {
	file, err := os.OpenFile(procsPath, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("打开 root cgroup 控制文件失败: %w", err)
	}
	defer file.Close()
	if _, err := fmt.Fprintf(file, "%d\n", pid); err != nil {
		return fmt.Errorf("写入 root cgroup 失败: %w", err)
	}
	return nil
}
