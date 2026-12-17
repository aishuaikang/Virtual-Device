import { expect, test } from "bun:test";
import { config, engine } from "../src/models";
import { DEVICES, editableCount, simulationPlan, toggleDevice, withCount } from "../src/devices";
import { HOME_PAGES, issueDestination, pageContent, pageLabel, visiblePageCount } from "../src/homeNavigation";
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

test("validation sections take precedence over error wording and open the exact editor", () => {
  const cfg = scene();
  const destination = (section: string) => issueDestination(new Error("invalid config", { cause: { section } }), cfg);
  for (const { id } of DEVICES) {
    expect(destination(id)).toEqual({ page: id, panel: "settings" });
    expect(issueDestination(id + ": listen error", cfg)).toEqual({ page: id, panel: "settings" });
  }
  expect(destination("analysis_targets")).toEqual({ page: "analysis", panel: "targets" });
  expect(destination("detection_targets")).toEqual({ page: "detection", panel: "targets" });
  expect(destination("station")).toEqual({ page: "station" });
  expect(issueDestination(new Error("analysis: invalid", { cause: { section: "fpv" } }), cfg))
    .toEqual({ page: "fpv", panel: "settings" });
  cfg.omnidirectional_defense.enabled = true;
  expect(destination("timing")?.page).toBe("omnidirectional_defense");
  cfg.fpv.enabled = true;
  expect(destination("timing")?.page).toBe("fpv");
  expect(destination("unknown")).toBeUndefined();
});

test("plain-text startup failures still identify the device or shared station", () => {
  const cfg = scene();
  for (const [message, page] of [
    ["FPV RTSP 监听 IP 无效", "fpv"],
    ["GPS 站点坐标无效", "station"], ["GPS 本机 IP 无效", "gps"],
    ["诱骗设备 ID 长度必须为 1 到 31 字节", "dhyp"], ["FPV RTSP 端口必须在 1 到 65535 之间", "fpv"],
    ["detection[2]配置错误: Detection模块主机地址不能为空", "detection"],
    ["联合测向至少需要一个模拟目标", "detection"], ["analysis配置错误: 设备ID不能重复", "analysis"],
    ["全向防御模拟器配置错误: 设备ID不能超过65535", "omnidirectional_defense"],
    ["定向防御模拟器配置错误: 监听地址不能为空", "directional_defense"],
    ["定向窄带防御模拟器配置错误: 监听地址不能为空", "directional_narrowband_defense"],
    ["精准测向模拟器配置错误: 指令与数据端口必须在1到65535之间且不能相同", "precision_df"],
  ]) {
    expect(issueDestination(new Error(message), cfg)?.page, message).toBe(page);
  }
  expect(issueDestination("解析目标配置错误: 最小推送速度不能大于最大推送速度", cfg))
    .toEqual({ page: "analysis", panel: "targets" });
  expect(issueDestination("侦测目标 2 的带宽只能设为自动、5、10、20 或 40 MHz", cfg))
    .toEqual({ page: "detection", panel: "targets" });
  expect(issueDestination("unknown", cfg)).toBeUndefined();
});
