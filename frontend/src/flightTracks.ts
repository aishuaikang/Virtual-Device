import type { mocks } from "./models";

export type FlightPoint = mocks.FlightPoint;
export type History = Partial<Record<string, FlightPoint[]>>;
export type TargetRow = {
  drone: mocks.DroneSnapshot;
  deviceIds: number[];
};
export type Flight = {
  id: string;
  label: string;
  number: string;
  color: string;
  manualHeading?: number;
  points: FlightPoint[];
};

const KEEP_MS = 300_000;
const COLORS = ["#51ccff", "#42e6af", "#ffb968", "#b9a0ff", "#ff7eae", "#71ebfb",
  "#c4e770", "#fc948a", "#8cafff", "#f69bff", "#96dac5", "#f4db6a"];
// Stable slots match the sidebar, markers and details across refreshes. Runtime
// IDs remain private keys and can grow for as long as the process is running.
export function trackNumber(index: number) {
  return String(index + 1).padStart(2, "0");
}

export function trackColor(index: number) {
  return COLORS[index % COLORS.length];
}

export function recentTrack(points: FlightPoint[], seconds: number) {
  if (!points.length) return points;
  const cutoff = points[points.length - 1].simulated_at - seconds * 1000;
  return points.filter((point) => point.simulated_at >= cutoff);
}

export function flightCursors(ids: string[], history: History) {
  return Object.fromEntries(ids.map((id) => [id, history[id]?.at(-1)?.at ?? 0]));
}

// Runtime IDs distinguish refreshed targets even if their serials are reused.
// The service returns chronological points strictly after the supplied cursor.
export function mergeFlights(ids: string[], history: History, incoming: History, now: number): History {
  const next: History = {};
  const cutoff = now - KEEP_MS;
  for (const id of ids) {
    const existing = history[id] ?? [];
    const points = existing.filter(({ at }) => at >= cutoff);
    for (const point of incoming[id] ?? []) {
      if (point.at < cutoff || point.at <= (points.at(-1)?.at ?? 0)) continue;
      if (![point.at, point.simulated_at, point.lng, point.lat, point.speed, point.heading].every(Number.isFinite)) continue;
      if (Math.abs(point.lat) > 90 || Math.abs(point.lng) > 180) continue;
      if (points.length && point.simulated_at <= points[points.length - 1].simulated_at) continue;
      points.push(point);
    }
    if (points.length) next[id] = recentTrack(points.slice(-301), KEEP_MS / 1000);
  }
  return next;
}

// Keep a track crossing the international date line on the same copy of Earth.
export function nearLongitude(longitude: number, anchor: number) {
  return longitude + 360 * Math.round((anchor - longitude) / 360);
}

const radians = Math.PI / 180;
const earthRadius = 6_371_000;
export function trackDistance(points: FlightPoint[]) {
  let meters = 0;
  for (let i = 1; i < points.length; i++) {
    const from = points[i - 1], to = points[i];
    const h = Math.sin((to.lat - from.lat) * radians / 2) ** 2
      + Math.cos(from.lat * radians) * Math.cos(to.lat * radians)
      * Math.sin((to.lng - from.lng) * radians / 2) ** 2;
    meters += 2 * earthRadius * Math.asin(Math.sqrt(Math.min(1, h)));
  }
  return meters;
}

export function distanceText(meters: number) {
  return meters >= 1000 ? (meters / 1000).toFixed(2) + " km" : Math.round(meters) + " m";
}

// A local metric projection with one scale for both axes preserves the shape
// of a short flight even when other targets are kilometres away.
export function miniTrack(points: FlightPoint[], width = 62, height = 38) {
  if (!points.length) return [];
  const first = points[0];
  const factor = Math.cos(first.lat * radians);
  const path = points.map(({ lat, lng }) => ({
    x: (nearLongitude(lng, first.lng) - first.lng) * factor,
    y: first.lat - lat,
  }));
  const xs = path.map((p) => p.x), ys = path.map((p) => p.y);
  const left = Math.min(...xs), right = Math.max(...xs), top = Math.min(...ys), bottom = Math.max(...ys);
  const scale = Math.min((width - 10) / (right - left), (height - 10) / (bottom - top), 1e8);
  return path.map(({ x, y }) => ({
    x: width / 2 + (x - (right + left) / 2) * scale,
    y: height / 2 + (y - (bottom + top) / 2) * scale,
  }));
}

export type Pixel = { x: number; y: number };
export function svgPoints(path: Pixel[]) {
  return path.map(({ x, y }) => x.toFixed(2) + "," + y.toFixed(2)).join(" ");
}

// Avoid aircraft, other labels and the fixed map controls. Never move the
// aircraft itself. If there is no space, its slot remains in the side list.
export function labelPosition(
  point: Pixel, placed: Pixel[], width: number, height: number, aircraft: Pixel[] = [],
) {
  if (point.x < 0 || point.y < 0 || point.x > width || point.y > height) return null;
  for (const offset of [0, -22, 22, -44, 44]) {
    for (const side of [1, -1]) {
      const x = point.x + side * 36;
      const y = point.y + offset;
      if (x < 24 || x > width - 24 || y < 16 || y > height - 16) continue;
      if ((x < 62 && y < 70) || (x > width - 72 && y < 126)) continue;
      if (y > height - 62 && (x < 125 || x > width - 172)) continue;
      if (placed.some((p) => Math.abs(p.x - x) < 42 && Math.abs(p.y - y) < 25)) continue;
      if (aircraft.some((p) => Math.abs(p.x - x) < 33 && Math.abs(p.y - y) < 27)) continue;
      return { x, y };
    }
  }
  return null;
}
