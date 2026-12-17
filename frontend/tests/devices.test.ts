import { expect, test } from "bun:test";
import {
  DEVICES, batchSelection, deviceEnabled, deviceEndpoint, deviceState, gpsDefaults, gpsLocationIP, hasEnabledDetector, hasUnusedPresets,
  nextDetector, simulationPlan, simulationStatus, targetProfile, toggleDevice, withStation, withTargetProfile,
} from "../src/devices";
import { config, engine } from "../src/models";

const settings = {
  directional_defense: { enabled: true, host: "localhost", port: 21001 },
  omnidirectional_defense: { enabled: true, hosts: ["localhost"], port: 21002 },
  directional_narrowband_defense: { enabled: true, host: "localhost", port: 21003 },
};

for (const id of Object.keys(settings) as Array<keyof typeof settings>) {
  test(`${id} uses the same ID for configuration, status and toggling`, () => {
    const cfg = config.Config.createFrom({ ...settings });
    const status = new engine.Status({
      running: true,
      modules: [new engine.ModuleStatus({ name: id, connected: true, running: true })],
    });

    expect(deviceEndpoint(cfg, id)).toBe(`localhost:${settings[id].port}`);
    expect(deviceState(cfg, id, status)).toBe("connected");
    const disabled = toggleDevice(cfg, id, false);
    expect(deviceState(disabled, id, null)).toBe("disabled");
    expect(cfg[id].enabled).toBe(true);
    expect(disabled[id].port).toBe(settings[id].port);
  });
}

test("the location IP is the simulator address, never a remote server address", () => {
  expect(gpsLocationIP("127.0.0.1", "")).toBe("127.0.0.1");
  expect(gpsLocationIP("LOCALHOST", "")).toBe("127.0.0.1");
  expect(gpsLocationIP("192.0.2.25", "")).toBe("");
  expect(gpsLocationIP("server.example", "")).toBe("");
  expect(gpsLocationIP("192.0.2.25", "192.0.2.50")).toBe("192.0.2.50");
  expect(gpsLocationIP("localhost", "127.0.0.2")).toBe("127.0.0.2");
});

test("FPV keeps its independent RTSP settings when toggling the alert connection", () => {
  const cfg = config.Config.createFrom({
    fpv: { enabled: true, hosts: ["192.0.2.50"], port: 10000, rtsp_enabled: true, rtsp_host: "10.0.0.2", rtsp_port: 554, video_file: "/video/FPV 1.mp4" },
  });
  expect(deviceEndpoint(cfg, "fpv")).toBe("192.0.2.50:10000");
  const disabled = toggleDevice(cfg, "fpv", false);
  expect(disabled.fpv).toMatchObject({ enabled: false, rtsp_enabled: true, rtsp_host: "10.0.0.2", rtsp_port: 554, video_file: "/video/FPV 1.mp4" });
  expect(toggleDevice(disabled, "fpv", true).fpv).toEqual(cfg.fpv);
});

test("GPS follows the active TCP platform and uses a separate fixed position", () => {
  const cfg = config.Config.createFrom({
    gps: { enabled: true, port: 10001, altitude: -25.5 },
    center_point: { lat: 30, lng: 120 },
    analysis: { enabled: true, transport: "tcp_client", hosts: [" ", " 192.0.2.50 ", "192.0.2.51"] },
    analysis_targets: { center_point: { lat: -33, lng: -71 } },
  });
  expect(deviceEndpoint(cfg, "gps")).toBe("192.0.2.50:10001");
  expect(gpsDefaults(cfg).position).toEqual(cfg.analysis_targets!.center_point);
  cfg.analysis.transport = "udp_server";
  expect(deviceEndpoint(cfg, "gps")).toBe("127.0.0.1:10001");
  cfg.analysis.enabled = false;
  expect(gpsDefaults(cfg).position).toEqual(cfg.center_point);
  cfg.gps.host = " 127.0.0.1 ";
  cfg.gps.position = new config.GPS({ lat: 29, lng: 99 });
  const disabled = toggleDevice(cfg, "gps", false);
  expect(deviceEnabled(disabled, "gps")).toBe(false);
  expect(deviceEnabled(cfg, "gps")).toBe(true);
  expect(disabled.gps.position).toEqual(cfg.gps.position);
  expect(disabled.gps.altitude).toBe(-25.5);
  const plan = simulationPlan(cfg);
  expect(plan.enabled.map(({ id }) => id)).toEqual(["gps"]);
  expect(plan.aircraft).toBeNull();
  expect(plan.signals).toBeNull();
  expect(plan.detectors).toBe(0);
  const empty = new engine.Status();
  expect(batchSelection(disabled, empty, new Set(["gps"])).next.gps.enabled).toBe(true);
});

