import type { engine } from "./models";

export type DHYPSnapshot = NonNullable<engine.Status["dhyp"]>;
export const demoModes = ["circle", "linear", "fixed", "off"] as const;

// Three equal rings, expanding in round steps. Keep the marker away from
// the compass labels and the scale stable while the bearing changes.
export function positionPlot({ bearing, offsetMeters }: Pick<DHYPSnapshot, "bearing" | "offsetMeters">) {
  const target = Math.max(10, offsetMeters / 2.4);
  const unit = 10 ** Math.floor(Math.log10(target));
  const step = [1, 2, 2.5, 5, 10].find(n => n * unit >= target)! * unit;
  const radians = bearing * Math.PI / 180;
  const radius = (offsetMeters / step) * 50;
  return { step, radius, x: radius * Math.sin(radians), y: -radius * Math.cos(radians) };
}
