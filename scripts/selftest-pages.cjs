// Page render self-test: real daemon (temp home, NO subscriptions --
// the v0.5.0 Settings crash case) + built UI in headless Chromium.
// Usage: make build && make web && node scripts/selftest-pages.cjs
// Needs Playwright: cd scripts/ui-smoke && npm ci && npx playwright install chromium
const fs = require("fs"), http = require("http"), os = require("os"), path = require("path");
const { spawn } = require("child_process");
const ROOT = path.join(__dirname, "..");
const BIN = process.env.LINKER_BIN || path.join(ROOT, "bin", "linker");
const DIST = path.join(ROOT, "internal", "webui", "dist");
const { chromium } = require(path.join(ROOT, "scripts", "ui-smoke", "node_modules", "playwright-core"));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const freePort = () => new Promise((res) => { const s = http.createServer(); s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => res(p)); }); });
const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png", ".woff2": "font/woff2" };

async function main() {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), "omnilink-selftest-"));
  const [apiPort, mixedPort] = await Promise.all([freePort(), freePort()]);
  fs.writeFileSync(path.join(home, "profile.yaml"),
    `mode: rule\nlisten: 127.0.0.1:${mixedPort}\nproxies:\n  - {name: Tokyo 01, type: shadowsocks, server: 127.0.0.1, port: 9, method: aes-128-gcm, password: selftest}\n  - {name: Osaka 01, type: shadowsocks, server: 127.0.0.1, port: 9, method: aes-128-gcm, password: selftest}\ngroups:\n  - {name: Proxy, type: select, proxies: [Tokyo 01, Osaka 01, DIRECT]}\nrules:\n  - MATCH,Proxy\n`, { mode: 0o600 });
  const daemon = spawn(BIN, ["--home", home, "daemon", "run", "--addr", `127.0.0.1:${apiPort}`],
    { env: { ...process.env, LINKER_HOME: "", LINKER_SECRETS: "file" }, stdio: "ignore" });
  try {
    const epFile = path.join(home, "daemon.json");
    for (let i = 0; i < 100 && !fs.existsSync(epFile); i++) await sleep(100);
    const ep = JSON.parse(fs.readFileSync(epFile, "utf8"));
    let testCalls = 0;
    const ui = http.createServer((req, res) => {
      // Fake latency retest: count calls, flip the order (Osaka fastest).
      if (req.url.startsWith("/v1/test") && req.method === "POST") {
        testCalls++;
        req.resume();
        req.on("end", () => {
          res.writeHead(200, { "Content-Type": "application/json" });
          res.end(JSON.stringify({ url: "https://example.invalid", results: [
            { name: "Osaka 01", ms: 80 }, { name: "Tokyo 01", ms: 150 }] }));
        });
        return;
      }
      if (req.url.startsWith("/__selftest/test-calls")) {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ calls: testCalls }));
        return;
      }
      // Fake delays so Home's fastest-lines list has clickable rows.
      if (req.url.startsWith("/v1/delays")) {
        const at = new Date().toISOString();
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ delays: { "Tokyo 01": { ms: 96, at }, "Osaka 01": { ms: 120, at } } }));
        return;
      }
      // Fake a newer release so the Settings version row shows the
      // one-click "Update to vX" button (never clicked: no download).
      if (req.url.startsWith("/v1/update") && req.method === "GET") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ current: "v0.6.7", latest: "v9.9.9", newer: true,
          asset: "OmniLink_v9.9.9_windows_amd64.exe", can_install: true, reminders: true,
          url: "https://example.invalid/release" }));
        return;
      }
      if (req.url.startsWith("/v1/")) {
        const up = http.request({ host: "127.0.0.1", port: apiPort, path: req.url, method: req.method,
          headers: { ...req.headers, host: `127.0.0.1:${apiPort}`, authorization: `Bearer ${ep.token}` } },
          (r) => { res.writeHead(r.statusCode, r.headers); r.pipe(res); });
        up.on("error", (e) => { res.writeHead(502); res.end(String(e)); });
        req.pipe(up); return;
      }
      let file = path.normalize(path.join(DIST, decodeURIComponent(req.url.split("?")[0])));
      if (!file.startsWith(DIST) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) file = path.join(DIST, "index.html");
      res.writeHead(200, { "Content-Type": TYPES[path.extname(file)] || "application/octet-stream" });
      fs.createReadStream(file).pipe(res);
    });
    const uiPort = await new Promise((r) => ui.listen(0, "127.0.0.1", () => r(ui.address().port)));
    const base = `http://127.0.0.1:${uiPort}`;
    const cfg = await (await fetch(`${base}/v1/override-config`)).json();
    console.log("override-config subscriptions:", JSON.stringify(cfg.subscriptions));
    if (!Array.isArray(cfg.subscriptions)) throw new Error("subscriptions is not an array");
    const browser = await chromium.launch();
    const page = await browser.newPage({ viewport: { width: 1100, height: 800 } });
    const errors = [];
    page.on("pageerror", (e) => errors.push(String(e)));
    await page.goto(base, { waitUntil: "networkidle" });
    for (const name of ["Settings", "设置", "Home", "首页", "Rules", "规则"]) {
      const link = page.getByText(name, { exact: true }).first();
      if (await link.count()) { await link.click(); await page.waitForTimeout(1200); }
      const body = await page.locator("body").innerText();
      if (/temporarily|暂时无法显示|暫時無法顯示/i.test(body)) throw new Error(`error screen on ${name}`);
      console.log("PASS render", name);
    }
    await page.getByText(/Settings|设置/).first().click();
    await page.waitForTimeout(1200);
    const body = await page.locator("body").innerText();
    if (!/Override|覆写|覆寫|Merge/.test(body)) throw new Error("override section missing on Settings: " + body.slice(-500));
    console.log("PASS settings override section");
    const updBtn = page.locator("[data-update-now]");
    if (!(await updBtn.count())) throw new Error("one-click update button missing on Settings");
    const updText = await updBtn.first().innerText();
    if (!/更新到 v9\.9\.9|Update to v9\.9\.9/.test(updText)) throw new Error("update button label wrong: " + updText);
    console.log("PASS settings one-click update button:", updText);
    // Floating dock + More sheet: dock entries visible, More opens the
    // grouped entries, and a grouped page (Rules) is reachable from it.
    await page.getByText(/Home|首页/).first().click();
    await page.waitForTimeout(800);
    for (const name of ["Nodes", "节点", "Subscriptions", "订阅", "More", "更多"]) {
      if (await page.getByText(name, { exact: true }).count()) console.log("PASS dock", name);
    }
    if (process.env.SELFTEST_HOME_SHOT) await page.screenshot({ path: process.env.SELFTEST_HOME_SHOT });
    await page.getByText(/^(Settings|设置)$/).first().click();
    await page.waitForTimeout(1000);
    if (process.env.SELFTEST_SETTINGS_SHOT) await page.screenshot({ path: process.env.SELFTEST_SETTINGS_SHOT });
    await page.getByText(/^(More|更多)$/).first().click();
    await page.waitForTimeout(600);
    const more = await page.locator("body").innerText();
    if (!/Apps|应用/.test(more) || !/Logs|日志/.test(more)) throw new Error("More sheet entries missing");
    console.log("PASS more sheet");
    if (process.env.SELFTEST_SHOT) await page.screenshot({ path: process.env.SELFTEST_SHOT });
    // Brand click returns Home from another page (close the More sheet first).
    await page.mouse.click(20, 20);
    await page.waitForTimeout(400);
    await page.locator("[data-brand-home]").click();
    await page.waitForTimeout(800);
    if (!page.url().endsWith("#home")) throw new Error("brand click did not go home: " + page.url());
    console.log("PASS brand click goes home");
    // Enhanced-mode switch stays on Home even without a helper (Windows
    // elevation / mihomo core report no helper state).
    if (!(await page.getByText(/增强模式|Enhanced mode/).count())) throw new Error("enhanced-mode switch missing on Home");
    console.log("PASS home enhanced-mode switch");
    // Core info card beside the network check, with real status data:
    // the self-test profile has exactly one rule (MATCH,Proxy).
    const coreInfo = page.locator("[data-core-info]");
    if (!(await coreInfo.count())) throw new Error("core info card missing on Home");
    const coreText = await coreInfo.innerText();
    if (!/内核版本|Core version/.test(coreText) || !/规则数量|Rules/.test(coreText)) throw new Error("core info rows missing: " + coreText);
    const stRules = await (await fetch(`${base}/v1/status`)).json();
    if (stRules.rules !== 1) throw new Error("status rules should be 1, got " + stRules.rules);
    console.log("PASS home core info card, status rules=1");
    // Bundled MiSans subset actually loads and leads the font stack.
    const fontOK = await page.evaluate(async () => {
      await document.fonts.load('13px "MiSans"', "已连接");
      await document.fonts.load('600 13px "MiSans"', "已连接");
      return document.fonts.check('13px "MiSans"', "已连接") &&
        getComputedStyle(document.body).fontFamily.includes("MiSans");
    });
    if (!fontOK) throw new Error("MiSans font did not load / not in stack");
    console.log("PASS MiSans font loaded");
    // Fastest-lines click switches the main group selection.
    const row = page.locator('[data-fastest-line="Osaka 01"]');
    if (!(await row.count())) throw new Error("fastest-lines row for Osaka 01 missing");
    await row.click();
    await page.waitForTimeout(1000);
    const st = await (await fetch(`${base}/v1/status`)).json();
    const sel = (st.groups || []).find((g) => g.name === "Proxy")?.selected;
    if (sel !== "Osaka 01") throw new Error("fastest-lines click did not switch, selected=" + sel);
    console.log("PASS fastest-lines click switches node");
    // Fastest-lines refresh button: renders beside All, and clicking it
    // retests (POST /v1/test) and re-sorts by the new delays. The button
    // is disabled while the core is off, so start it first.
    const refreshBtn = page.locator("[data-fastest-refresh]");
    if (!(await refreshBtn.count())) throw new Error("fastest-lines refresh button missing");
    await fetch(`${base}/v1/core/start`, { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
    await page.waitForFunction(() => !document.querySelector("[data-fastest-refresh]")?.disabled, null, { timeout: 15000 });
    if (process.env.SELFTEST_FASTEST_SHOT) {
      const box = await refreshBtn.boundingBox();
      await page.screenshot({ path: process.env.SELFTEST_FASTEST_SHOT });
      fs.writeFileSync(process.env.SELFTEST_FASTEST_SHOT + ".box.json", JSON.stringify(box));
    }
    const before = (await (await fetch(`${base}/__selftest/test-calls`)).json()).calls;
    await refreshBtn.click();
    await page.waitForTimeout(1200);
    const after = (await (await fetch(`${base}/__selftest/test-calls`)).json()).calls;
    if (after !== before + 1) throw new Error(`refresh click did not retest once: ${before} -> ${after}`);
    const firstRow = await page.locator("[data-fastest-line]").first().getAttribute("data-fastest-line");
    if (firstRow !== "Osaka 01") throw new Error("fastest list did not re-sort after retest, first=" + firstRow);
    console.log("PASS fastest-lines refresh retests and re-sorts");
    if (errors.length) throw new Error("page errors: " + errors.join("; "));
    await browser.close(); ui.close();
    console.log("RESULT pass");
  } finally { daemon.kill(); }
}
main().catch((e) => { console.error("FAIL", e.message); process.exit(1); });
