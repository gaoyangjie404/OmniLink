<div align="center">
  <img src="cmd/linker-app/build/icon-256.png" width="112" alt="OmniLink 應用程式圖示" />
  <h1>OmniLink</h1>
  <p><strong>看清網路，掌握每一條線路。</strong></p>
  <p>面向使用者與 Agent 的代理用戶端。桌面 App · 命令列 · 本機 API · MCP</p>
  <p><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <strong>繁體中文</strong></p>
  <p>
    <a href="https://github.com/gaoyangjie404/OmniLink/releases/latest"><img src="https://img.shields.io/github/v/release/gaoyangjie404/OmniLink?style=flat-square&color=7891ad" alt="最新版本" /></a>
    <a href="https://github.com/gaoyangjie404/OmniLink/actions/workflows/ci.yml"><img src="https://github.com/gaoyangjie404/OmniLink/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-7891ad?style=flat-square" alt="授權條款：GPL-3.0-or-later" /></a>
  </p>
  <p><a href="https://github.com/gaoyangjie404/OmniLink/releases/latest">下載</a> · <a href="#快速開始">快速開始</a> · <a href="docs/agent-setup.md">連接 Agent</a> · <a href="#文件">文件</a></p>
</div>

---

<p align="center">
  <img src="docs/assets/linker-home.png" width="1000" alt="OmniLink 桌面首頁：即時流量、目前線路、網路健檢與應用程式連線。" />
  <br />
  <sub>OmniLink macOS 版 · 簡體中文介面</sub>
</p>

