import type { DeviceId } from "./devices";
import type { config } from "./models";

// Wildcard binding is only meaningful for listeners. A platform can also be
// another host used by this scene, but never offer a remote IP as a local bind.
export function addressOptions(cfg: config.Config, device: DeviceId, localIPs: string[]) {
  const interfaces = [...new Set(localIPs)].filter(ip => ip && ip !== "0.0.0.0" && ip !== "127.0.0.1");
  const local = ["127.0.0.1", ...interfaces];
  const platforms = (["analysis", "fpv", "omnidirectional_defense", "gps", "dhyp"] as const)
    .filter(id => id !== device)
    .flatMap(id => {
      const settings = cfg[id];
      return "hosts" in settings ? settings.hosts ?? [] : [settings.host];
    })
    .map(host => host.trim())
    .filter(host => host && host !== "0.0.0.0");
  return {
    interfaces,
    listen: ["0.0.0.0", ...local],
    source: local,
    platform: [...new Set([...platforms, ...local])],
  };
}

export type AddressOptions = ReturnType<typeof addressOptions>;

export function splitHosts(text: string) {
  return text.split(/[,，\s]+/).filter(Boolean);
}

// A selection edits just the address at the caret. After a trailing separator
// it appends a new address without replacing the previous servers.
export function hostAtCaret(text: string, caret = text.length) {
  const start = text.slice(0, caret).search(/[^,，\s]*$/);
  const end = caret + (text.slice(caret).match(/^[^,，\s]*/)?.[0].length ?? 0);
  return {
    host: text.slice(start, end),
    replace: (address: string) => text.slice(0, start) + address + text.slice(end),
  };
}
