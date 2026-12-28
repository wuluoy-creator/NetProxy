package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/androidplatform"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/contract"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/paths"
)

type platformQuerier interface {
	Query(context.Context, androidplatform.Request) (jsontext.Value, error)
}

var appIconKey = regexp.MustCompile("^[a-f0-9]{64}$")

func (s *Server) registerApps() {
	s.route("GET /api/v1/apps", 45*time.Second, false, func(ctx context.Context, r *http.Request) (contract.Result, error) {
		query, err := resourceQuery(r, "smart")
		if err != nil {
			return contract.Result{}, err
		}
		if query.Has("smart") && query.Get("smart") != "true" && query.Get("smart") != "false" {
			return contract.Result{}, invalid("smart 必须为 true 或 false")
		}
		smart := query.Get("smart") == "true"
		data, err := s.queryApps(ctx, smart)
		return contract.Success("apps.list", "应用清单", data), err
	})
	s.handle("GET /api/v1/apps/icons/{key}", s.readAppIcon)
}

func (s *Server) readAppIcon(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if _, queryErr := resourceQuery(r); queryErr != nil || !appIconKey.MatchString(key) {
		s.fail(w, r.Context(), invalid("图标资源标识无效"))
		return
	}
	var image io.ReadSeeker
	file, err := os.Open(filepath.Join(paths.New(s.options.Home).AndroidIcons(), key+".png"))
	if err != nil && !os.IsNotExist(err) {
		s.fail(w, r.Context(), err)
		return
	}
	if err == nil {
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 256<<10 {
			s.fail(w, r.Context(), invalid("图标缓存无效"))
			return
		}
		image = file
	}
	if image == nil {
		s.fail(w, r.Context(), &contract.Error{Code: "app.icon.not_found", Message: "图标不可用，请刷新应用清单", HTTPStatus: http.StatusNotFound})
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	w.Header().Set("ETag", `"`+key+`"`)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(15 * time.Second))
	http.ServeContent(w, r, key+".png", time.Time{}, image)
}

func (s *Server) queryApps(ctx context.Context, smart bool) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s.appSlots <- struct{}{}:
		defer func() { <-s.appSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	cache := paths.New(s.options.Home).AndroidIcons()
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	return s.platform.Query(ctx, androidplatform.Request{Operation: "apps", IconCache: cache, Smart: smart})
}
