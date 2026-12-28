# 平台与功能

NetProxy 用 sing-box 接管设备流量。你可以让日常网站直连、指定域名走某个节点，或只让选中的应用使用代理。

**在需要接管流量的 Android 设备上安装 NetProxy。** 模块只接管按该设备配置选中的流量。

## 支持的设备

在 Android arm64 上安装 [Root 模块](/guide/installation#android)。默认使用 TUN，也可切换 eBPF、按用户选择应用或接管热点和 USB 共享流量。

模块内置 WebUI 用于管理节点、订阅、策略组和规则。

## 从哪里开始

- **第一次使用**：[安装](/guide/installation) → [导入节点并验证连接](/guide/quick-start)。
- **已经在运行**：[查看请求](/guide/activity)，确认流量经过哪个节点，再调整[代理规则](/config/routing)。
- **使用第三方客户端跨设备连接**：先在目标设备上设置[管理地址与密钥](/config/http-api)。
- **开发自己的客户端**：从 [REST API 与实时事件](/api/) 开始，无需调用平台命令。
