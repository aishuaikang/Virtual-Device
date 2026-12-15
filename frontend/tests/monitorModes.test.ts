import { expect, test } from "bun:test";
import { config, engine } from "../src/models";
import { HOME_PAGES, pageContent } from "../src/homeNavigation";
import { compactFPVURL, modeFrom, monitorModes } from "../src/monitorModes";

function running(...devices: string[]) {
  return engine.Status.createFrom({
    running: true, modules: devices.map((name) => ({ name, running: true })),
  });
}

test("the FPV editor is available from the main navigation before and during a run", () => {
  expect(HOME_PAGES.filter(page => page.id === "fpv")).toEqual([{ id: "fpv", icon: "video" }]);
  const cfg = new config.Config();
  const idle = engine.Status.createFrom({ running: false, modules: [{ name: "fpv", running: false }] });
  expect(pageContent("fpv", cfg, idle).running).toBe(false);
  expect(pageContent("fpv", cfg, running("analysis")).running).toBe(false);
  expect(pageContent("fpv", cfg, running("fpv")).running).toBe(true);
  const both = running("detection", "analysis", "directional_defense", "directional_narrowband_defense", "fpv");
  expect(pageContent("fpv", cfg, both).running).toBe(true);
  expect(monitorModes(both, true)).not.toContain("fpv");
  expect(modeFrom("fpv")).toBe("drones");
});

test("the monitor offers the gimbal readout alongside the selected result views", () => {
  const both = running("detection", "analysis", "gps", "directional_defense");
  expect(monitorModes(both)).toEqual(["drones", "detection", "analysis", "orientation"]);
  expect(monitorModes(running("gps"))).toEqual(["drones"]);
  expect(monitorModes(running("analysis", "gps"))).toEqual(["analysis"]);
  expect(monitorModes(running("detection"))).toEqual(["detection"]);
  expect(monitorModes(running("analysis", "directional_defense"))).toEqual(["analysis", "orientation"]);
  expect(monitorModes(running("directional_defense"))).toEqual(["drones", "orientation"]);
  expect(monitorModes(running("directional_narrowband_defense"))).toEqual(["drones", "narrowband"]);
  expect(monitorModes(running("detection", "analysis", "directional_defense", "directional_narrowband_defense")))
    .toEqual(["drones", "detection", "analysis", "orientation", "narrowband"]);
  both.modules[3].running = false;
  expect(monitorModes(both)).toEqual(["drones", "detection", "analysis"]);
});

test("the detached window recognises its mode before status is loaded", () => {
  for (const mode of monitorModes(null, true)) expect(modeFrom(mode)).toBe(mode);
  expect(modeFrom("orientation")).toBe("orientation");
  expect(modeFrom("narrowband")).toBe("narrowband");
  for (const value of [null, "", " Orientation", "orientation&test=true"]) {
    expect(modeFrom(value)).toBe("drones");
  }
});

test("the FPV shortcut uses the live URL unless the overview already has a video panel", () => {
  const url = "rtsp://127.0.0.1:554/live/1_1";
  const fpv = running("fpv");
  expect(monitorModes(fpv)).toEqual(["drones"]);
  expect(compactFPVURL(fpv, "drones")).toBeUndefined();
  fpv.fpvRTSPURL = url;
  expect(compactFPVURL(fpv, "fpv")).toBeUndefined();
  expect(compactFPVURL(fpv, "drones")).toBeUndefined();
  expect(compactFPVURL(fpv, "orientation")).toBe(url);
  const combined = running("fpv", "gps", "analysis", "detection");
  expect(compactFPVURL(combined, "drones")).toBeUndefined();
  combined.fpvRTSPURL = url;
  for (const mode of monitorModes(combined, true)) {
    expect(compactFPVURL(combined, mode)).toBe(url);
  }
  combined.fpvRTSPURL = "rtsp://127.0.0.1:8554/live/1_1";
  expect(compactFPVURL(combined, "analysis")).toBe(combined.fpvRTSPURL);
});
