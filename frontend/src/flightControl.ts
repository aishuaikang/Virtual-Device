// Bearings increase clockwise from north. Ignore the centre of the dial,
// where a few pixels of movement could otherwise flip the bearing by 180°.
export function dialHeading(dx: number, dy: number, radius: number) {
  if (!(radius > 0) || !Number.isFinite(dx) || !Number.isFinite(dy) ||
      Math.hypot(dx, dy) < radius * 0.4) return null;
  const angle = (Math.atan2(dx, -dy) * 180 / Math.PI + 360) % 360;
  const nearest = Math.round(angle / 45) * 45;
  return (Math.abs(nearest - angle) <= 3 ? nearest : Math.round(angle)) % 360;
}

export function turnWithKey(heading: number, key: string, shift = false) {
  const step = shift ? 10 : 1;
  switch (key) {
    case "ArrowRight":
    case "ArrowUp": return (Math.round(heading) + step) % 360;
    case "ArrowLeft":
    case "ArrowDown": return (Math.round(heading) + 360 - step) % 360;
    case "Home": return 0;
    case "End": return 359;
    default: return null;
  }
}

export const maxFlightSpeed = 30;
export const fixedRates = Array.from({ length: 10 }, (_, i) => ({ value: i + 1, label: (i + 1) + " Hz" }));