function detector(deviceID: number, port: number, enabled = true) {
  return new config.DetectionConfig({ deviceID, host: "127.0.0.1", port, enabled, heartbeat_interval: 5 });
}

test("the group switch keeps the original selection, including legacy single devices", () => {
  const items = [detector(1, 9000, false), detector(2, 9002), detector(3, 9004, false)];
  for (const cfg of [
    new config.Config({ detection: items[0], detections: items }),
    new config.Config({ detection: items[1] }),
  ]) {
    expect(deviceEnabled(cfg, "detection")).toBe(true);
    expect(deviceEndpoint(cfg, "detection")).toBe("127.0.0.1:9002");
    const paused = toggleDevice(cfg, "detection", false);
    expect(hasEnabledDetector(paused)).toBe(true);
    expect(deviceEnabled(paused, "detection")).toBe(false);
    expect(paused.detection_disabled).toBe(true);
    expect(paused.detections).toEqual(cfg.detections);
    expect(paused.detection).toEqual(cfg.detection);
    const resumed = toggleDevice(paused, "detection", true);
    expect(deviceEnabled(resumed, "detection")).toBe(true);
    expect(JSON.stringify(resumed)).toBe(JSON.stringify(cfg));
  }
});

test("batch select all skips running modules and empty detection groups", () => {
  const cfg = new config.Config({
    detections: [detector(1, 9000, false)],
    analysis: new config.AnalysisConfig({ enabled: true }),
  });
  const status = engine.Status.createFrom({ running: true, modules: [{ name: "analysis", running: true }] });
  const all = new Set(DEVICES.map(({ id }) => id));
  const { available, count, next } = batchSelection(cfg, status, all);
  expect(available).not.toContain("detection");
  expect(available).not.toContain("analysis");
  expect(count).toBe(DEVICES.length - 2);
  expect(hasEnabledDetector(next)).toBe(false);
  expect(deviceEnabled(next, "detection")).toBe(false);
  expect(toggleDevice(next, "detection", true)).toBe(next);
  expect(next.analysis).toBe(cfg.analysis);
  expect(next.fpv.enabled).toBe(true);
  expect(cfg.fpv.enabled).toBe(false);

  const cleared = batchSelection(next, status, new Set());
  expect(cleared.count).toBe(0);
  expect(cleared.next.analysis.enabled).toBe(true);
  expect(cleared.next.fpv.enabled).toBe(false);
  expect(cleared.next.detections).toEqual(cfg.detections);
});

test("applying a batch selection only changes enabled flags", () => {
  const cfg = new config.Config({ detections: [detector(1, 9000), detector(2, 9002, false)] });
  const idle = new engine.Status();
  const parsed = batchSelection(cfg, idle, new Set(["analysis"]));
  expect(parsed.next.detection_disabled).toBe(true);
  expect(parsed.next.analysis.enabled).toBe(true);
  expect(parsed.next.detections).toEqual(cfg.detections);
  expect(idle.running).toBe(false);
  const restored = batchSelection(parsed.next, idle, new Set(["detection"]));
  expect(restored.available).toContain("detection");
  expect(restored.count).toBe(1);
  expect(restored.next.analysis.enabled).toBe(false);
  expect(deviceEnabled(restored.next, "detection")).toBe(true);
  expect(restored.next.detections).toEqual(cfg.detections);
});

test("the home summary counts a single run across all selected modules", () => {
  const cfg = config.Config.createFrom({
    detection: { enabled: true, deviceID: 1, drone_count: 3 },
    analysis: { enabled: true, drone_count: 4 }, fpv: { enabled: true },
  });
  const plan = simulationPlan(cfg);
  expect(plan.enabled.map(({ id }) => id)).toEqual(["detection", "analysis", "fpv"]);
  expect([plan.detectors, plan.signals, plan.aircraft]).toEqual([1, 3, 4]);
  cfg.detections = [detector(12, 9400, false), detector(18, 9401), detector(24, 9402)];
  cfg.detections.forEach((item, index) => { item.drone_count = index + 1; });
  expect(simulationPlan(cfg).signals).toBe(5);
  cfg.joint_direction = config.JointDirectionConfig.createFrom({
    enabled: true,
    targets: [
      { faces: [{ deviceID: 18, reporting: true }, { deviceID: 12, reporting: false }] },
      { faces: [{ deviceID: 24, reporting: true }, { deviceID: 12, reporting: true }, { deviceID: 18, reporting: true }] },
    ],
  });
  expect(simulationPlan(cfg).signals).toBe(3);
  expect(simulationPlan(toggleDevice(cfg, "detection", false)).signals).toBeNull();
  expect(simulationPlan(toggleDevice(cfg, "analysis", false)).aircraft).toBeNull();
});

