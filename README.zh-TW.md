<div align="center">
  <img src="cmd/linker-app/build/icon-256.png" width="112" alt="OmniLink 應用圖示" />
  <h1>OmniLink</h1>
  <p><strong>給人和 Agent 用的雙核心代理用戶端。</strong></p>
  <p>sing-box + mihomo 內建 · 桌面應用 · CLI · 本地 API · MCP</p>
  <p><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <strong>繁體中文</strong></p>
  <p>
    <a href="https://github.com/gaoyangjie404/OmniLink/releases/latest"><img src="https://img.shields.io/github/v/release/gaoyangjie404/OmniLink?style=flat-square&color=7891ad" alt="最新版本" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-7891ad?style=flat-square" alt="授權：GPL-3.0-or-later" /></a>
  </p>
  <p><a href="https://github.com/gaoyangjie404/OmniLink/releases/latest">下載</a> · <a href="#快速開始">快速開始</a> · <a href="docs/agent-setup.md">連接你的 Agent</a></p>
</div>

---

OmniLink 是 [Linker](https://github.com/chenhg5/linker) 的二次開發版本，新增了第二個代理核心。**sing-box** 和 **mihomo** 都編譯在同一個 exe 裡，不用再單獨下載或放置核心檔案，在設定頁「代理核心」一鍵切換。切換時自動重啟核心，新核心啟動失敗會自動回滾。

## 功能

- **雙核心**：sing-box 與 mihomo 內建，設定頁一鍵切換，失敗自動回滾。
- **首頁控制**：開啟/停止按鈕、規則/全域/直連模式、目前線路與延遲、即時流量和各 App 連線。
- **Geo 資料庫**：mihomo 規則需要 GEOIP/GEOSITE 資料時，切換時橫幅裡可直接下載（帶進度和重試），設定頁也有常駐的下載/更新入口。
- **Material UI**：參考 FlClash 的介面——大圓角卡片、膠囊按鈕、延遲綠/黃/紅著色、整頁捲動、深淺色與主題色。
- **覆寫/腳本**：Merge YAML 覆寫與 JavaScript `main(config, profileName)` 腳本，全域和每訂閱各一份，雙核心生效；腳本出錯回退原設定，不阻斷啟動。設計參考 Clash Verge Rev。
- **規則**：規則清單可搜尋過濾（類型/內容/策略），自訂規則優先於訂閱規則，支援規則集引用，雙核心生效。
- **Agent 層**：CLI、本地 HTTP API、MCP 共用同一引擎，AI Agent 能查狀態、切核心/節點、改規則。見 [Agent 接入](docs/agent-setup.md)。
- **訂閱與設定**：匯入分享連結、訂閱和 Clash/mihomo 設定；可讀 YAML 設定檔；設定備份與還原。
- **增強模式（TUN）**：虛擬網卡接管所有 App 流量，包括不認系統代理的軟體。Windows 上目前需要系統管理員權限（彈 UAC），裝一次長期免管理員的服務模式尚未實現。

支援的協定包括 VLESS（REALITY / Vision）、VMess、Shadowsocks（含 2022）、Trojan、Hysteria2、TUIC、SOCKS5、HTTP(S)，以各核心支援為準。

## 下載

Windows amd64 包在 **[最新 Release](https://github.com/gaoyangjie404/OmniLink/releases/latest)**：`OmniLink-v<版本>-windows-amd64.zip` 內含 `OmniLink.exe`（GUI）、`omnilink-cli.exe`（CLI）、說明和 `SHA256SUMS.txt`。兩個核心都在 exe 裡，不用再下載別的東西。

Windows 注意事項：

- 未簽名，首次執行 SmartScreen 可能攔截：點「其他資訊 → 仍要執行」。
- 需要 Microsoft WebView2（Win10/11 一般內建）。
- 啟動前先關其他代理用戶端的系統代理/TUN，免得搶代理。
- 增強模式（TUN）需要系統管理員權限，會彈 UAC。

其他平台請從原始碼建置（見下）；目前預編譯包只發布 Windows amd64。

## 快速開始

1. 解壓執行 `OmniLink.exe`。
2. 匯入訂閱或分享連結。
3. 首頁點「開啟」（預設 sing-box 核心），確認能上網。
4. 可選：設定頁「代理核心」切到 **mihomo**；出現 geo 資料庫下載橫幅時點下載，下完自動完成切換。
5. 首頁「停止」可中斷連線，不結束應用。

## 從原始碼建置

需要 Go 和 Node.js。

```bash
make web          # 建置 React 前端到 internal/webui/dist
make windows-app  # 交叉編譯 Windows GUI（預設 amd64）
```

前端產物嵌進 Go 二進位，改了 `web/src` 必須先跑 `make web`。Windows GUI 以 GUI 子系統連結，不彈黑視窗。

## 合理使用

僅用於合法、授權的網路存取與管理，遵守適用法律和服務條款。OmniLink 不提供代理服務；節點、訂閱和規則由你自己選擇，其營運方可能看到流量中繼資料。代理不保證匿名或能存取任何服務。軟體按 GPL 授權「按原樣」提供，不附帶擔保。

## 授權

[GPL-3.0-or-later](LICENSE)。OmniLink 內建 sing-box 與 mihomo，均為 GPL-3.0-or-later。本專案為獨立專案，與 sing-box、mihomo、Clash Verge Rev、FlClash 無隸屬或背書關係；覆寫與規則功能參考了它們的設計。

## 致謝

OmniLink 基於 chenhg5 的 [Linker](https://github.com/chenhg5/linker) 二次開發，新增 mihomo 核心支援與上述功能。感謝原作者打下的 agent 友好基礎。
