<div align="center">
  <img src="cmd/linker-app/build/icon-256.png" width="112" alt="OmniLink 应用图标" />
  <h1>OmniLink</h1>
  <p><strong>给人和 Agent 用的双内核代理客户端。</strong></p>
  <p>sing-box + mihomo 内置 · 桌面应用 · CLI · 本地 API · MCP</p>
  <p><a href="README.md">English</a> · <strong>简体中文</strong> · <a href="README.zh-TW.md">繁體中文</a></p>
  <p>
    <a href="https://github.com/gaoyangjie404/OmniLink/releases/latest"><img src="https://img.shields.io/github/v/release/gaoyangjie404/OmniLink?style=flat-square&color=7891ad" alt="最新版本" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-7891ad?style=flat-square" alt="许可证：GPL-3.0-or-later" /></a>
  </p>
  <p><a href="https://github.com/gaoyangjie404/OmniLink/releases/latest">下载</a> · <a href="#快速开始">快速开始</a> · <a href="docs/agent-setup.md">连接你的 Agent</a></p>
</div>

---

OmniLink 是 [Linker](https://github.com/chenhg5/linker) 的二开版本，新增了第二个代理内核。**sing-box** 和 **mihomo** 都编译在同一个 exe 里，不用再单独下载或放置内核文件，在设置页「代理内核」一键切换。切换时自动重启内核，新内核启动失败会自动回滚。

## 功能

- **双内核**：sing-box 与 mihomo 内置，设置页一键切换，失败自动回滚。
- **首页控制**：开启/停止按钮、规则/全局/直连模式、当前线路与延迟、实时流量和各 App 连接。
- **Geo 数据库**：mihomo 规则需要 GEOIP/GEOSITE 数据时，切换时横幅里可直接下载（带进度和重试），设置页也有常驻的下载/更新入口。
- **Material UI**：参考 FlClash 的界面——大圆角卡片、胶囊按钮、延迟绿/黄/红着色、整页滚动、深浅色与主题色。
- **覆写/脚本**：Merge YAML 覆写与 JavaScript `main(config, profileName)` 脚本，全局和每订阅各一份，双内核生效；脚本出错回退原配置，不阻断启动。设计参考 Clash Verge Rev。
- **规则**：规则列表可搜索过滤（类型/内容/策略），自定义规则优先于订阅规则，支持规则集引用，双内核生效。
- **Agent 层**：CLI、本地 HTTP API、MCP 共用同一引擎，AI Agent 能查状态、切内核/节点、改规则。见 [Agent 接入](docs/agent-setup.md)。
- **订阅与配置**：导入分享链接、订阅和 Clash/mihomo 配置；可读 YAML 配置文件；配置备份与恢复。
- **增强模式（TUN）**：虚拟网卡接管所有 App 流量，包括不认系统代理的软件。Windows 上目前需要管理员权限（弹 UAC），装一次长期免管理员的服务模式尚未实现。

支持的协议包括 VLESS（REALITY / Vision）、VMess、Shadowsocks（含 2022）、Trojan、Hysteria2、TUIC、SOCKS5、HTTP(S)，以各内核支持为准。

## 下载

Windows amd64 包在 **[最新 Release](https://github.com/gaoyangjie404/OmniLink/releases/latest)**：`OmniLink-v<版本>-windows-amd64.zip` 内含 `OmniLink.exe`（GUI）、`omnilink-cli.exe`（CLI）、说明和 `SHA256SUMS.txt`。两个内核都在 exe 里，不用再下别的东西。

Windows 注意事项：

- 未签名，首次运行 SmartScreen 可能拦截：点「更多信息 → 仍要运行」。
- 需要 Microsoft WebView2（Win10/11 一般自带）。
- 启动前先关其他代理客户端的系统代理/TUN，免得抢代理。
- 增强模式（TUN）需要管理员权限，会弹 UAC。

其他平台请从源码构建（见下）；目前预编译包只发布 Windows amd64。

## 快速开始

1. 解压运行 `OmniLink.exe`。
2. 导入订阅或分享链接。
3. 首页点「开启」（默认 sing-box 内核），确认能上网。
4. 可选：设置页「代理内核」切到 **mihomo**；出现 geo 数据库下载横幅时点下载，下完自动完成切换。
5. 首页「停止」可断开连接，不退出应用。

## 从源码构建

需要 Go 和 Node.js。

```bash
make web          # 构建 React 前端到 internal/webui/dist
make windows-app  # 交叉编译 Windows GUI（默认 amd64）
```

前端产物嵌进 Go 二进制，改了 `web/src` 必须先跑 `make web`。Windows GUI 以 GUI 子系统链接，不弹黑窗口。

## 合理使用

仅用于合法、授权的网络访问与管理，遵守适用法律和服务条款。OmniLink 不提供代理服务；节点、订阅和规则由你自己选择，其运营方可能看到流量元数据。代理不保证匿名或能访问任何服务。软件按 GPL 许可证「按原样」提供，不附带担保。

## 许可证

[GPL-3.0-or-later](LICENSE)。OmniLink 内置 sing-box 与 mihomo，均为 GPL-3.0-or-later。本项目为独立项目，与 sing-box、mihomo、Clash Verge Rev、FlClash 无隶属或背书关系；覆写与规则功能参考了它们的设计。

## 致谢

OmniLink 基于 chenhg5 的 [Linker](https://github.com/chenhg5/linker) 二开，新增 mihomo 内核支持与上述功能。感谢原作者打下的 agent 友好基础。
