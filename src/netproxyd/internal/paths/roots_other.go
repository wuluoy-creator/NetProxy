//go:build linux || android

package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

const exeSuffix = ""

func homeDir() string {
	if home := os.Getenv("NETPROXY_HOME"); home != "" {
		return home
	}
	return "/data/adb/netproxy"
}

func stateDir(home string) string {
	if dir := os.Getenv("NETPROXY_STATE_DIR"); dir != "" {
		return dir
	}
	if runtime.GOOS != "android" {
		// Linux 单元测试在各自的数据目录内隔离瞬态状态。
		return filepath.Join(home, "runtime", "state")
	}
	return "/dev/netproxy"
}
