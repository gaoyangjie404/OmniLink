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
    `mode: rule\nlisten: 127.0.0.1:${mixedPort}\nproxies:\n  - {name: Tokyo 01, type: shadowsocks, server: 127.0.0.1, port: 9, method: aes-128-gcm, password: selftest}\ngroups:\n  - {name: Proxy, type: select, proxies: [Tokyo 01, DIRECT]}\nrules:\n  - MATCH,Proxy\n`, { mode: 0o600 });
  const daemon = spawn(BIN, ["--home", home, "daemon", "run", "--addr", `127.0.0.1:${apiPort}`],
    { env: { ...process.env, LINKER_HOME: "", LINKER_SECRETS: "file" }, stdio: "ignore" });
  try {
    const epFile = path.join(home, "daemon.json");
    for (let i = 0; i < 100 && !fs.existsSync(epFile); i++) await sleep(100);
    const ep = JSON.parse(fs.readFileSync(epFile, "utf8"));
    const ui = http.createServer((req, res) => {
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
    if (errors.length) throw new Error("page errors: " + errors.join("; "));
    await browser.close(); ui.close();
    console.log("RESULT pass");
  } finally { daemon.kill(); }
}
main().catch((e) => { console.error("FAIL", e.message); process.exit(1); });