test("per-module status isolates detection, joint and analysis groups", () => {
  const cfg = new config.Config({
    detection: detector(1, 9000),
    analysis: new config.AnalysisConfig({ enabled: true }),
  });
  const status = engine.Status.createFrom({
    running: true,
    modules: [
      { name: "analysis", running: true, connected: false },
      { name: "detection", running: true, connected: true },
    ],
    droneGroups: [
      { module: "analysis", drones: [{ id: "A" }] },
      { module: "detection", drones: [{ id: "D" }] },
      { module: "joint_direction", drones: [{ id: "J" }] },
    ],
  });
  status.flightSpeed = 10;
  const detected = simulationStatus(status, "detection");
  const parsed = simulationStatus(status, "analysis");
  expect(detected?.droneCount).toBe(2);
  expect(detected?.flightSpeed).toBe(1);
  expect(parsed?.flightSpeed).toBe(10);
  expect(detected?.droneGroups?.map((group) => group.module)).toEqual(["detection", "joint_direction"]);
  expect(parsed?.droneCount).toBe(1);
  expect(parsed?.modules.map((row) => row.name)).toEqual(["analysis"]);
  expect(deviceState(cfg, "analysis", status)).toBe("waiting");
  expect(deviceState(cfg, "detection", status)).toBe("connected");
  status.modules[0].running = false;
  expect(deviceState(cfg, "analysis", status)).toBe("stopped");
  expect(simulationStatus(status, "analysis")?.running).toBe(false);
  expect(simulationStatus(status, "analysis")?.flightSpeed).toBe(1);
  expect(simulationStatus(status, "analysis")?.droneCount).toBe(0);
  expect(simulationStatus(status, "detection")?.droneCount).toBe(2);
  expect(simulationStatus(null, "detection")).toBeNull();
});

test("UDP analysis uses the listen address and TCP analysis uses the saved hosts", () => {
  const cfg = new config.Config({
    analysis: new config.AnalysisConfig({
      transport: "udp_server", listen_host: " 0.0.0.0 ", hosts: ["host1", "host2"], port: 10002,
    }),
  });
  expect(deviceEndpoint(cfg, "analysis")).toBe("0.0.0.0:10002");
  cfg.analysis.listen_host = " ";
  expect(deviceEndpoint(cfg, "analysis")).toBe("127.0.0.1:10002");
  cfg.analysis.transport = "tcp_client";
  expect(deviceEndpoint(cfg, "analysis")).toBe("host1:10002, host2:10002");
});

test("the two target editors inherit deep copies of a legacy scene and save independently", () => {
  const cfg = config.Config.createFrom({
    center_point: { lat: 20, lng: 30 },
    predefined_drones: [{ serial: "D1", drone_gps: { lat: 1, lng: 2 } }],
    min_push_speed: 20,
  });
  const detection = targetProfile(cfg, "detection");
  const analysis = targetProfile(cfg, "analysis");
  detection.predefined_drones[0].drone_gps.lat = 9;
  detection.center_point.lat = 8;
  analysis.min_push_speed = 40;
  const next = withTargetProfile(withTargetProfile(cfg, "detection", detection), "analysis", analysis);
  expect(targetProfile(next, "detection").min_push_speed).toBe(20);
  expect(targetProfile(next, "analysis").min_push_speed).toBe(40);
  expect(targetProfile(next, "analysis").predefined_drones[0].drone_gps.lat).toBe(1);
  expect(targetProfile(next, "detection").predefined_drones[0].drone_gps.lat).toBe(9);
  expect(cfg.predefined_drones[0].drone_gps.lat).toBe(1);
  expect(cfg.center_point.lat).toBe(20);
  expect(cfg.analysis_targets).toBeUndefined();
  expect(cfg.detection_targets).toBeUndefined();
});

