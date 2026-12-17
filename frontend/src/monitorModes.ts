import { moduleStatus, type Simulation } from "./devices";
import type { engine } from "./models";

export type Mode = Simulation | "drones" | "orientation" | "narrowband" | "fpv" | "dhyp";

export function modeFrom(value: string | null): Mode {
  return value === "analysis" || value === "detection" || value === "orientation" || value === "narrowband" || value === "dhyp"
    ? value : "drones";
}

// Without flights or signals the overview shows the full RTSP address in its own panel.
export function compactFPVURL(status: engine.Status, mode: Mode) {
  if (mode === "fpv") return undefined;
  if (mode === "drones" && !moduleStatus(status, "analysis")?.running && !moduleStatus(status, "detection")?.running) {
    return undefined;
  }
  return status.fpvRTSPURL;
}

export function monitorModes(status: engine.Status | null, all = false): Mode[] {
  const signals = all || moduleStatus(status, "detection")?.running;
  const flights = all || moduleStatus(status, "analysis")?.running;
  const modes: Mode[] = [];
  if ((!signals && !flights) || (signals && flights)) modes.push("drones");
  if (signals) modes.push("detection");
  if (flights) modes.push("analysis");
  if (all || moduleStatus(status, "dhyp")?.running) modes.push("dhyp");
  if (all || moduleStatus(status, "directional_defense")?.running) modes.push("orientation");
  if (all || moduleStatus(status, "directional_narrowband_defense")?.running) modes.push("narrowband");
  return modes;
}
