# 下载与安装

从 [GitHub Releases](https://github.com/NetProxy-Project/NetProxy/releases/latest) 下载文件名以 `_android_arm64.zip` 结尾的模块包，不要下载源码压缩包。模块内置 Web 面板，不附带管理器 APK。

配置了 PostHog 的正式版和测试版会发送设备活跃、功能设置和内核稳定性统计，使用可跨重装关联的假名标识，不提供运行时开关。未配置 PostHog 的构建不发送这些数据。详见[隐私政策](/privacy#设备与活跃统计)。

::: warning 已经安装过？
同一目录布局的 V9 更新会保留已有数据。**从 V8 升级必须先备份，再全新安装。** 具体步骤见[更新、备份与重置](/guide/maintenance)。
:::

## Android

**要求**：Android 11 或更高版本、arm64、已安装 Magisk、KernelSU 或 APatch。

1. 在 Root 管理器的模块页选择 Android ARM64 ZIP，不要解压。
2. 安装期间不要改配置、节点或订阅。
3. 看到「正在后台应用新版本」后等几秒，再从模块页打开 WebUI，或在手机浏览器访问 `http://127.0.0.1:9090/`。若安装器提示重启、后台切换失败或通过 Recovery 安装，请重启手机。

默认只接管本机流量。快捷启停、多用户和网络共享见 [Android 模块](/guide/android-manager)。

## 安装后

全新安装只启动后台，默认不接管流量。先[导入节点并启动代理](/guide/quick-start)。如果已在另一台设备上安装，只需要[连接它的管理 API](/config/http-api)。
