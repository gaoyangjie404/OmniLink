import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const out = await build({ entryPoints: [fileURLToPath(new URL("../src/systemProxy.ts", import.meta.url))], bundle: true, format: "esm", write: false, platform: "node" });
const { proxyAddresses } = await import("data:text/javascript;base64," + Buffer.from(out.outputFiles[0].text).toString("base64"));
const local = "127.0.0.1:7890";
const previous = "127.0.0.1:7897";
const state = (running, enabled, server, listen = local) => proxyAddresses({ running, listen, system_proxy: { enabled, server } });
for (const running of [true, false]) {
  assert.deepEqual(state(running, false, previous), { local, active: "", external: false, on: false });
}
assert.deepEqual(state(true, true, previous), { local, active: previous, external: true, on: false });
assert.deepEqual(state(true, true, local, "0.0.0.0:7890"), { local, active: local, external: false, on: true });
assert.equal(state(true, true, "localhost:7890").on, true);
assert.equal(state(false, true, local).on, false);
console.log("ok: system proxy addresses and switch state");
