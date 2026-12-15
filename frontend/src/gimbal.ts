import { moduleStatus } from "./devices";
import type { engine } from "./models";

// The simulated snapshot is the only source of angles. Zero is a valid reading.
export function gimbalReadings(status: engine.Status) {
  const ptz = status.running && moduleStatus(status, "directional_defense")?.running
    ? status.directionalDefense?.ptz : undefined;
  return {
    horizontal: finiteAngle(ptz?.horizontalAngle),
    pitch: finiteAngle(ptz?.pitchAngle),
  };
}

function finiteAngle(value: number | undefined) {
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

export function angleText(angle: number | null) {
  return angle === null ? "—" : angle.toFixed(2) + "°";
}
