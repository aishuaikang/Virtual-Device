import { config, engine } from "./models";

export const DEVICES = [
  { id: "detection", icon: "radio" },
  { id: "analysis", icon: "route" },
  { id: "gps", icon: "pin" },
  { id: "fpv", icon: "video" },
  { id: "dhyp", icon: "crosshair" },
  { id: "precision_df", icon: "compass" },
  { id: "directional_defense", icon: "shield" },
  { id: "directional_narrowband_defense", icon: "channels" },
  { id: "omnidirectional_defense", icon: "orbit" },
] as const;

export type DeviceId = (typeof DEVICES)[number]["id"];
export type Simulation = "detection" | "analysis";
export type PageId = DeviceId | "drones";
export type Panel = "settings" | "targets" | "live";

export function isSimulation(id: PageId): id is Simulation {
  return id === "detection" || id === "analysis";
}

export function detections(cfg: config.Config) {
  return cfg.detections?.length ? cfg.detections : [cfg.detection];
}

export function hasEnabledDetector(cfg: config.Config) {
  return detections(cfg).some((item) => item.enabled);
}

export function deviceEnabled(cfg: config.Config, id: DeviceId) {
  return id === "detection"
    ? !cfg.detection_disabled && hasEnabledDetector(cfg)
    : cfg[id].enabled;
}

export function toggleDevice(cfg: config.Config, id: DeviceId, enabled: boolean) {
  if (deviceEnabled(cfg, id) === enabled) return cfg;
  if (id === "detection") {
    // A group toggle never changes the selection of individual devices.
    if (!hasEnabledDetector(cfg)) return cfg;
    return new config.Config({ ...cfg, detection_disabled: enabled ? undefined : true });
  }
  return new config.Config({ ...cfg, [id]: { ...cfg[id], enabled } });
}

export function signalCount(detector: config.DetectionConfig, joint: config.JointDirectionConfig) {
  if (!joint.enabled) return detector.drone_count;
  return (joint.targets ?? []).filter((target) =>
    target.faces.some((face) => face.deviceID === detector.deviceID && face.reporting),
  ).length;
}

export function simulationPlan(cfg: config.Config) {
  const enabled = DEVICES.filter(({ id }) => deviceEnabled(cfg, id));
  const detectors = deviceEnabled(cfg, "detection") ? detections(cfg).filter((d) => d.enabled) : [];
  const signals = detectors.reduce((sum, detector) => sum + signalCount(detector, cfg.joint_direction), 0);
  return {
    enabled,
    detectors: detectors.length,
    signals: detectors.length ? signals : null,
    aircraft: cfg.analysis.enabled ? cfg.analysis.drone_count : null,
  };
}

// Only the platform address depends on the active TCP client. A legacy scene
// with no explicit GPS fix starts at its previous automatic station position.
export function gpsDefaults(cfg: config.Config) {
  const { analysis } = cfg;
  const host = analysis.enabled && analysis.transport !== "udp_server"
    ? analysis.hosts?.find((address) => address.trim())?.trim() : undefined;
  return {
    host: host || "127.0.0.1",
    position: cfg.gps.position ?? (analysis.enabled ? cfg.analysis_targets?.center_point : undefined) ?? cfg.center_point,
  };
}

export function withStation(cfg: config.Config, position: config.GPS, altitude: number) {
  return new config.Config({
    ...cfg,
    gps: new config.GPSConfig({ ...cfg.gps, position, altitude }),
  });
}

// Only a loopback destination has a predictable address before the first dial.
export function gpsLocationIP(host: string, sourceIP: string) {
  if (sourceIP) return sourceIP;
  return host === "127.0.0.1" || host.toLowerCase() === "localhost" ? "127.0.0.1" : "";
}

export function deviceEndpoint(cfg: config.Config, id: DeviceId) {
  if (id === "gps") return `${cfg.gps.host.trim() || gpsDefaults(cfg).host}:${cfg.gps.port}`;
  if (id === "detection") {
    return detections(cfg).filter((item) => item.enabled)
      .map((item) => `${item.host}:${item.port}`).join(", ");
  }
  if (id === "analysis" && cfg.analysis.transport === "udp_server") {
    return `${cfg.analysis.listen_host?.trim() || "127.0.0.1"}:${cfg.analysis.port}`;
  }
  if (id === "precision_df") {
    const { host, command_port, data_port } = cfg.precision_df;
    return `${host}:${command_port}, ${host}:${data_port}`;
  }
  const item = cfg[id];
  if ("hosts" in item) {
    return (item.hosts ?? []).map((host) => `${host}:${item.port}`).join(", ");
  }
  return `${item.host}:${item.port}`;
}

export function moduleStatus(status: engine.Status | null, id: DeviceId) {
  return status?.modules.find((row) => row.name === id);
}

// Selection changes the next run without discarding per-module settings.
export function batchSelection(cfg: config.Config, status: engine.Status, selection: ReadonlySet<DeviceId>) {
  const available = DEVICES.map(({ id }) => id).filter((id) =>
    !moduleStatus(status, id)?.running && (id !== "detection" || hasEnabledDetector(cfg)),
  );
  const count = available.filter((id) => selection.has(id)).length;
  const next = available.reduce((current, id) => toggleDevice(current, id, selection.has(id)), cfg);
  return { available, count, next };
}

