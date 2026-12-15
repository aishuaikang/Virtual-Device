import { moduleStatus } from "./devices";
import type { engine } from "./models";

// Connection, session and the displayed on/off state are three separate things.
export function directionalStatus(status: engine.Status): boolean | null {
  const view = status.directionalDefense;
  if (!status.running || !moduleStatus(status, "directional_defense")?.running || !view) return null;
  return !!(view.signalSources?.some((item) => item.enabled) || view.narrowbandAmps?.some((item) => item.enabled));
}

// Keep the five positions stable, including when a snapshot disappears.
// Both the overview and the detailed rows use the same display values.
export function faceRows(status: engine.Status) {
  const mask = status.running && moduleStatus(status, "directional_narrowband_defense")?.running
    ? status.directionalNarrowbandDefense?.outputMask : undefined;
  return Array.from({ length: 5 }, (_, index) => {
    const cells = [0, 1, 2].map((offset) => {
      const bit = index * 3 + offset;
      return { channel: bit + 1, enabled: mask == null ? null : Boolean(mask & (1 << bit)) };
    });
    return { number: index + 1, cells, active: mask == null ? null : cells.some((cell) => cell.enabled) };
  });
}

export function stateLabel(value: boolean | null) {
  return value === null ? "orientation.empty" : value ? "runtime.outputOn" : "runtime.outputOff";
}
