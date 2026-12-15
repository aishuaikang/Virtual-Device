import { DEVICES, hasEnabledDetector, isSimulation, moduleStatus, type PageId, type Panel } from "./devices";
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

export function issuePage(cause: unknown) {
  const reason = errorReason(cause);
  if (reason?.startsWith("fpv.")) return "fpv";
  if (reason?.startsWith("gps.")) return "gps";
  const message = errorText(cause);
  return DEVICES.find(({ id }) => message.startsWith(id + ":"))?.id;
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
