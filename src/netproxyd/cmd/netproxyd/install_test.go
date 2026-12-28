package main

import (
	"bytes"
	json "encoding/json/v2"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/config"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/host"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/httpapi"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/paths"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/platform"
)

func installFixture(t *testing.T) paths.Layout {
	t.Helper()
	layout := paths.New(filepath.Join(t.TempDir(), "home"))
	layout.StateRoot = filepath.Join(t.TempDir(), "state")
	layout.InstallRoot = filepath.Clean(filepath.Join("..", "..", ".."))
	if err := os.MkdirAll(layout.Home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := initializeHome(layout, platform.Android); err != nil {
		t.Fatal(err)
	}
	return layout
}

func TestPreserveOnFirstInstallAndUpgrade(t *testing.T) {
	layout := paths.New(t.TempDir())
	layout.StateRoot = t.TempDir()
	layout.InstallRoot = filepath.Join("..", "..", "..")
	if _, err := os.Stat(layout.Config()); !os.IsNotExist(err) {
		t.Fatal("preserve created configuration before first startup")
	}
	if err := initializeHome(layout, platform.Android); err != nil {
		t.Fatal(err)
	}
	verifyInstalledAPI(t, layout, platform.Android, "100")
	saved := []string{layout.HostConfig(), layout.InboundConfig(), filepath.Join(layout.Catalog(), "default", "provider.json"), layout.UsageDB()}
	if err := os.WriteFile(layout.UsageDB(), []byte("stats"), 0600); err != nil {
		t.Fatal(err)
	}
	before := make(map[string]string)
	for _, file := range saved {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		before[file] = string(data)
	}
	template, err := os.ReadFile(filepath.Join(layout.Defaults(), "config", "singbox", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	main := paths.SingBoxConfig(layout.SingBoxDir())
	if got, err := os.ReadFile(main); err != nil || !bytes.Equal(got, template) {
		t.Fatalf("%s 未原样使用主配置模板: %v", platform.Android, err)
	}
	custom := bytes.ReplaceAll(template, []byte(`"NETPROXY"`), []byte(`"custom-test-key"`))
	if err := os.WriteFile(main, custom, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkInstallHome(layout.Home); err != nil {
		t.Fatal(err)
	}
	if err := initializeHome(layout, platform.Android); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(main); err != nil || !bytes.Equal(got, custom) {
		t.Fatalf("%s 保留升级改写了主配置: %v", platform.Android, err)
	}
	verifyInstalledAPI(t, layout, platform.Android, "101")
	for file, content := range before {
		if data, err := os.ReadFile(file); err != nil || string(data) != content {
			t.Fatalf("%s 升级改写了 %s: %v", platform.Android, file, err)
		}
	}
	if err := os.Remove(layout.InboundConfig()); err != nil || checkInstallHome(layout.Home) == nil {
		t.Fatalf("%s 必需文件缺失时应拒绝覆盖: %v", platform.Android, err)
	}
	if err := os.RemoveAll(layout.Config()); err != nil {
		t.Fatal(err)
	}
	if err := initializeHome(layout, platform.Android); err == nil {
		t.Fatal("mistook an existing data directory for a new installation")
	}
}

func verifyInstalledAPI(t *testing.T, layout paths.Layout, target platform.OS, build string) {
	t.Helper()
	api, err := config.LoadAPI(layout.HostConfig())
	if err != nil {
		t.Fatal(err)
	}
	options := host.FromLayout(layout, target, "test", build)
	options.Telemetry = nil
	server, err := httpapi.New(options, api)
	if err != nil {
		t.Fatal(err)
	}
	for path, expected := range map[string]map[string]any{
		"info":    {"version_code": build, "platform": string(target)},
		"service": {"state": "stopped", "configured_backend": "tun"},
	} {
		req := httptest.NewRequest("GET", "http://"+api.Listen+"/api/v1/"+path, nil)
		req.Header.Set("Authorization", "Bearer "+api.Secret)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		var result struct {
			Data map[string]any `json:"data"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("%s %s: HTTP %d", target, path, w.Code)
		}
		for key, want := range expected {
			if result.Data[key] != want {
				t.Fatalf("%s %s %s: got %v want %v", target, path, key, result.Data[key], want)
			}
		}
	}
}

func TestMissingSchemaRequiresExplicitReset(t *testing.T) {
	layout := installFixture(t)
	if err := os.Remove(layout.ConfigSchema()); err != nil {
		t.Fatal(err)
	}
	if initializeHome(layout, platform.Android) == nil || checkInstallHome(layout.Home) == nil {
		t.Fatal("accepted unversioned data")
	}
	if _, err := os.Stat(layout.ConfigSchema()); !os.IsNotExist(err) {
		t.Fatal("silently replaced the missing marker")
	}
}

func TestInstallRejectsCatalogSymlink(t *testing.T) {
	layout := installFixture(t)
	if err := os.Rename(layout.Catalog(), layout.Catalog()+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(layout.Catalog()+".old", layout.Catalog()); err != nil {
		t.Skip("symlink unavailable:", err)
	}
	if checkInstallHome(layout.Home) == nil {
		t.Fatal("accepted a catalog symlink")
	}
}

func TestStageInstallPreservesLiveHomeUntilActivation(t *testing.T) {
	layout := installFixture(t)
	if err := os.WriteFile(layout.HostConfig(), []byte("sentinel"), 0600); err != nil {
		t.Fatal(err)
	}
	provider := filepath.Join(layout.Catalog(), "default", "provider.json")
	if err := os.WriteFile(provider, []byte("kept-node"), 0600); err != nil {
		t.Fatal(err)
	}
	layout.InstallRoot = filepath.Join(t.TempDir(), "module")
	if err := os.MkdirAll(layout.InstallRoot, 0700); err != nil {
		t.Fatal(err)
	}
	defaults := filepath.Join("..", "..", "..", "defaults")
	if err := os.MkdirAll(filepath.Join(layout.InstallRoot, "defaults"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(layout.InstallRoot, "defaults"), os.DirFS(defaults)); err != nil {
		t.Fatal(err)
	}
	if err := stageInstallHome(layout); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(layout.InstallRoot, ".home")); !os.IsNotExist(err) {
		t.Fatal("staging replaced the activation candidate before validation")
	}
	if content, _ := os.ReadFile(layout.HostConfig()); string(content) != "sentinel" {
		t.Fatal("staging changed live data before module switch")
	}
	if content, err := os.ReadFile(provider); err != nil || string(content) != "kept-node" {
		t.Fatal("staging changed live Catalog before module switch")
	}
	if err := commitInstallStage(layout); err != nil {
		t.Fatal(err)
	}
	if err := activateHome(layout); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(layout.HostConfig()); err != nil || string(content) == "sentinel" {
		t.Fatal("activation did not commit the selected configuration")
	}
	content, err := os.ReadFile(filepath.Join(layout.Catalog(), "default", "provider.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) == "kept-node" {
		t.Fatal("fresh activation unexpectedly preserved the Catalog")
	}
}
