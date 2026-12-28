package host

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/paths"
)

// 安装预检只转换隔离副本；新版宿主恢复事务后才原子更新持久配置。
func upgradeCoreConfig(ctx context.Context, options *Options, preview string) error {
	files := []string{paths.SingBoxConfig(options.SingBoxDir), options.InboundConfig}
	_, release, err := lockConfigFiles(ctx, *options, files...)
	if err != nil {
		return err
	}
	defer release()
	// 两份配置都通过迁移检查后再写入，避免某个字段冲突时只更新了一份。
	changes := make(map[string][]byte)
	for _, path := range files {
		content, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		inbound := path == options.InboundConfig
		next, err := upgradeCoreFields(content, inbound)
		if err != nil {
			return fmt.Errorf("升级 %s 失败: %w", filepath.Base(path), err)
		}
		if next == nil {
			continue
		}
		if preview != "" {
			if inbound {
				options.InboundConfig = filepath.Join(preview, "inbound.json")
				path = options.InboundConfig
			} else {
				options.SingBoxDir = filepath.Join(preview, "singbox")
				path = paths.SingBoxConfig(options.SingBoxDir)
			}
		}
		changes[path] = next
	}
	for path, next := range changes {
		if err := writeConfigAtomic(path, next, 0600); err != nil {
			return err
		}
	}
	return nil
}

// 按 JSON 路径迁移，保留规则顺序、排版和同名字符串值。
func upgradeCoreFields(content []byte, inbound bool) ([]byte, error) {
	old, replacement := "match_only", `"route_only"`
	if inbound {
		old, replacement = "default_interface", `"allow_default_upstream_interface"`
	}
	if inbound && !bytes.Contains(content, []byte(old)) && !bytes.Contains(content, []byte(`\u`)) {
		return nil, nil
	}
	var out []byte
	start, route := 0, 0
	dec := jsontext.NewDecoder(bytes.NewReader(content))
	for dec.PeekKind() != 0 {
		token, err := dec.ReadToken()
		if err != nil {
			return nil, err
		}
		if !inbound {
			switch {
			case token.Kind() == '{' && dec.StackDepth() == 2 && dec.StackPointer() == "/route":
				route = int(dec.InputOffset())
			case token.Kind() == '"' && token.String() == "find_process" && dec.StackPointer() == "/route/find_process":
				route = 0 // 显式关闭的配置也应保留。
			}
		}
		if token.Kind() != '"' || token.String() != old {
			continue
		}
		path := string(dec.StackPointer())
		if inbound {
			if path != "/ebpf/shared/default_interface" {
				continue
			}
		} else if !strings.HasPrefix(path, "/route/rules/") || !strings.HasSuffix(path, "/match_only") || strings.Count(path, "/") != 4 {
			continue
		}
		if kind := dec.PeekKind(); kind != 't' && kind != 'f' {
			return nil, fmt.Errorf("%s 必须是布尔值", path)
		}
		end := int(dec.InputOffset())
		begin := bytes.LastIndexByte(content[:end-1], '"')
		out = append(out, content[start:begin]...)
		out = append(out, replacement...)
		start = end
	}
	if out == nil && route == 0 {
		return nil, nil
	}
	out = append(out, content[start:]...)
	if route != 0 {
		// route_only 的替换只发生在 route 内，不影响左花括号的位置。
		rest := bytes.TrimLeft(out[route:], " \r\n\t")
		field := []byte(`"find_process": true`)
		if len(rest) > 0 && rest[0] != '}' {
			indent := out[route : len(out)-len(rest)]
			field = append(append(slices.Clone(indent), field...), ',')
		}
		out = slices.Insert(out, route, field...)
	}
	if !jsontext.Value(out).IsValid() {
		return nil, fmt.Errorf("新旧字段冲突，请检查 %s", old)
	}
	return out, nil
}
