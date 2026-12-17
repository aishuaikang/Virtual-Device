import { expect, test } from "bun:test";
import { addressOptions, hostAtCaret, splitHosts } from "../src/addresses";
import { config } from "../src/models";

test("only listeners offer the wildcard, only platform inputs offer remote addresses", () => {
  const cfg = config.Config.createFrom({
    gps: { host: " gps.example " },
    dhyp: { host: "192.0.2.41" },
    fpv: { hosts: ["192.0.2.41", "0.0.0.0", " ", "127.0.0.1"] },
    analysis: { hosts: ["draft"] },
    omnidirectional_defense: { hosts: ["203.0.113.4"] },
  });
  const options = addressOptions(cfg, "analysis", ["10.0.0.8", "10.0.0.8", "0.0.0.0", "127.0.0.1"]);
  expect(options.interfaces).toEqual(["10.0.0.8"]);
  expect(options.listen).toEqual(["0.0.0.0", "127.0.0.1", "10.0.0.8"]);
  expect(options.source).toEqual(["127.0.0.1", "10.0.0.8"]);
  expect(options.platform).toEqual(["192.0.2.41", "127.0.0.1", "203.0.113.4", "gps.example", "10.0.0.8"]);
});

test("the address menus remain usable without network interfaces", () => {
  const options = addressOptions(new config.Config(), "gps", []);
  expect(options.listen).toEqual(["0.0.0.0", "127.0.0.1"]);
  expect(options.platform).toEqual(["127.0.0.1"]);
  expect(options.source).toEqual(["127.0.0.1"]);
});

test("selecting a server replaces the active token and preserves other addresses in order", () => {
  const text = "server.one，192.0.2.5, server.three";
  expect(hostAtCaret(text, 0).replace("localhost")).toBe("localhost，192.0.2.5, server.three");
  const middle = hostAtCaret(text, 15);
  expect(middle.host).toBe("192.0.2.5");
  expect(splitHosts(middle.replace("192.0.2.9"))).toEqual(["server.one", "192.0.2.9", "server.three"]);
  expect(hostAtCaret(text).replace("localhost")).toBe("server.one，192.0.2.5, localhost");
  for (const separator of [", ", "，", " ", "\t", "\n"]) {
    expect(splitHosts(hostAtCaret("a" + separator).replace("b"))).toEqual(["a", "b"]);
  }
  expect(splitHosts("  a, , b，c\nd ")).toEqual(["a", "b", "c", "d"]);
  expect(splitHosts("")).toEqual([]);
});
