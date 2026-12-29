package httpapi

import (
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/paths"
)

// 只缓存 webpack 与分发任务生成的内容指纹资源，入口和稳定路径继续使用 no-store。
var versionedPanelAsset = regexp.MustCompile(`^(netproxy\.[0-9a-f]{20}\.js|[0-9a-f]{20}\.wasm)$`)

func localPanelRequest(r *http.Request) bool {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && peer.Addr().IsLoopback()
}

// 只从程序自带的 webroot 读取普通文件，不列目录、不回退到首页。
func (s *Server) servePanel(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	root := paths.New(s.options.InstallRoot).WebRoot()
	local, err := filepath.Localize(name)
	if err != nil || s.options.InstallRoot == "" || strings.ContainsAny(name, "\\:") {
		http.NotFound(w, r)
		return
	}
	dir, err := os.Lstat(root)
	if err != nil || !dir.IsDir() {
		http.NotFound(w, r)
		return
	}
	file, err := os.OpenInRoot(root, local)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if versionedPanelAsset.MatchString(name) {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	switch filepath.Ext(name) {
	case ".wasm":
		w.Header().Set("Content-Type", "application/wasm")
	case ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute))
	http.ServeContent(w, r, name, info.ModTime(), file)
}
