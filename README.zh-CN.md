<div align="center">
  <img src="cmd/linker-app/build/icon-256.png" width="112" alt="OmniLink 应用图标" />
  <h1>OmniLink</h1>
  <p><strong>看清网络，掌握每一条线路。</strong></p>
  <p>面向用户与 Agent 的代理客户端。桌面 App · 命令行 · 本地 API · MCP</p>
  <p><a href="README.md">English</a> · <strong>简体中文</strong> · <a href="README.zh-TW.md">繁體中文</a></p>
  <p>
    <a href="https://github.com/gaoyangjie404/OmniLink/releases/latest"><img src="https://img.shields.io/github/v/release/gaoyangjie404/OmniLink?style=flat-square&color=7891ad" alt="最新版本" /></a>
    <a href="https://github.com/gaoyangjie404/OmniLink/actions/workflows/ci.yml"><img src="https://github.com/gaoyangjie404/OmniLink/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-7891ad?style=flat-square" alt="许可证：GPL-3.0-or-later" /></a>
  </p>
  <p><a href="https://github.com/gaoyangjie404/OmniLink/releases/latest">下载</a> · <a href="#快速开始">快速开始</a> · <a href="docs/agent-setup.md">接入 Agent</a> · <a href="#文档">文档</a></p>
</div>

---

<p align="center">
  <img src="docs/assets/linker-home.png" width="1000" alt="OmniLink 桌面首页：实时流量、当前线路、网络体检和应用连接。" />
  <br />
  <sub>OmniLink macOS 版 · 简体中文界面</sub>
</p>