export function deviceState(cfg: config.Config, id: DeviceId, status: engine.Status | null) {
  const row = moduleStatus(status, id);
  if (id === "dhyp" && row?.running) {
    if (row.connected) return "receiving";
    if (row.sentCount) return "reporting";
  }
  if (row?.running) return row.connected ? "connected" : "waiting";
  return deviceEnabled(cfg, id) ? "stopped" : "disabled";
}

// A joint-direction group belongs to detection. Never leak the other
// simulator's targets or a global running flag into this workspace.
export function simulationStatus(status: engine.Status | null, id: Simulation) {
  if (!status) return null;
  const row = moduleStatus(status, id);
  const groups = row?.running ? (status.droneGroups ?? []).filter(({ module }) =>
    module === id || (id === "detection" && module === "joint_direction"),
  ) : [];
  return new engine.Status({
    running: row?.running ?? false,
    flightSpeed: id === "analysis" && row?.running ? status.flightSpeed || 1 : 1,
    modules: row ? [row] : [],
    droneGroups: groups,
    droneCount: groups.reduce((sum, group) => sum + group.drones.length, 0),
  });
}

export function targetProfile(cfg: config.Config, id: Simulation): config.TargetSettings {
  const profile = id === "analysis" ? cfg.analysis_targets : cfg.detection_targets;
  if (profile) return profile;
  // A pre-migration scene may still only have the original shared fields.
  return new config.TargetSettings({
    center_point: { ...cfg.center_point },
    min_push_speed: cfg.min_push_speed,
    max_push_speed: cfg.max_push_speed,
    random_drone_refresh_interval: cfg.random_drone_refresh_interval,
    max_direction_change: cfg.max_direction_change,
    max_distance_from_center_point: cfg.max_distance_from_center_point,
    predefined_drones: structuredClone(cfg.predefined_drones ?? []),
  });
}

function singleDetector(cfg: config.Config) {
  if (cfg.joint_direction.enabled) return undefined;
  const items = detections(cfg);
  const active = items.filter(item => item.enabled);
  return items.length === 1 ? items[0] : active.length === 1 ? active[0] : undefined;
}

export function editableCount(cfg: config.Config, id: Simulation) {
  return id === "analysis" ? cfg.analysis.drone_count : singleDetector(cfg)?.drone_count;
}

export function withCount(cfg: config.Config, id: Simulation, count: number) {
  if (!Number.isSafeInteger(count) || count < 0) return cfg;
  if (id === "analysis") {
    return new config.Config({ ...cfg, analysis: new config.AnalysisConfig({ ...cfg.analysis, drone_count: count }) });
  }
  const single = singleDetector(cfg);
  if (!single) return cfg;
  const items = detections(cfg).map(item => item === single
    ? new config.DetectionConfig({ ...item, drone_count: count }) : item);
  return new config.Config({ ...cfg, detections: items, detection: items[0] });
}

export function withTargetProfile(cfg: config.Config, id: Simulation, profile: config.TargetSettings) {
  const next = new config.Config({ ...cfg, [`${id}_targets`]: profile });
  // Adding a preset should make it visible on the next run. Keep explicit
  // per-device counts on multi-detector scenes and on all other edits.
  const count = profile.predefined_drones?.length ?? 0;
  if (count <= (targetProfile(cfg, id).predefined_drones?.length ?? 0)) return next;
  const current = editableCount(cfg, id);
  return current !== undefined && count > current ? withCount(next, id, count) : next;
}

export function hasUnusedPresets(cfg: config.Config, id: Simulation) {
  const count = targetProfile(cfg, id).predefined_drones?.length ?? 0;
  if (id === "analysis") return count > cfg.analysis.drone_count;
  return !cfg.joint_direction.enabled && detections(cfg).some((item) => item.enabled && count > item.drone_count);
}

// With n distinct occupied numbers, at most n + 1 candidates need checking.
// Explicit wraparound also avoids incrementing a JS number past its safe range.
function nextFree(used: Set<number>, preferred: number, min: number, max: number) {
  let value = Number.isSafeInteger(preferred) && preferred >= min && preferred <= max ? preferred : min;
  const attempts = Math.min(max - min + 1, used.size + 1);
  for (let i = 0; i < attempts; i++) {
    if (!used.has(value)) return value;
    value = value === max ? min : value + 1;
  }
  return null;
}

export function nextDetector(items: config.DetectionConfig[]) {
  const last = items.at(-1);
  if (!last) return null;
  const ids = new Set(items.map((item) => item.deviceID));
  const ports = new Set(items.map((item) => item.port));
  const deviceID = nextFree(ids, last.deviceID + 1, 1, Number.MAX_SAFE_INTEGER);
  // Preserve an explicit low-port sequence. Otherwise exhaust the unprivileged range first.
  const preferredPort = last.port + 2;
  const port = last.port > 0 && preferredPort < 1024
    ? nextFree(ports, preferredPort, 1, 65535)
    : nextFree(ports, preferredPort, 1024, 65535) ?? nextFree(ports, 1, 1, 1023);
  if (deviceID === null || port === null) return null;
  return new config.DetectionConfig({ ...last, enabled: true, deviceID, port });
}
