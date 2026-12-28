package host

import (
	"context"
	json "encoding/json/v2"
	"os"

	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/inbound"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/paths"
	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/service"
)

// ProbeEBPF 预检保存的 eBPF 模板，不表示当前入站已经挂载或接管。
func ProbeEBPF(ctx context.Context, options Options, mode string, raw bool) (map[string]any, error) {
	config, err := inbound.Load(options.InboundConfig)
	if err != nil {
		return nil, err
	}
	native, err := config.EBPFOptions()
	if err != nil {
		return nil, err
	}
	probeOptions, err := inbound.ResolveProbeOptions(native, mode)
	if err != nil {
		return nil, &service.Error{Code: "ebpf.status_failed", Message: err.Error()}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if probeOptions.CoreMode != "shared" {
		probeOptions.ProcessTracking = ebpfProbeFindProcess(paths.SingBoxConfig(options.SingBoxDir))
	}
	probeOutput, probeErr := inbound.RunProbe(ctx, options.SingBoxPath, probeOptions)
	report, parseErr := inbound.ParseProbeReport(probeOutput)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	trackingFailed := probeOptions.ProcessTracking && parseErr == nil && report.Result != "preflight_passed"
	if trackingFailed {
		// 核心把进程追踪程序的加载失败算成必要能力失败，但运行时可以回退到用户态。
		probeOptions.ProcessTracking = false
		probeOutput, probeErr = inbound.RunProbe(ctx, options.SingBoxPath, probeOptions)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		report, parseErr = inbound.ParseProbeReport(probeOutput)
	}
	if parseErr != nil {
		content := "无法读取 eBPF 诊断报告，请检查内核版本与核心日志。"
		if probeErr != nil {
			content = "eBPF 诊断命令未能完成，请检查核心文件与 Root 权限。\n" + probeErr.Error()
		}
		if raw {
			content = probeOutput
		}
		return nil, &service.Error{
			Code:    "ebpf.status_invalid",
			Message: parseErr.Error(),
			Data:    map[string]any{"raw": raw, "content": content},
		}
	}
	content := probeOutput
	if !raw {
		content = inbound.FormatProbeOutput(report, probeErr)
		if trackingFailed && probeErr == nil && report.Result == "preflight_passed" {
			content += "\n\n包含 eBPF 进程追踪的扩展预检未通过；基础预检通过，核心仍可在用户态查找进程。"
		}
	}
	data := map[string]any{
		"mode":    probeOptions.RequestedMode,
		"raw":     raw,
		"content": content,
		"report":  report,
	}
	if probeErr != nil || report.Result != "preflight_passed" {
		return nil, &service.Error{Code: "ebpf.unsupported", Message: "eBPF 能力检查未通过", Data: data}
	}
	return data, nil
}

// 主配置只用于补充可选检查；缺失或损坏时仍可单独预检 eBPF 模板。
func ebpfProbeFindProcess(path string) bool {
	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var config struct {
		Route struct {
			FindProcess bool `json:"find_process"`
		} `json:"route"`
	}
	return json.Unmarshal(content, &config) == nil && config.Route.FindProcess
}
