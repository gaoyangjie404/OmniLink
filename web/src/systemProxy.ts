import type { Status } from "./api";

// Windows retains ProxyServer even when ProxyEnable is zero.
export function proxyAddresses(status: Pick<Status, "listen" | "system_proxy" | "running">) {
  const local = (status.listen || "").replace(/^(0\.0\.0\.0|\[::\]|::|):/, "127.0.0.1:");
  const active = status.system_proxy?.enabled ? status.system_proxy.server || "" : "";
  const normalize = (addr: string) => addr.replace(/^(localhost|\[::1\]):/i, "127.0.0.1:");
  const external = !!active && normalize(active) !== normalize(local);
  return { local, active, external, on: status.running && !!status.system_proxy?.enabled && !external };
}
