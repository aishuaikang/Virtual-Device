import { expect, test } from "bun:test";
import {
  distanceText, flightCursors, labelPosition, mergeFlights, miniTrack, nearLongitude,
  recentTrack, svgPoints, trackColor, trackDistance, trackNumber, type FlightPoint,
} from "../src/flightTracks";

const epoch = 1_780_000_000_000;

function sample(index: number, changes: Partial<FlightPoint> = {}): FlightPoint {
  return {
    at: epoch + index * 100, simulated_at: epoch + index * 1_000,
    lat: 28, lng: 117 + index * 0.00001, heading: 90, speed: 1, ...changes,
  };
}

test("1× and 10× histories use the same simulated window and a wall-clock cursor", () => {
  for (const rate of [1, 2, 5, 10]) {
    const points = Array.from({ length: 361 }, (_, i) => sample(i, { at: epoch + 1_000 * i / rate }));
    const history = mergeFlights(["one"], {}, { one: points }, points.at(-1)!.at);
    expect(history.one).toHaveLength(301);
    expect(history.one![0]).toEqual(points[60]);
    for (const seconds of [30, 60, 300]) {
      expect(recentTrack(history.one!, seconds)).toEqual(points.slice(-seconds - 1));
    }
    expect(flightCursors(["one", "new"], history)).toEqual({ one: points.at(-1)!.at, new: 0 });
  }
});

test("a speed change keeps time continuous and clips a sparse track by simulated time", () => {
  const last = sample(6, { simulated_at: epoch + 301_000 });
  const points = [sample(0), sample(1), sample(2), sample(3), sample(4), sample(5), last];
  const history = mergeFlights(["A"], {}, { A: points }, last.at);
  expect(history.A).toEqual(points.slice(1));
  expect(recentTrack(history.A!, 30)).toEqual([last]);
  expect(recentTrack([], 60)).toEqual([]);
});

test("incremental updates ignore stale IDs, duplicates, invalid samples and backwards data", () => {
  const initial = { A: [sample(0), sample(1)], previousRun: [sample(2)] };
  const incoming = {
    previousRun: [sample(3)],
    A: [
      sample(0), sample(1), sample(2), sample(2), sample(3, { simulated_at: epoch }),
      sample(4, { lng: 190 }), sample(5, { lat: -91 }), sample(6, { speed: NaN }),
      sample(7, { at: Infinity }), sample(8, { heading: NaN }), sample(9, { simulated_at: NaN }),
      sample(10),
    ],
  };
  const next = mergeFlights(["A", "replacement"], initial, incoming, epoch + 1_000);
  expect(next).toEqual({ A: [sample(0), sample(1), sample(2), sample(10)] });
  expect(initial.A).toHaveLength(2);
  expect(mergeFlights(["A"], next, {}, epoch + 301_001)).toEqual({});
  // A refreshed aircraft may reuse the old serial, never its runtime key.
  expect(mergeFlights(["replacement"], next, { replacement: [sample(11)] }, epoch + 1100))
    .toEqual({ replacement: [sample(11)] });
});

test("date-line crossings take the short path at a constant scale", () => {
  const points = [sample(0, { lat: 0, lng: 179.999 }), sample(1, { lat: 0, lng: -179.999 })];
  expect(nearLongitude(-179.999, 179.999)).toBeCloseTo(180.001, 6);
  expect(nearLongitude(179.999, -179.999)).toBeCloseTo(-180.001, 6);
  expect(trackDistance(points)).toBeCloseTo(222.39, 1);
  expect(distanceText(trackDistance(points))).toBe("222 m");
  expect(distanceText(1234)).toBe("1.23 km");
  expect(trackDistance([])).toBe(0);
  expect(svgPoints(miniTrack(points))).toBe("5.00,19.00 57.00,19.00");
  expect(miniTrack([])).toEqual([]);
  expect(miniTrack([points[0], points[0]])).toEqual([{ x: 31, y: 19 }, { x: 31, y: 19 }]);
});

test("track slots are stable and labels avoid other aircraft, labels and map controls", () => {
  expect([0, 9, 99].map(trackNumber)).toEqual(["01", "10", "100"]);
  expect(new Set(Array.from({ length: 12 }, (_, i) => trackColor(i))).size).toBe(12);
  expect(trackColor(12)).toBe(trackColor(0));
  const marker = { x: 200, y: 160 };
  const right = { x: 236, y: 160 }, left = { x: 164, y: 160 };
  expect(labelPosition(marker, [], 480, 320)).toEqual(right);
  expect(labelPosition(marker, [right], 480, 320)).toEqual(left);
  expect(labelPosition(marker, [], 480, 320, [right])).toEqual(left);
  expect(labelPosition({ x: -1, y: 160 }, [], 480, 320)).toBeNull();
  expect(labelPosition({ x: 460, y: 30 }, [], 480, 320)).toBeNull();
  expect(labelPosition({ x: 12, y: 311 }, [], 480, 320)).toBeNull();
});
