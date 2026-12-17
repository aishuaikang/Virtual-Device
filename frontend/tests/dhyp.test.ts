import { expect, test } from "bun:test";
import { batchSelection, deviceState, gpsDefaults, simulationPlan, toggleDevice } from "../src/devices";
import { positionPlot } from "../src/dhyp";
import { issueDestination, pageContent } from "../src/homeNavigation";
import { config, engine } from "../src/models";
import { modeFrom, monitorModes } from "../src/monitorModes";

test("the DHYP plot points north at zero and rotates clockwise without changing scale", () => {
  for (const [bearing, x, y] of [[0, 0, -100], [90, 100, 0], [180, 0, 100], [270, -100, 0], [360, 0, -100]]) {
    const point = positionPlot({ bearing, offsetMeters: 100 });
    expect(point.step).toBe(50);
    expect(point.x).toBeCloseTo(x);
    expect(point.y).toBeCloseTo(y);
  }
});

test("the DHYP plot stays centred at rest and keeps the marker inside the rings as range grows", () => {
  const origin = positionPlot({ bearing: 0, offsetMeters: 0 });
  expect(origin.step).toBeGreaterThan(0);
  expect(Math.hypot(origin.x, origin.y)).toBe(0);
  for (const offsetMeters of [0.01, 24, 24.1, 60, 120, 250, 1000, 15000]) {
    const { x, y, radius, step } = positionPlot({ bearing: 45, offsetMeters });
    expect(radius).toBeGreaterThan(0);
    expect(radius).toBeLessThan(150);
    expect(Math.hypot(x, y)).toBeCloseTo(radius);
    expect(radius / 50 * step).toBeCloseTo(offsetMeters);
  }
});

test("batch selection preserves legacy fields but always shows the GPS station", () => {
  const cfg = config.Config.createFrom({
    dhyp: { enabled: false, position: { lat: -12, lng: 45 }, altitude: 30 },
    gps: { enabled: true, position: { lat: 20, lng: 10 } },
  });
  const { next } = batchSelection(cfg, new engine.Status(), new Set(["dhyp"]));
  expect(simulationPlan(next).enabled.map(({ id }) => id)).toEqual(["dhyp"]);
  expect(next.dhyp.position).toEqual({ lat: -12, lng: 45 });
  expect(gpsDefaults(next).position).toEqual({ lat: 20, lng: 10 });
  expect(toggleDevice(next, "dhyp", false).dhyp).toEqual(cfg.dhyp);
  expect(cfg.dhyp.enabled).toBe(false);
});

test("DHYP distinguishes outgoing reports from received commands and ignores stale counters after stop", () => {
  const cfg = config.Config.createFrom({ dhyp: { enabled: true } });
  const status = engine.Status.createFrom({ running: true, modules: [{ name: "dhyp", running: true }] });
  const row = status.modules[0];
  expect(deviceState(cfg, "dhyp", status)).toBe("waiting");
  row.sentCount = 1;
  expect(deviceState(cfg, "dhyp", status)).toBe("reporting");
  row.connected = true;
  expect(deviceState(cfg, "dhyp", status)).toBe("receiving");
  row.running = false;
  expect(deviceState(cfg, "dhyp", status)).toBe("stopped");
  expect(deviceState(toggleDevice(cfg, "dhyp", false), "dhyp", status)).toBe("disabled");
});

test("the DHYP monitor follows its module and falls back to settings while GPS keeps running", () => {
  const cfg = new config.Config();
  const status = engine.Status.createFrom({
    running: true, modules: [{ name: "gps", running: true }, { name: "dhyp", running: true }],
  });
  expect(pageContent("dhyp", cfg, status)).toMatchObject({ panel: "live", mode: "dhyp", panels: ["live", "settings"] });
  expect(pageContent("dhyp", cfg, status, "settings").mode).toBeUndefined();
  expect(monitorModes(status)).toContain("dhyp");
  expect(modeFrom("dhyp")).toBe("dhyp");
  status.modules[1].running = false;
  expect(monitorModes(status)).not.toContain("dhyp");
  expect(pageContent("dhyp", cfg, status, "live").panel).toBe("settings");
  expect(issueDestination(new Error("诱骗设备坐标无效"), cfg)).toEqual({ page: "station" });
});
