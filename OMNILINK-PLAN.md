# OmniLink 开工清单（基于 OmniLink 代码实读，2026-12-17）

## 关键发现

- 内核抽象层已存在：`internal/core/core.go` 的 `Core` 接口（Name/Version/Check/Start/Stop/Running/Groups/Select/Test），注释明确写了 mihomo、Xray 可加在同一接口后。
- 可选能力接口：Stats（流量/连接）、LogSource、DNSResolver、Fetcher、Downloader、History、GroupProber、RuleChecker、ForwardingStarter 等，按需实现。
- 内核注入点只有两处：`cmd/linker/main.go` 和 `cmd/linker-app/main.go` 里 `cli.NewCore = func() core.Core { return singbox.New() }`，daemon 通过 `daemon.Config{Core: ...}` 接收。
- 配置编译：`internal/compile/singbox.go` 的 `SingBox(profile.Resolved, Options)` 把 profile 编译成 sing-box JSON；mihomo 需要平行的 `Mihomo()` 编译器输出 YAML。
- profile 已有 clash.go（Clash 配置导入），节点模型与 Clash 接近，翻译成本低于预期。

## 要写的新代码

1. `internal/core/mihomo/`：子进程管理（下载/校验/启停 mihomo 二进制）+ external-controller API 客户端，实现 Core 接口；Stats/LogSource 等可选接口按需补。
2. `internal/compile/mihomo.go`：profile.Resolved → mihomo YAML（节点、策略组、规则、DNS、TUN、入站端口）。
3. 内核选择：profile/设置里加 core 字段（sing-box|mihomo），daemon 按选择实例化；切换时停旧起新、失败回滚。
4. CLI/MCP/API：加 `core list/switch/status`，status 里带当前内核名。
5. GUI：设置页加内核切换入口（最小改动）。

## 复用现成的

- profile 模型、订阅导入（含 Clash 格式）、规则集管理、系统代理、托盘、备份/WebDAV、更新检查、agent 接口层全部不用动。
- singbox 实现的测试结构可抄：core/mihomo 照着写 probe/fallback 等测试。

## 顺序

1. 先只做 core/mihomo + compile/mihomo，CLI 里能手动指定内核跑通订阅（无 GUI）。
2. 再接 daemon 切换逻辑和回滚。
3. 最后加 GUI 入口和 MCP core 命令。

## 已完成（2026-12-17 夜，分支 omnilink-mihomo）

- `internal/compile/mihomo.go`：profile → mihomo YAML（节点/策略组/规则/DNS/端口/监听器/TUN/规则集 provider/子规则表）；不支持的构造给 warning（smart 组近似 url-test、PROTOCOL/SUBNET 跳过并警告、GEOIP/GEOSITE 需 mihomo 首次启动下载 geo 数据库）。
- `internal/core/mihomo/`：子进程管理 + external-controller 客户端，实现 Core + Stats + ConnCounter + LogSource。二进制查找顺序：`LINKER_MIHOMO_BIN` → OmniLink 同目录 `mihomo.exe` → 数据目录 `mihomo.exe` → PATH；找不到时报错说明放哪，不自动下载。配置写到数据目录 `mihomo/config.yaml`（0600）。
- 内核选择：profile `core: sing-box|mihomo`（缺省 sing-box，行为不变）；daemon 按选择编译/检查/启动，运行中切换停旧起新，失败回滚到旧内核+旧 profile。mihomo 不进 OmniLink Helper，自己做 TUN（Windows 需管理员权限运行 OmniLink）。
- CLI：`omnilink core list|status|switch --core mihomo [--dry-run]`，`omnilink settings set --core ...`。API：`GET /v1/core`、`POST /v1/core/switch`，settings 带 `core`。MCP：`list_cores` / `switch_core`。GUI：设置页「代理内核」一行（sing-box/mihomo 分段选择）。
- 测试：compile/mihomo、core/mihomo（httptest 假 controller）、daemon 切换+回滚（含 -race）。`make vet` 全过；`make test` 仅剩沙箱环境失败（UDP operation not permitted 的 sing-box e2e/DNS、helper 路径信任），与本次改动无关的包全过。

## 早上验证步骤（Windows）

1. 下载两个 exe 放同一文件夹：`omnilink-app-windows-amd64.exe`（GUI）和 `omnilink-windows-amd64.exe`（CLI）。未签名，SmartScreen 点「更多信息 → 仍要运行」；需要 WebView2。
2. 去 https://github.com/MetaCubeX/mihomo/releases 下载 Windows amd64 版 mihomo，改名为 `mihomo.exe`，放同一文件夹。
3. 先关掉 FlClash 的系统代理/TUN，避免端口和系统代理冲突。双击 GUI exe，导入订阅（和 OmniLink 一样），先用默认 sing-box 内核开启，确认能用。
4. 切 mihomo：设置页「代理内核」选 mihomo（或 CLI：`omnilink-windows-amd64.exe core switch --core mihomo`，先加 `--dry-run` 可只验证）。运行中切换会自动重启；失败会自动回滚并报错。
5. 验证：`core status` 看当前内核；浏览器走系统代理打开网页；GUI 里看节点/延迟/连接。切回：设置页选 sing-box 或 `core switch --core sing-box`。
6. TUN（增强模式）在 mihomo 下由 mihomo 自己做，需要以管理员身份运行 OmniLink；先用系统代理模式验证，再试 TUN。

## 已知限制

- mihomo 二进制不内置、不自动下载，必须自己放 `mihomo.exe`。
- smart 策略组在 mihomo 下近似为 url-test；PROTOCOL、SUBNET 规则不支持（会警告跳过）。
- GEOIP/GEOSITE 规则需要 mihomo 首次启动时下载 geo 数据库（需要网络能直连或先用 sing-box 开代理下载一次）。
- 手机端（iOS/Android）不支持 mihomo，profile 里选了会报错。
- 本地提交未推送 GitHub（无推送凭据），分支 `omnilink-mihomo`。
