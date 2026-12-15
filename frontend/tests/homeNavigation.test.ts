import { expect, test } from "bun:test";
import { config, engine } from "../src/models";
import { DEVICES, editableCount, simulationPlan, toggleDevice, withCount } from "../src/devices";
import { HOME_PAGES, issuePage, pageContent, pageLabel, visiblePageCount } from "../src/homeNavigation";
import { modeFrom, monitorModes } from "../src/monitorModes";

function scene() {
  return config.Config.createFrom({
    analysis: { enabled: true, drone_count: 3 },
    detection: { enabled: true, drone_count: 2, deviceID: 11 },
    joint_direction: { enabled: false },
  });
}

function status(...modules: string[]) {
  return engine.Status.createFrom({
    running: modules.length > 0,
    modules: modules.map(name => ({ name, running: true })),
  });
}

test("home always contains the overview and every device once, including disabled devices", () => {
  const ids = HOME_PAGES.map(page => page.id);
  expect(ids[0]).toBe("drones");
  expect(ids.slice(1).sort()).toEqual(DEVICES.map(device => device.id).sort());
  const cfg = toggleDevice(scene(), "analysis", false);
  for (const { id } of DEVICES) {
    expect(pageLabel(id)).toBeTruthy();
    const idle = pageContent(id, cfg, status());
    expect(idle.mode).toBeUndefined();
    if (id !== "fpv") expect(idle.panels).toContain("settings");
  }
  expect(pageContent("drones", cfg, status()).panels).toEqual([]);
  expect(pageContent("drones", cfg, status("gps")).mode).toBe("drones");
  expect(pageContent("analysis", cfg, status("gps")).panel).toBe("targets");
});

test("show live data only for the active module and keep its configuration reachable", () => {
  const cfg = scene();
  for (const page of ["detection", "analysis"] as const) {
    const idle = pageContent(page, cfg, status());
    expect(idle.panel).toBe("targets");
    expect(idle.panels).toEqual(["targets", "settings"]);
    const live = status(page);
    expect(pageContent(page, cfg, live).mode).toBe(page);
    expect(pageContent(page, cfg, live).panels).toEqual(["live", "targets", "settings"]);
    expect(pageContent(page, cfg, live, "settings").mode).toBeUndefined();
    expect(pageContent(page, cfg, live, "targets").panel).toBe("targets");
    expect(pageContent(page, cfg, status("fpv"), "live").panel).toBe("targets");
  }
  cfg.detection.enabled = false;
  expect(pageContent("detection", cfg, status()).panel).toBe("settings");
  cfg.detection.enabled = true;
  cfg.joint_direction.enabled = true;
  expect(pageContent("detection", cfg, status()).panel).toBe("settings");
  expect(pageContent("detection", cfg, status("detection")).panel).toBe("live");
});

test("only monitor views can be sent to the other window", () => {
  const cfg = scene();
  const all = status(...DEVICES.map(device => device.id));
  const live = HOME_PAGES.flatMap(({ id }) => pageContent(id, cfg, all).mode ?? []);
  expect(live).toEqual(monitorModes(all, true));
  for (const mode of live) expect(modeFrom(mode)).toBe(mode);
  expect(pageContent("fpv", cfg, all).panels).toEqual([]);
  expect(pageContent("gps", cfg, all).panels).toEqual(["settings"]);
});

test("overflow keeps every tab that fits, reserves More only when needed, and handles fractional widths", () => {
  const widths = [50, 82, 70, 110.25, 58];
  expect(visiblePageCount(382.25, widths, 55, 3)).toBe(5);
  expect(visiblePageCount(382, widths, 55, 3)).toBe(4);
  expect(visiblePageCount(379, widths, 55, 3)).toBe(3);
  expect(visiblePageCount(96, widths, 55, 3)).toBe(0);
  for (let available = 60; available < 800; available++) {
    const n = visiblePageCount(available, widths, 55, 3);
    const visible = widths.slice(0, n);
    if (n !== widths.length) visible.push(55);
    const used = visible.reduce((a, b) => a + b, 0) + (visible.length - 1) * 3;
    expect(used).toBeLessThanOrEqual(available);
    if (n < widths.length - 1) expect(used + 3 + widths[n]).toBeGreaterThan(available);
  }
});

test("the two quantity controls update their own configuration and keep the landing summary accurate", () => {
  const cfg = scene();
  const next = withCount(withCount(cfg, "analysis", 8), "detection", 1);
  expect(editableCount(next, "analysis")).toBe(8);
  expect(editableCount(next, "detection")).toBe(1);
  expect(next.detection.drone_count).toBe(next.detections![0].drone_count);
  expect(simulationPlan(next)).toMatchObject({ detectors: 1, signals: 1, aircraft: 8 });
  expect(simulationPlan(cfg)).toMatchObject({ detectors: 1, signals: 2, aircraft: 3 });
  expect(editableCount(withCount(next, "analysis", 0), "analysis")).toBe(0);
  for (const invalid of [-1, 0.1, Infinity, NaN, Number.MAX_SAFE_INTEGER + 1]) {
    expect(withCount(next, "analysis", invalid)).toBe(next);
  }
});

test("editing signal count never overwrites multiple detectors or a joint target list", () => {
  const cfg = scene();
  cfg.detections = [cfg.detection, new config.DetectionConfig({ deviceID: 12, enabled: true, drone_count: 4 })];
  expect(editableCount(cfg, "detection")).toBeUndefined();
  expect(withCount(cfg, "detection", 9)).toBe(cfg);
  cfg.detection.enabled = false;
  const next = withCount(cfg, "detection", 9);
  expect(next.detections!.map(item => item.drone_count)).toEqual([2, 9]);
  expect(next.detection.enabled).toBe(false);
  expect(next.detection.deviceID).toBe(11);
  cfg.joint_direction.enabled = true;
  expect(editableCount(cfg, "detection")).toBeUndefined();
  expect(withCount(cfg, "detection", 6)).toBe(cfg);
});

test("actionable errors take the user straight to the source of the problem", () => {
  expect(issuePage(new Error("GPS 站点坐标无效"))).toBe("gps");
  expect(issuePage("FPV RTSP 端口必须在 1 到 65535 之间")).toBe("fpv");
  expect(issuePage("analysis: invalid config")).toBe("analysis");
  expect(issuePage("detection: invalid config")).toBe("detection");
  expect(issuePage("unknown")).toBeUndefined();
});