OmniLink 让桌面操作和 Agent 自动化共用同一个代理引擎。你可以查看流量走向，为应用和网站选择线路，通过可读的 YAML 配置、JSON 命令行或本地 API 检查结果。项目基于 [sing-box](https://sing-box.sagernet.org/) 内核，设计参考 Surge。

**桌面 App：** macOS、Windows，界面有简体中文、繁體中文和 English（跟随系统，或在设置里选）。**命令行：** macOS、Windows、Linux。下文介绍 `main` 分支的能力，各版本实际包含的功能请查看[更新记录](CHANGELOG.md)。

## OmniLink 能做什么

| | 能力 |
| --- | --- |
| **看清网络** | 查看实时流量和应用连接，进行网络体检，解释请求命中了哪条规则、使用了哪个节点；在「日志」页查看内核和 OmniLink 的日志（密钥已隐藏）。 |
| **决定流量走向** | 让应用和网站走固定节点、指定国家、自动最快线路、直连或拦截；支持规则、全局、直连模式。 |
| **用实测结果选线路** | 测量节点实际出口的国家和城市；自动选路参考真实下载速度，而非只看延迟。 |
| **局域网设备网关** | 手机、电视、游戏机把网关和 DNS 设成这台电脑，所有 TCP 和 UDP 都走 OmniLink（[网关模式](docs/lan-devices.md#gateway-mode)；需要增强模式，只在可信网络开启）。 |
| **多个代理端口** | 打开更多本地端口（[listener](docs/profile.md#listeners-and-sub-rules)），每个端口有自己的子规则表或线路，比如每个项目或设备一个端口。 |
| **使用自己的配置** | 导入分享链接、订阅和 Clash/mihomo 配置，管理规则订阅与可读的 YAML 配置文件。 |
| **交给 Agent 操作** | 通过 CLI、本地 HTTP API、MCP 服务和可安装的 skill 操作同一引擎，支持结构化输出和修改预览。 |
| **区分浏览器 Profile** | 可选的 Dia/Chromium 扩展把独立 Profile 固定到指定节点，在打开网站前检查连接。 |

**支持协议：** VLESS（REALITY / Vision）、VMess、Shadowsocks（含 2022 与支持的插件）、Trojan、Hysteria2、TUIC、SOCKS5、HTTP(S)。支持 WebSocket、gRPC、HTTP/2、HTTPUpgrade 传输和 uTLS 指纹。配置方式与限制见[配置参考](docs/profile.md)。

## 双内核与 OmniLink 新增功能

OmniLink 在同一个应用里内置**两个代理内核**：sing-box 与 mihomo。在**设置 → 代理内核**一键切换；切换会重启内核，新内核启动失败时自动回滚到原内核。无需另行下载 mihomo 二进制。

- **Geo 数据库** — mihomo 规则用到 GEOIP/GEOSITE 时，OmniLink 提供一键下载（切换时横幅提示，设置页也有常驻入口），带进度与重试。
- **首页控制** — 首页开启/停止按钮可在不退出应用的情况下断开连接；界面为参考 FlClash 的 Material 风格，延迟颜色标识、整页滚动。
- **Merge / Script 覆写** — 全局与每订阅各一份 YAML Merge 与 JavaScript Script 覆写（设计参考 Clash Verge Rev），双内核生效；脚本出错回退原配置。
- **规则** — 规则列表搜索过滤、优先于订阅规则的自定义规则、规则集引用，双内核生效。

### 三内核、首页焕新与应用内更新

在上面的双内置内核之外，OmniLink 现在还提供**第三个内核 Xray**，并更新了界面：

- **Xray 内核（外置引擎）** — Xray 不编译进 OmniLink 主程序，而是以独立的、固定版本的上游引擎运行（Windows 上为应用同目录的 `xray-engine.exe`，或其他平台安装在应用/CLI 旁的配套引擎；见 [Xray 内核](docs/xray-core.md)）。支持 VLESS（Vision / REALITY / XHTTP）、VMess、Shadowsocks、Trojan 与 SOCKS/HTTP 出站。在**设置 → 代理内核**切换失败会自动回滚；引擎缺失时设置页会显示不可用原因。
- **Xray 增强模式** — 实验性 TUN 支持**仅限 Linux**（受保护、需管理员预置；见 [docs/xray-core.md](docs/xray-core.md)）。**Windows（及 macOS）上 Xray 没有增强模式**，需要 TUN 时请用 sing-box 或 mihomo。
- **Concord 内核（试验，外置引擎）** — 第四个试验内核：[Concord](https://github.com/concord-net/concord) v0.1.0+3，固定版本并校验 SHA256，以应用同目录的 `concord-engine.exe` 运行（请保持它与 `xray-engine.exe`、`resources/` 都在 `OmniLink.exe` 旁边，不要把主程序单独移走）。它读与 mihomo 相同的 Clash YAML，smart 组原生支持；目前**只支持系统代理**（没有增强模式/TUN）。它不支持的节点会被跳过并明确提示；切换会掏空某个组时自动回滚。上游二进制未签名，首次运行 SmartScreen/杀软可能报警。见 [Concord 内核](docs/concord-core.md)。
- **iOS 化首页与悬浮玻璃底栏** — 首页上方为连接状态大卡片，下方为当前线路与实时流量卡片，底部居中悬浮半透明玻璃导航（首页 · 节点 · 订阅 · 设置 · 更多）。点击左上角 OmniLink 品牌回首页；点击最快线路直接切换。
- **内核信息卡** — 首页显示当前内核与版本、系统代理地址、混合代理端口、运行时间和规则数量，旁边是缩小版网络体检卡（含活跃连接数）；当前线路卡还显示出口 IP 的服务商与位置。
- **MiSans 字体** — 界面使用圆润的 MiSans 字体（子集随应用打包），回退字体简体中文优先。
- **应用内一键更新** — 有新版本时，**设置 → 版本与更新**显示「更新到 vX」：应用内下载带进度，对照发布的 `SHA256SUMS` 校验，替换程序并自动重启，失败自动回滚。更新检测指向**本仓库**（[gaoyangjie404/OmniLink](https://github.com/gaoyangjie404/OmniLink/releases/latest)）；发布资产命名为 `OmniLink_<version>_windows_amd64.exe` 并附 `SHA256SUMS`。
- **命令面板与宽屏侧边栏** — 按 **Cmd/Ctrl+K** 搜索页面与常用动作（切换模式、测速、系统代理与增强模式开关）。窗口宽度 1100px 及以上可显示可选的左侧边栏替代底栏。弹窗支持 Esc 关闭与焦点锁定；请求、日志、位置页的筛选条件在切换页面时保留。

## 下载

从 **[最新发布页](https://github.com/gaoyangjie404/OmniLink/releases/latest)** 下载程序及 `SHA256SUMS` 校验和文件。

| 平台 | 安装包 | 使用方法 |
| --- | --- | --- |
| **macOS · Apple 芯片与 Intel** | `OmniLink_<version>_macos.dmg` | 打开磁盘映像，将 OmniLink 拖入「应用程序」。也提供通用版与按芯片区分的 ZIP。 |
| **Windows · x64** | `OmniLink_<version>_windows_amd64.exe` | 运行桌面 App，需要 Microsoft WebView2。 |
| **Windows · ARM64** | `OmniLink_<version>_windows_arm64.exe` | ARM Windows 设备使用此版本，需要 WebView2。 |
| **Linux · x64 / ARM64（Debian、Ubuntu）** | `OmniLink_<version>_linux_<arch>.deb` | `sudo apt install ./OmniLink_<version>_linux_<arch>.deb`。包含 `omnilink` 命令行；更新通过新的安装包。 |
| **Linux · x64 / ARM64（Fedora）** | `OmniLink_<version>_linux_<arch>.rpm` | `sudo dnf install ./OmniLink_<version>_linux_<arch>.rpm`。包含 `omnilink` 命令行；更新通过新的安装包。Fedora 上的增强模式尚未验证。 |
| **Linux · x64 / ARM64（任意发行版）** | `OmniLink_<version>_linux_<arch>.AppImage` | `chmod +x` 后运行，可自动更新。需要把 `omnilink` 放进 `PATH` 时请用命令行压缩包。 |
| **OpenWrt 路由器 · arm64 / armv7 / x86-64** | `omnilink_<version>_openwrt_<arch>.ipk` | 在路由器上 `opkg install`，为整个局域网代理。见 [在 OpenWrt 上运行 OmniLink](docs/openwrt.md)（英文）。 |
| **安卓 · 手机和平板（Android 8.0 及以上）** | `OmniLink_<version>_android_arm64-v8a.apk` | 在手机上下载后打开即可安装（系统询问时允许浏览器或文件管理器安装应用）。`_android_universal.apk` 所有设备都能装。OmniLink 以 VPN 方式运行；新版 APK 可直接覆盖安装，线路会保留。见 [OmniLink 安卓版](android/README.md)（英文）。 |
| **Linux 服务器（无桌面）· x64 / ARM64** | `omnilink_<version>_linux_<arch>.tar.gz` | `sudo ./omnilink-linux-<arch> server install`：安装为 systemd 服务，用浏览器管理。见 [在 Linux 服务器上运行 OmniLink](docs/linux-server.md)（英文）。 |
| **命令行 · macOS / Windows / Linux** | `omnilink_<version>_<os>_<arch>` 压缩包 | 解压程序，将其所在目录加入 `PATH`。 |

部分 macOS 构建使用 ad-hoc 签名，部分 Windows 构建尚未签名。安装前请查看发布说明、核对校验和，并认真阅读操作系统的安全提示。OmniLink 提供客户端软件，节点或订阅需由你自行合法获取。

## 快速开始

1. 打开 OmniLink，导入节点链接或订阅。
2. 选择线路，启用系统代理。按应用或网站分流时使用**规则模式**。
3. 在「应用」或「网站」中设置各自的走向，通过实时连接和网络体检核对效果。

在 macOS 上，打开 App 会将内置 CLI 链接到 `~/.local/bin`。运行下列命令时请保持 App 运行，必要时将该目录加入 `PATH`。其他平台可使用命令行压缩包；不使用桌面 App 时，在另一个终端运行 `omnilink daemon run` 启动服务。

```bash
omnilink status
omnilink node list
omnilink node test --group Proxy
omnilink route explain --host api.openai.com --process Cursor
omnilink conn list
```

也可以从终端导入并选择自己的线路：

```bash
# 请将占位内容替换为你合法获取的订阅地址和实际节点名称。
omnilink sub add --name my-subscription --url "https://your-subscription-url" --group Proxy
omnilink core start --system-proxy
omnilink group select --group Proxy --member "YOUR_NODE_NAME"
```

请妥善保管订阅地址、节点凭据和 API token。

<details>
<summary><strong>数据目录与网络模式</strong></summary>

| 平台 | 默认数据目录 |
| --- | --- |
| macOS | `~/Library/Application Support/omnilink` |
| Windows | `%AppData%\omnilink` |
| Linux | `~/.config/omnilink` |

使用 `LINKER_HOME` 或 `--home` 可以指定其他目录。桌面 App 在进程内运行 daemon；关闭窗口后仍会继续运行，需要停止时请从菜单栏或托盘退出。菜单栏（托盘）菜单还能切换模式、系统代理、增强模式和主要策略组的线路（带延迟），显示网速，并复制终端代理命令。其中的 **应用和网站** 子菜单可以改每个有单独线路的应用、网站类别、网站或规则列表（在应用和网站页设置）用哪条线路，选项和这两页一样：最多十行，最近十分钟用过的应用排在前面，其余点 **更多…** 打开对应页面。在 macOS 上，最上面一行是 **当前应用**，即最前面的那个应用（需要 OmniLink 见过它联网），没有单独线路的应用也会显示；macOS 告诉 OmniLink 哪个应用在最前面不需要任何权限。在 Windows 上，右键点击任务栏上的 OmniLink 图标（或固定到任务栏的图标）会显示跳转列表，提供同样的常用命令：规则、全局和直连模式，打开 OmniLink 和退出 OmniLink；参见 [Windows 跳转列表](docs/windows-build.md#taskbar-jump-list)。

系统代理覆盖遵循该设置的应用。[main 分支的 macOS 增强模式](docs/enhanced-mode.md)通过虚拟网络接口（TUN）接管不遵循系统代理的应用流量，需安装特权 helper 并获得管理员授权。它与浏览器扩展的 Profile 分流是不同的功能。

可在 **设置 › 全局快捷键** 自定义或清空快捷键，默认全部留空。支持情况和使用方式见[全局快捷键](docs/hotkeys.md)。

桌面 App 每隔几小时检查一次新版本。在 **设置 › 版本与更新** 里可以查看更新内容；点「更新并重启」后，App 会下载新版本，按发布页的校验和验证（macOS 上还会确认经过 Apple 公证），然后重启到新版本。预览版不会自动更新。

</details>

## 交给 Agent

把这段提示交给你的 Agent：

> 请阅读 https://raw.githubusercontent.com/chenhg5/linker/main/docs/agent-setup.md ，按步骤接入 OmniLink。完成后运行 `omnilink status`，告诉我结果和你能帮我做什么。

或直接配置：

```bash
omnilink skill install
claude mcp add omnilink -- omnilink mcp
```

其他 MCP 客户端可将 `omnilink mcp` 作为 stdio 服务运行。[Agent 接入指南](docs/agent-setup.md)介绍如何寻找 CLI、安装 skill 和检查连接。

| 接口 | 入口 |
| --- | --- |
| **发现命令** | `omnilink schema` 以 JSON 列出命令、参数和退出码。 |
| **解释分流** | `omnilink route explain --host example.com` 显示匹配的规则和线路。 |
| **编辑规则** | `omnilink rule check --rule ...` 只校验不保存；`omnilink rule set --index N --rule ...` 原地修改一条；`omnilink rule types` 列出规则类型和可用策略。 |
| **查看流量** | `omnilink traffic show`、`omnilink conn list`、`omnilink request list`（最近的请求记录；`--q 'github -chrome'` 搜索时多个词都要匹配、`-词` 表示排除，`--collapse` 把连续重复的请求合成一行并显示 ×N；请求页也一样，还可以暂停）、`omnilink stats show`（按天、按月统计流量，可以按 App 或线路看）、`omnilink network show`（当前网络和生效的网络策略）、`omnilink event list`，以及 `omnilink log list` / `omnilink log tail`（内核和 OmniLink 的日志，密钥已隐藏）。`omnilink diag export` 导出一份不含密钥、可以发给支持人员的诊断报告；加 `--profile 15` 还会记录 OmniLink 的时间花在哪里（CPU 占用高或卡住时用）。 |
| **检查实际出口** | `omnilink node locate` 测量出口国家与城市。 |
| **预览修改** | 修改类命令支持 `--dry-run`；配置编辑支持版本检查。 |
| **本地 API** | 详见 [HTTP API 参考](docs/api.md)，凭据应只保留在本机。 |

stdout 不是终端时，CLI 输出 JSON；错误包含代码、说明、建议和是否可重试。修改线路前先读取当前状态，不要在 Agent 日志中暴露订阅与凭据。

## 浏览器 Profile 启动器

可选的 **[Dia / Chromium 扩展](browser-extension/README.md)** 是 macOS 原型，配有独立的本机桥。它复用 OmniLink 现有 CLI 和带认证的浏览器入口，OmniLink 无需理解扩展的业务逻辑。

- 把一个独立 Profile 的全部网页代理流量固定到指定节点，包含手动打开的网站。
- 按名称、国家、城市或订阅搜索线路，支持本地收藏与最近选择。
- 实时检查线路、出口和连接质量，通过后再打开收藏的网站。
- 可选守护启动器打开的标签及可归属的子标签；检测到异常后阻断新请求并关闭这些标签。
- 对明确开启接口的 Profile，本机 Agent 可通过 `omnilink-launcher guide` 和 [Agent API 文档](browser-extension/docs/AGENT.md)进行配置。

这是**尽力而为的会话守护，不是零泄漏防火墙**。手动打开的标签不会自动纳入守护；完整重启浏览器后恢复的标签需从启动器重新打开。检测延迟、协议覆盖及其他限制见扩展文档。

## 文档

| 指南 | 内容 |
| --- | --- |
| [Agent 接入](docs/agent-setup.md) | 将本机 Agent 连接到 OmniLink。 |
| [配置参考](docs/profile.md) | 节点、策略组、分流规则和导入。 |
| [模块](docs/modules.md) | 整体开关的规则集，支持 Surge `.sgmodule`。 |
| [HTTP API](docs/api.md) | 本地自动化接口约定。 |
| [增强模式](docs/enhanced-mode.md) | TUN、特权 helper 及其边界。 |
| [Xray 内核](docs/xray-core.md) | 可选的外置 Xray 引擎、其限制与实验性 Linux TUN。 |
| [隧道与路由体检（macOS）](docs/network-audit.md) | 只读路由与 DNS 检查、改动记录及恢复边界。 |
| [术语对照](docs/terminology.md) | 界面用词的简体、繁体与英文对照。 |
| [浏览器扩展](browser-extension/README.md) | 安装、配置和验证启动器。 |
| [架构设计](docs/research-architecture.md) | 设计与工程背景。 |
| [更新记录](CHANGELOG.md) | 发布内容与兼容性说明。 |

<details>
<summary><strong>构建、开发与发布</strong></summary>

CLI 需要 Go 1.26+。桌面构建还需要对应平台的原生构建工具；macOS 请安装 Xcode 命令行工具。

```bash
make build        # bin/omnilink，包含所需的 sing-box 功能标签
make vet
make test         # Go race 测试
make preview-app  # macOS 上独立的 OmniLink Preview
```

`make app` 构建 `bin/OmniLink.app`。开发时建议使用 `make preview-app`：它具有独立的 bundle ID、数据目录、API 端口 9098、CLI `omnilink-preview` 和登录项，可与正式 App 并行运行，无需替换正式 App 或改动其配置。

开发界面时运行 `cd web && npm install`，使用独立的 `LINKER_HOME` 启动 `omnilink daemon run`，再以 `LINKER_TOKEN=<daemon.json 中的 token> npm run dev` 启动前端。`make web` 重建内嵌界面。不要提交 daemon token 或真实配置。

版本标签会触发[发布工作流](.github/workflows/release.yml)，打标签前请更新 `CHANGELOG.md`。[Mac 打包脚本](scripts/mac-package.sh)生成安装包，Developer ID 签名与公证依赖发布密钥配置；当前签名方式以工作流为准。发布之后，工作流会在 Linux、Windows 和 macOS 上下载安装包并检查（[scripts/verify-release.sh](scripts/verify-release.sh)：校验和、版本号、`.deb` 与 AppImage 内容、Mac 公证），摘要里列出每个任务排队和运行的时间（[scripts/release-jobs-report.sh](scripts/release-jobs-report.sh)：Mac 任务没排到机器时会直接写明）。要重新检查已发布的版本，可以手动运行工作流并勾选 `verify_only`；两个脚本也能在本地运行（`scripts/verify-release.sh vX.Y.Z`、`scripts/release-jobs-report.sh <run id>`）。

</details>

## 合规使用与风险说明

- **仅限合法、授权的用途。** 请将 OmniLink 用于正当的网络访问、开发和管理，遵守适用法律法规、网络管理规定及服务条款。禁止用于违法活动、未经授权的访问、诈骗、侵权或其他滥用。
- **了解信任边界。** OmniLink 不提供代理服务，也不为第三方服务商背书。节点、订阅和规则由你自行选择，其运营方可能接触流量元数据或未加密内容。
- **不存在绝对保护。** 代理不保证匿名、隐私、安全或任何服务的可访问性。规则错误、线路故障、DNS 行为及浏览器与操作系统限制都会影响结果。增强模式会改变系统网络；浏览器守护存在上文说明的边界。
- **保护凭据与数据。** 妥善保管凭据，审阅配置修改，并备份重要配置。切换线路或自动关闭守护标签可能中断工作，导致未保存内容丢失。
- **按现状提供。** 软件依照 [GPL 许可证](LICENSE)提供，在许可证规定范围内不提供担保。你应对自己的配置方式和使用行为负责。

## 许可证

[GPL-3.0-or-later](LICENSE)。OmniLink 内嵌 sing-box，遵循 GPL-3.0-or-later。OmniLink 是独立项目，与 sing-box 或 Surge 不存在隶属或背书关系。

## 致谢

OmniLink 基于 chenhg5 的 [Linker](https://github.com/chenhg5/linker) 二开，新增了 mihomo 内核支持。感谢原作者打下的 agent 友好基础。

### 托盘图标状态变色（v0.7.5）

Windows 和 Linux 上，托盘图标会随接管状态变色：灰色为未开启，青绿色为
系统代理开启，紫色为增强模式（TUN）开启；两者都开时紫色优先。

### 链路诊断与隐私模式（v0.7.6）

**链路诊断**（更多 → 链路诊断）把一个域名或 IP 从本机到出口的完整路径
摊开：DNS 计划与实时应答、命中的规则、出站组与节点、实测出口，以及
经代理真实请求的连接 / TLS / 首字节分段耗时；还聚合近 15 分钟的失败
连接，可一键添加规则修复（添加前会先确认）。内核未运行时仍可离线解释
规则与 DNS，并明确标注测不到的部分。同一诊断也可用
`omnilink net trace --host chatgpt.com` 或 MCP 的 `trace_host` 工具。

**隐私模式**（左栏底部眼睛按钮，或设置 → 隐私模式）为截图打码：出口
IP 与地区、节点名、订阅名与订阅链接、界面上的域名与 IP 都会遮蔽，
延迟、流量、开关状态、内核类型与套餐到期照常显示。开关保存在后台
服务里，开启时 MCP 工具的返回结果会同步脱敏。关闭后立即恢复明文，
不影响连接。

两个功能的设计参考了 [Xrose](https://github.com/zuoxinyu/xrose)
（与 OmniLink 同为 GPL-3.0），实现为原创。

### 订阅点选切换与添加三方式（v0.7.8）

点订阅卡片即切换为只用该订阅（FlClash 式）：整份运行配置只编译它的
节点，四内核一致。正在用的卡片有青绿边框、浅青绿底、「使用中」徽章
和对勾。选中状态重启保持（老用户默认第一条），每条订阅记住上次用的
线路，切换失败自动回滚。其他订阅照常更新、显示流量。CLI：
`omnilink sub use --name <名称>`；MCP：`use_subscription`。

添加订阅改为三页签：**链接**（先预览线路数再确认）、**文件**（拖入本地
Clash `.yaml`/`.yml`，副本存入 OmniLink 数据目录，标「本地文件」、不
自动更新、可替换文件）、**二维码**（拖入或粘贴图片，本机用 jsQR 识别、
绝不上传，识别出的 https 链接先确认再保存）。

标题栏更瘦：折叠侧栏按钮移到左上角，侧栏顶部只留图标不留名字，图标
已连接时变青绿、未连接灰蓝，连接状态只在图标下显示一处。

### 仪表盘出口 IP、内存与局域网卡片（v0.7.9）

仪表盘「当前线路」卡改为「当前线路 · 出口」（左上）：出口 IP、国旗、
类型标签（家宽/移动网络/机场/数据中心）和质量徽章（优/中/差），
学 FlClash 的显示。类型与质量按出口 IP 的 ASN 属性判定（数据源
ipquery.io，只发送出口 IP，结果本地缓存一天；查不到显示未知）。
隐私模式下 IP 打码。内核信息移到中排中间，新增内存信息卡（总内存/
应用/内核，Concord/Xray 外置进程单独计量，内置内核显示「内置」）。
出站模式改为横排胶囊并入系统代理卡；左下卡显示内网 IP 和局域网
代理开关（接现有 allow-lan 设置）。

### 更大的窗口与位置记忆（v0.7.10）

主窗口默认以 1280×860 打开，并记住上次关闭时的大小和位置（含最大
化状态），下次打开恢复；记住的位置超出当前屏幕时自动收回可见范围。
出口卡去掉节点名下重复的地点行和右侧眼睛图标，打码统一走侧栏
隐私开关。