OmniLink 讓桌面操作和 Agent 自動化共用同一個代理引擎。你可以查看流量去向，為應用程式和網站選擇線路，透過可讀的 YAML 設定、JSON 命令列或本機 API 檢查結果。專案以 [sing-box](https://sing-box.sagernet.org/) 為核心，設計參考 Surge。

**桌面 App：** macOS、Windows，介面有繁體中文、简体中文和 English（跟隨系統，或在設定裡選擇）。**命令列：** macOS、Windows、Linux。下文介紹 `main` 分支的功能，各版本實際包含的內容請查看[更新紀錄](CHANGELOG.md)。

## OmniLink 能做什麼

| | 功能 |
| --- | --- |
| **看清網路** | 查看即時流量與應用程式連線，進行網路健檢，解釋請求符合哪條規則、使用哪個節點；在「日誌」頁查看核心和 OmniLink 的日誌（金鑰已隱藏）。 |
| **決定流量去向** | 讓應用程式和網站使用固定節點、指定國家、自動最快線路、直連或封鎖；支援規則、全域、直連模式。 |
| **依實測結果選線路** | 測量節點實際出口的國家與城市；自動選路參考真實下載速度，而非只看延遲。 |
| **區域網路裝置閘道** | 手機、電視、遊戲機把閘道和 DNS 設成這台電腦，所有 TCP 和 UDP 都走 OmniLink（[閘道模式](docs/lan-devices.md#gateway-mode)；需要增強模式，只在可信網路開啟）。 |
| **多個代理連接埠** | 開啟更多本機連接埠（[listener](docs/profile.md#listeners-and-sub-rules)），每個連接埠有自己的子規則表或線路，例如每個專案或裝置一個連接埠。 |
| **使用自己的設定** | 匯入分享連結、訂閱與 Clash/mihomo 設定，管理規則訂閱和可讀的 YAML 設定檔。 |
| **交給 Agent 操作** | 透過 CLI、本機 HTTP API、MCP 服務及可安裝的 skill 操作同一引擎，支援結構化輸出與修改預覽。 |
| **區分瀏覽器 Profile** | 選用的 Dia/Chromium 擴充功能將獨立 Profile 固定到指定節點，在開啟網站前檢查連線。 |

**支援協定：** VLESS（REALITY / Vision）、VMess、Shadowsocks（含 2022 與支援的外掛）、Trojan、Hysteria2、TUIC、SOCKS5、HTTP(S)。支援 WebSocket、gRPC、HTTP/2、HTTPUpgrade 傳輸及 uTLS 指紋。設定方式與限制見[設定參考](docs/profile.md)。

## 雙內核與 OmniLink 新增功能

OmniLink 在同一個應用裡內置**兩個代理內核**：sing-box 與 mihomo。在**設定 → 代理內核**一鍵切換；切換會重啟內核，新內核啟動失敗時自動回滾到原內核。無需另行下載 mihomo 二進位。

- **Geo 資料庫** — mihomo 規則用到 GEOIP/GEOSITE 時，OmniLink 提供一鍵下載（切換時橫幅提示，設定頁也有常駐入口），帶進度與重試。
- **首頁控制** — 首頁開啟/停止按鈕可在不退出應用的情況下斷開連線；介面為參考 FlClash 的 Material 風格，延遲顏色標識、整頁捲動。
- **Merge / Script 覆寫** — 全域與每訂閱各一份 YAML Merge 與 JavaScript Script 覆寫（設計參考 Clash Verge Rev），雙內核生效；腳本出錯回退原設定。
- **規則** — 規則列表搜尋過濾、優先於訂閱規則的自訂規則、規則集引用，雙內核生效。

### 三內核、首頁煥新與應用程式內更新

在上面的雙內置內核之外，OmniLink 現在還提供**第三個內核 Xray**，並更新了介面：

- **Xray 內核（外置引擎）** — Xray 不編譯進 OmniLink 主程式，而是以獨立的、固定版本的上游引擎執行（Windows 上為應用程式同目錄的 `xray-engine.exe`，或其他平台安裝在應用程式/CLI 旁的配套引擎；見 [Xray 內核](docs/xray-core.md)）。支援 VLESS（Vision / REALITY / XHTTP）、VMess、Shadowsocks、Trojan 與 SOCKS/HTTP 出站。在**設定 → 代理內核**切換失敗會自動回滾；引擎缺失時設定頁會顯示不可用原因。
- **Xray 增強模式** — 實驗性 TUN 支援**僅限 Linux**（受保護、需管理員預置；見 [docs/xray-core.md](docs/xray-core.md)）。**Windows（及 macOS）上 Xray 沒有增強模式**，需要 TUN 時請用 sing-box 或 mihomo。
- **Concord 核心（試驗，外置引擎）** — 第四個試驗核心：[Concord](https://github.com/concord-net/concord) v0.1.0+3，固定版本並校驗 SHA256，以應用程式同目錄的 `concord-engine.exe` 執行（請保持它與 `xray-engine.exe`、`resources/` 都在 `OmniLink.exe` 旁邊，不要把主程式單獨移走）。它讀與 mihomo 相同的 Clash YAML，smart 組原生支援；目前**只支援系統代理**（沒有增強模式/TUN）。它不支援的節點會被略過並明確提示；切換會掏空某個組時自動回滾。上游二進位未簽名，首次執行 SmartScreen/防毒可能警告。見 [Concord 核心](docs/concord-core.md)。
- **iOS 化首頁與懸浮玻璃底欄** — 首頁上方為連線狀態大卡片，下方為目前線路與即時流量卡片，底部置中懸浮半透明玻璃導航（首頁 · 節點 · 訂閱 · 設定 · 更多）。點擊左上角 OmniLink 品牌回首頁；點擊最快線路直接切換。
- **內核資訊卡** — 首頁顯示目前內核與版本、系統代理位址、混合代理連接埠、運行時間和規則數量，旁邊是縮小版網路健檢卡（含活躍連線數）；目前線路卡還顯示出口 IP 的服務商與位置。
- **MiSans 字型** — 介面使用圓潤的 MiSans 字型（子集隨應用程式打包），回退字型以中文優先。
- **應用程式內一鍵更新** — 有新版本時，**設定 → 版本與更新**顯示「更新到 vX」：應用程式內下載帶進度，對照發布的 `SHA256SUMS` 校驗，替換程式並自動重新啟動，失敗自動回滾。更新檢查指向**本倉庫**（[gaoyangjie404/OmniLink](https://github.com/gaoyangjie404/OmniLink/releases/latest)）；發布資產命名為 `OmniLink_<version>_windows_amd64.exe` 並附 `SHA256SUMS`。
- **命令面板與寬螢幕側邊欄** — 按 **Cmd/Ctrl+K** 搜尋頁面與常用動作（切換模式、測速、系統代理與增強模式開關）。視窗寬度 1100px 及以上可顯示選用的左側邊欄替代底欄。彈出視窗支援 Esc 關閉與焦點鎖定；請求、日誌、位置頁的篩選條件在切換頁面時保留。

## 下載

從 **[最新版本頁面](https://github.com/gaoyangjie404/OmniLink/releases/latest)** 下載程式與 `SHA256SUMS` 校驗碼檔案。

| 平台 | 安裝套件 | 使用方式 |
| --- | --- | --- |
| **macOS · Apple 晶片與 Intel** | `OmniLink_<version>_macos.dmg` | 開啟磁碟映像檔，將 OmniLink 拖入「應用程式」。亦提供通用版與各晶片版本的 ZIP。 |
| **Windows · x64** | `OmniLink_<version>_windows_amd64.exe` | 執行桌面 App，需要 Microsoft WebView2。 |
| **Windows · ARM64** | `OmniLink_<version>_windows_arm64.exe` | ARM Windows 裝置使用此版本，需要 WebView2。 |
| **Linux · x64 / ARM64（Debian、Ubuntu）** | `OmniLink_<version>_linux_<arch>.deb` | `sudo apt install ./OmniLink_<version>_linux_<arch>.deb`。包含 `omnilink` 命令列；更新透過新的安裝套件。 |
| **Linux · x64 / ARM64（Fedora）** | `OmniLink_<version>_linux_<arch>.rpm` | `sudo dnf install ./OmniLink_<version>_linux_<arch>.rpm`。包含 `omnilink` 命令列；更新透過新的安裝套件。Fedora 上的增強模式尚未驗證。 |
| **Linux · x64 / ARM64（任意發行版）** | `OmniLink_<version>_linux_<arch>.AppImage` | `chmod +x` 後執行，可自動更新。需要把 `omnilink` 放進 `PATH` 時請用命令列壓縮檔。 |
| **OpenWrt 路由器 · arm64 / armv7 / x86-64** | `omnilink_<version>_openwrt_<arch>.ipk` | 在路由器上 `opkg install`，為整個區域網路代理。見 [在 OpenWrt 上執行 OmniLink](docs/openwrt.md)（英文）。 |
| **Android · 手機與平板（Android 8.0 以上）** | `OmniLink_<version>_android_arm64-v8a.apk` | 在手機上下載後開啟即可安裝（系統詢問時允許瀏覽器或檔案管理員安裝應用程式）。`_android_universal.apk` 所有裝置都能安裝。OmniLink 以 VPN 方式執行；新版 APK 可直接覆蓋安裝，線路會保留。見 [OmniLink Android 版](android/README.md)（英文）。 |
| **Linux 伺服器（無桌面）· x64 / ARM64** | `omnilink_<version>_linux_<arch>.tar.gz` | `sudo ./omnilink-linux-<arch> server install`：安裝為 systemd 服務，用瀏覽器管理。見 [在 Linux 伺服器上執行 OmniLink](docs/linux-server.md)（英文）。 |
| **命令列 · macOS / Windows / Linux** | `omnilink_<version>_<os>_<arch>` 壓縮檔 | 解壓縮程式，將其所在目錄加入 `PATH`。 |

部分 macOS 建置使用 ad-hoc 簽章，部分 Windows 建置尚未簽章。安裝前請查看版本說明、核對校驗碼，並仔細閱讀作業系統的安全提示。OmniLink 提供用戶端軟體，節點或訂閱需由你自行合法取得。

## 快速開始

1. 開啟 OmniLink，匯入節點連結或訂閱。
2. 選擇線路，啟用系統代理。依應用程式或網站分流時使用**規則模式**。
3. 在「應用程式」或「網站」中設定各自的流量去向，透過即時連線與網路健檢確認效果。

在 macOS 上，開啟 App 會將內建 CLI 連結到 `~/.local/bin`。執行下列命令時請保持 App 執行，必要時將該目錄加入 `PATH`。其他平台可使用命令列壓縮檔；不使用桌面 App 時，在另一個終端機執行 `omnilink daemon run` 啟動服務。

```bash
omnilink status
omnilink node list
omnilink node test --group Proxy
omnilink route explain --host api.openai.com --process Cursor
omnilink conn list
```

也可以從終端機匯入並選擇自己的線路：

```bash
# 請將佔位內容替換為你合法取得的訂閱網址與實際節點名稱。
omnilink sub add --name my-subscription --url "https://your-subscription-url" --group Proxy
omnilink core start --system-proxy
omnilink group select --group Proxy --member "YOUR_NODE_NAME"
```

請妥善保管訂閱網址、節點憑證與 API token。

<details>
<summary><strong>資料目錄與網路模式</strong></summary>

| 平台 | 預設資料目錄 |
| --- | --- |
| macOS | `~/Library/Application Support/omnilink` |
| Windows | `%AppData%\omnilink` |
| Linux | `~/.config/omnilink` |

使用 `LINKER_HOME` 或 `--home` 可以指定其他目錄。桌面 App 在處理程序內執行 daemon；關閉視窗後仍會繼續執行，需要停止時請從選單列或系統匣結束程式。選單列（系統匣）選單還能切換模式、系統代理、增強模式和主要策略群組的線路（含延遲），顯示網速，並複製終端機代理指令。其中的 **應用程式和網站** 子選單可以改每個有單獨線路的應用程式、網站類別、網站或規則清單（在應用程式和網站頁設定）用哪條線路，選項和這兩頁一樣：最多十列，最近十分鐘用過的應用程式排在前面，其餘按 **更多…** 開啟對應頁面。在 macOS 上，最上面一列是 **目前的應用程式**，也就是最前面的那個應用程式（需要 OmniLink 看過它連網），沒有單獨線路的應用程式也會顯示；macOS 告訴 OmniLink 哪個應用程式在最前面不需要任何權限。在 Windows 上，以滑鼠右鍵按一下工作列上的 OmniLink 圖示（或釘選到工作列的圖示）會顯示捷徑清單，提供同樣的常用命令：規則、全域和直連模式，開啟 OmniLink 和結束 OmniLink；參見 [Windows 捷徑清單](docs/windows-build.md#taskbar-jump-list)。

系統代理涵蓋遵循該設定的應用程式。[main 分支的 macOS 增強模式](docs/enhanced-mode.md)透過虛擬網路介面（TUN）處理不遵循系統代理的應用程式流量，需安裝特權 helper 並取得管理員授權。它與瀏覽器擴充功能的 Profile 分流是不同的功能。

可在 **設定 › 全域快捷鍵** 自訂或清空快捷鍵，預設全部留空。支援情況與使用方式見[全域快捷鍵](docs/hotkeys.md)。

桌面 App 每隔幾小時檢查一次新版本。在 **設定 › 版本與更新** 可以查看更新內容；點「更新並重新啟動」後，App 會下載新版本，依發布頁的校驗和驗證（macOS 上還會確認經過 Apple 公證），然後重新啟動到新版本。預覽版不會自動更新。

</details>

## 交給 Agent

把這段提示交給你的 Agent：

> 請閱讀 https://raw.githubusercontent.com/chenhg5/linker/main/docs/agent-setup.md ，依步驟連接 OmniLink。完成後執行 `omnilink status`，告訴我結果與你能協助的事情。

或直接設定：

```bash
omnilink skill install
claude mcp add omnilink -- omnilink mcp
```

其他 MCP 用戶端可將 `omnilink mcp` 作為 stdio 服務執行。[Agent 連接指南](docs/agent-setup.md)介紹如何尋找 CLI、安裝 skill 與檢查連線。

| 介面 | 入口 |
| --- | --- |
| **探索命令** | `omnilink schema` 以 JSON 列出命令、參數與結束代碼。 |
| **解釋分流** | `omnilink route explain --host example.com` 顯示符合的規則與線路。 |
| **編輯規則** | `omnilink rule check --rule ...` 只驗證不儲存；`omnilink rule set --index N --rule ...` 原地修改一條；`omnilink rule types` 列出規則類型與可用策略。 |
| **查看流量** | `omnilink traffic show`、`omnilink conn list`、`omnilink request list`（最近的請求記錄；`--q 'github -chrome'` 搜尋時多個詞都要符合、`-詞` 表示排除，`--collapse` 把連續重複的請求合成一列並顯示 ×N；請求頁也一樣，還可以暫停）、`omnilink stats show`（按天、按月統計流量，可按 App 或線路看）、`omnilink network show`（目前網路與生效的網路策略）、`omnilink event list`，以及 `omnilink log list` / `omnilink log tail`（核心和 OmniLink 的日誌，金鑰已隱藏）。`omnilink diag export` 匯出一份不含金鑰、可以傳給支援人員的診斷報告；加上 `--profile 15` 還會記錄 OmniLink 的時間花在哪裡（CPU 占用高或卡住時使用）。 |
| **檢查實際出口** | `omnilink node locate` 測量出口國家與城市。 |
| **預覽修改** | 修改類命令支援 `--dry-run`；設定編輯支援版本檢查。 |
| **本機 API** | 詳見 [HTTP API 參考](docs/api.md)，憑證應僅保留在本機。 |

stdout 不是終端機時，CLI 輸出 JSON；錯誤包含代碼、說明、建議與是否可重試。修改線路前先讀取目前狀態，不要在 Agent 紀錄中暴露訂閱與憑證。

## 瀏覽器 Profile 啟動器

選用的 **[Dia / Chromium 擴充功能](browser-extension/README.md)** 是 macOS 原型，配有獨立的本機橋接程式。它重用 OmniLink 現有的 CLI 與需驗證身分的瀏覽器入口，OmniLink 不需要理解擴充功能的業務邏輯。

- 將一個獨立 Profile 的全部網頁代理流量固定到指定節點，包含手動開啟的網站。
- 依名稱、國家、城市或訂閱搜尋線路，支援本機收藏與最近選擇。
- 即時檢查線路、出口與連線品質，通過後才開啟收藏的網站。
- 可選擇守護由啟動器開啟的分頁及可辨識歸屬的子分頁；偵測到異常後封鎖新請求並關閉這些分頁。
- 對明確啟用介面的 Profile，本機 Agent 可透過 `omnilink-launcher guide` 與 [Agent API 文件](browser-extension/docs/AGENT.md)進行設定。

這是**盡力而為的工作階段守護，不是零洩漏防火牆**。手動開啟的分頁不會自動納入守護；完整重新啟動瀏覽器後還原的分頁需從啟動器重新開啟。偵測延遲、協定涵蓋範圍及其他限制見擴充功能文件。

## 文件

| 指南 | 內容 |
| --- | --- |
| [Agent 連接](docs/agent-setup.md) | 將本機 Agent 連接到 OmniLink。 |
| [設定參考](docs/profile.md) | 節點、策略群組、分流規則與匯入。 |
| [模組](docs/modules.md) | 整體開關的規則集，支援 Surge `.sgmodule`。 |
| [HTTP API](docs/api.md) | 本機自動化介面約定。 |
| [增強模式](docs/enhanced-mode.md) | TUN、特權 helper 及其邊界。 |
| [Xray 內核](docs/xray-core.md) | 選用的外置 Xray 引擎、其限制與實驗性 Linux TUN。 |
| [隧道與路由健檢（macOS）](docs/network-audit.md) | 唯讀路由與 DNS 檢查、變更記錄及復原邊界。 |
| [術語對照](docs/terminology.md) | 介面用詞的繁體、簡體與英文對照。 |
| [瀏覽器擴充功能](browser-extension/README.md) | 安裝、設定與驗證啟動器。 |
| [架構設計](docs/research-architecture.md) | 設計與工程背景。 |
| [更新紀錄](CHANGELOG.md) | 發布內容與相容性說明。 |

<details>
<summary><strong>建置、開發與發布</strong></summary>

CLI 需要 Go 1.26+。桌面建置還需要對應平台的原生建置工具；macOS 請安裝 Xcode 命令列工具。

```bash
make build        # bin/omnilink，包含所需的 sing-box 功能標籤
make vet
make test         # Go race 測試
make preview-app  # macOS 上獨立的 OmniLink Preview
```

`make app` 建置 `bin/OmniLink.app`。開發時建議使用 `make preview-app`：它具有獨立的 bundle ID、資料目錄、API 連接埠 9098、CLI `omnilink-preview` 與登入項目，可與正式 App 同時執行，不需替換正式 App 或改動其設定。

開發介面時執行 `cd web && npm install`，使用獨立的 `LINKER_HOME` 啟動 `omnilink daemon run`，再以 `LINKER_TOKEN=<daemon.json 中的 token> npm run dev` 啟動前端。`make web` 重新建置內嵌介面。不要提交 daemon token 或真實設定檔。

版本標籤會觸發[發布工作流程](.github/workflows/release.yml)，加上標籤前請更新 `CHANGELOG.md`。[Mac 打包指令碼](scripts/mac-package.sh)產生安裝套件，Developer ID 簽章與公證依賴發布金鑰設定；目前的簽章方式以工作流程為準。發布之後，工作流程會在 Linux、Windows 和 macOS 上下載安裝套件並檢查（[scripts/verify-release.sh](scripts/verify-release.sh)：校驗和、版本號、`.deb` 與 AppImage 內容、Mac 公證），摘要裡列出每個工作排隊和執行的時間（[scripts/release-jobs-report.sh](scripts/release-jobs-report.sh)：Mac 工作沒排到機器時會直接寫明）。要重新檢查已發布的版本，可以手動執行工作流程並勾選 `verify_only`；兩個指令碼也能在本機執行（`scripts/verify-release.sh vX.Y.Z`、`scripts/release-jobs-report.sh <run id>`）。

</details>

## 合規使用與風險說明

- **僅限合法、經授權的用途。** 請將 OmniLink 用於正當的網路存取、開發與管理，遵守適用法律、網路管理規範及服務條款。禁止用於違法活動、未經授權的存取、詐騙、侵權或其他濫用。
- **了解信任邊界。** OmniLink 不提供代理服務，也不為第三方服務商背書。節點、訂閱與規則由你自行選擇，其營運方可能接觸流量中繼資料或未加密內容。
- **不存在絕對保護。** 代理不保證匿名、隱私、安全或任何服務的可存取性。規則錯誤、線路故障、DNS 行為及瀏覽器與作業系統限制都會影響結果。增強模式會改變系統網路；瀏覽器守護存在上文說明的邊界。
- **保護憑證與資料。** 妥善保管憑證，檢視設定修改，並備份重要設定檔。切換線路或自動關閉受守護分頁可能中斷工作，導致未儲存內容遺失。
- **依現狀提供。** 軟體依照 [GPL 授權條款](LICENSE)提供，於授權條款規定範圍內不提供擔保。你應對自己的設定方式與使用行為負責。

### 訂閱點選切換與新增三方式（v0.7.8）

點訂閱卡片即切換為只用該訂閱：整份執行設定只編譯它的節點。正在用
的卡片有青綠邊框、淺青綠底、「使用中」徽章和對勾；選擇重啟保持，
切換失敗自動回滾。新增訂閱改為三頁籤：連結（先預覽線路數）、檔案
（拖入本機 Clash YAML，副本存入資料目錄，標「本機檔案」、不自動
更新）、QR Code（拖入或貼上圖片，本機識別不上傳，連結先確認再儲存）。
標題列左上角為摺疊側欄按鈕，側欄頂部只留圖示，已連線時變青綠。

## 授權條款

[GPL-3.0-or-later](LICENSE)。OmniLink 內嵌 sing-box，遵循 GPL-3.0-or-later。OmniLink 是獨立專案，與 sing-box 或 Surge 不存在隸屬或背書關係。

### 儀表板出口 IP、記憶體與區域網路卡片（v0.7.9）

儀表板「目前線路」卡改為「目前線路 · 出口」（左上）：出口 IP、國旗、
類型標籤（家寬/行動網路/機場/資料中心）和品質徽章（優/中/差），
學 FlClash 的顯示。類型與品質按出口 IP 的 ASN 屬性判定（資料源
ipquery.io，只傳送出口 IP，結果本機快取一天；查不到顯示未知）。
隱私模式下 IP 打碼。核心資訊移到中排中間，新增記憶體資訊卡（總記憶體/
應用/核心，Concord/Xray 外置程序單獨計量，內置核心顯示「內置」）。
出站模式改為橫排膠囊併入系統代理卡；左下卡顯示內網 IP 和區域網路
代理開關（接現有 allow-lan 設定）。

### 更大的視窗與位置記憶（v0.7.10）

主視窗預設以 1280×860 開啟，並記住上次關閉時的大小和位置（含最大
化狀態），下次開啟恢復；記住的位置超出目前螢幕時自動收回可見範圍。
出口卡去掉節點名下重複的地點行和右側眼睛圖示，遮罩統一走側欄
隱私開關。
