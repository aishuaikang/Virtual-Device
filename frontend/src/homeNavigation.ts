import { DEVICES, hasEnabledDetector, isSimulation, moduleStatus, type DeviceId, type PageId, type Panel } from "./devices";
import type { config, engine } from "./models";
import type { Mode } from "./monitorModes";
import { errorReason, errorText } from "./i18n/errors";

// Navigation belongs to the editor, so an idle or disabled module is still reachable.
export const HOME_PAGES = [{ id: "drones", icon: "layers" }, ...DEVICES] as const;

export function pageLabel(page: PageId) {
  if (page === "drones") return "monitor.drones";
  return isSimulation(page) ? `workspace.${page}` : `devices.${page}`;
}

const liveModes: Partial<Record<PageId, Mode>> = {
  drones: "drones",
  detection: "detection",
  analysis: "analysis",
  dhyp: "dhyp",
  directional_defense: "orientation",
  directional_narrowband_defense: "narrowband",
};

export function pageContent(page: PageId, cfg: config.Config, status: engine.Status, requested?: Panel) {
  const running = page === "drones" ? status.running : !!moduleStatus(status, page)?.running;
  const mode = running ? liveModes[page] : undefined;
  const panels: Panel[] = [];
  if (mode) panels.push("live");
  if (page !== "drones" && page !== "fpv") {
    if (isSimulation(page)) panels.push("targets");
    panels.push("settings");
  }
  // Device-level options are where a missing detector can be enabled and joint targets edited.
  const needsDevice = page === "detection" && (!hasEnabledDetector(cfg) || cfg.joint_direction.enabled);
  const panel = requested && panels.includes(requested) ? requested
    : !mode && needsDevice ? "settings" : panels[0];
  return { running, panels, panel, mode: panel === "live" ? mode : undefined };
}

type IssueDestination = { page: DeviceId; panel: "settings" | "targets" } | { page: "station" };

// Wails puts the validation section in Error.cause. Listener failures happen
// later, during engine startup, and carry a module prefix instead.
export function issueDestination(error: unknown, cfg: config.Config): IssueDestination | undefined {
  const cause = error instanceof Error ? error.cause : undefined;
  const section = cause && typeof cause === "object" && "section" in cause ? cause.section : undefined;
  const message = errorText(error);
  if (section === "station") return { page: "station" };
  if (section === "timing") {
    return { page: cfg.fpv.enabled ? "fpv" : "omnidirectional_defense", panel: "settings" };
  }
  if (section === "analysis_targets" || section === "detection_targets") {
    return { page: section === "analysis_targets" ? "analysis" : "detection", panel: "targets" };
  }
  const device = DEVICES.find(({ id }) => id === section) ?? DEVICES.find(({ id }) => message.startsWith(id + ":"));
  if (device) return { page: device.id, panel: "settings" };

  // Also handle plain-text errors from older desktop builds during live reload.
  const reason = errorReason(error);
  if (reason === "gps.badPosition" || reason === "dhyp.badPosition") return { page: "station" };
  if (reason?.startsWith("gps.")) return { page: "gps", panel: "settings" };
  if (reason?.startsWith("dhyp.")) return { page: "dhyp", panel: "settings" };
  if (reason?.startsWith("fpv.") || /^FPV配置错误/.test(message)) return { page: "fpv", panel: "settings" };
  if (/^解析目标/.test(message)) return { page: "analysis", panel: "targets" };
  if (/^侦测目标/.test(message)) return { page: "detection", panel: "targets" };
  if (/^(detection\[|联合测向)/.test(message)) return { page: "detection", panel: "settings" };
  if (/^analysis配置错误/.test(message)) return { page: "analysis", panel: "settings" };
  if (/^精准测向/.test(message)) return { page: "precision_df", panel: "settings" };
  if (/^全向防御/.test(message)) return { page: "omnidirectional_defense", panel: "settings" };
  if (/^定向窄带防御/.test(message)) return { page: "directional_narrowband_defense", panel: "settings" };
  if (/^定向防御/.test(message)) return { page: "directional_defense", panel: "settings" };
}

// Prefer all tabs. Reserve the width of More only when there is actual overflow.
export function visiblePageCount(available: number, widths: number[], more: number, gap: number) {
  let used = 0;
  let fit = 0;
  for (let i = 0; i < widths.length; i++) {
    used += widths[i] + (i ? gap : 0);
    if (used > available) return fit;
    if (used + gap + more <= available) fit = i + 1;
  }
  return widths.length;
}