test("only adding a preset expands a single device, and deleting it keeps the total", () => {
  const cfg = config.Config.createFrom({
    detection: { enabled: true, deviceID: 1, drone_count: 0 }, analysis: { enabled: true, drone_count: 3 },
  });
  const profile = config.TargetSettings.createFrom({ predefined_drones: [{}, {}, {}, {}] });
  const one = withTargetProfile(cfg, "detection", profile);
  const both = withTargetProfile(one, "analysis", profile);
  expect(cfg.detection.drone_count).toBe(0);
  expect(one.detection.drone_count).toBe(4);
  expect(one.detections![0].drone_count).toBe(4);
  expect(one.analysis.drone_count).toBe(3);
  expect(both.analysis.drone_count).toBe(4);
  expect(hasUnusedPresets(both, "analysis")).toBe(false);
  const smaller = withTargetProfile(both, "analysis", new config.TargetSettings());
  expect(smaller.analysis.drone_count).toBe(4);
  both.analysis.drone_count = 2;
  expect(hasUnusedPresets(both, "analysis")).toBe(true);
  expect(withTargetProfile(both, "analysis", profile).analysis.drone_count).toBe(2);
  cfg.detections = [detector(1, 9000), detector(2, 9001)];
  const multi = withTargetProfile(cfg, "detection", profile);
  expect(multi.detections).toEqual(cfg.detections);
  expect(hasUnusedPresets(multi, "detection")).toBe(true);
  cfg.detections[0].enabled = false;
  const last = withTargetProfile(cfg, "detection", profile);
  expect(last.detections!.map((item) => item.drone_count)).toEqual([0, 4]);
});

test("a new detector avoids duplicate IDs and all reserved ports, including disabled rows", () => {
  const items = [detector(2, 9026, false), detector(2, 9027), detector(1, 9024)];
  expect(nextDetector(items)).toMatchObject({ deviceID: 3, port: 9028, enabled: true, heartbeat_interval: 5 });
  expect(nextDetector([detector(1, 500)])?.port).toBe(502);
  expect(nextDetector([])).toBeNull();
});

test("detector allocation wraps at the numeric boundaries", () => {
  for (const deviceID of [Number.MAX_SAFE_INTEGER, Number.MAX_VALUE, Infinity, NaN]) {
    expect(nextDetector([detector(1, 1024), detector(deviceID, 65535)]))
      .toMatchObject({ deviceID: 2, port: 1025 });
  }
  const items = [detector(Number.MAX_SAFE_INTEGER, 65535), detector(Number.MAX_SAFE_INTEGER - 1, 65533)];
  expect(nextDetector(items)).toMatchObject({ deviceID: 1, port: 1024 });
});

test("port allocation searches the entire range and stops when every port is used", () => {
  const all = Array.from({ length: 65535 }, (_, i) => detector(i + 1, i + 1));
  expect(nextDetector(all)).toBeNull();
  all.splice(4095, 1);
  all.push(detector(7, 50000));
  expect(nextDetector(all)?.port).toBe(4096);
  all.push(detector(8, 4096));
  all.shift();
  expect(nextDetector(all)?.port).toBe(1);
});

test("the global GPS station survives toggles and serialization without editing explicit targets or connection settings", () => {
  const cfg = config.Config.createFrom({
    gps: { enabled: false, host: "gps.example", source_ip: "192.0.2.8", port: 10001 },
    center_point: { lat: 19, lng: 118 },
    analysis: { enabled: true, hosts: ["192.0.2.2"] },
    analysis_targets: {
      center_point: { lat: 21, lng: 125 },
      predefined_drones: [{ drone_gps: { lat: 20, lng: 116 }, pilot_gps: { lat: 20, lng: 114 } }],
    },
    dhyp: { enabled: true, position: { lat: 25, lng: 90 }, altitude: 19 },
  });
  const station = new config.GPS({ lat: -33.8568, lng: 151.2153 });
  const next = withStation(cfg, station, -5.25);
  expect(next.gps).toMatchObject({ ...cfg.gps, position: station, altitude: -5.25 });
  expect(cfg.gps.position).toBeUndefined();
  expect(next.analysis_targets).toBe(cfg.analysis_targets);
  const restored = config.Config.createFrom(JSON.stringify(toggleDevice(next, "analysis", false)));
  expect(restored.gps.enabled).toBe(false);
  expect(gpsDefaults(restored).position).toEqual(station);
  expect(restored.gps.altitude).toBe(-5.25);
  expect(restored.analysis_targets!.predefined_drones).toEqual(cfg.analysis_targets!.predefined_drones);
});
