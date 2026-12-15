import { expect, test } from "bun:test";
import { dialHeading, turnWithKey } from "../src/flightControl";

test("the dial uses the same clockwise bearings as the aircraft on the grid", () => {
  for (const radius of [65, 90, 114]) {
    for (let heading = 0; heading < 360; heading++) {
      const angle = (heading * Math.PI) / 180;
      const actual = dialHeading(radius * Math.sin(angle), -radius * Math.cos(angle), radius);
      const distance = Math.abs(actual! - heading);
      expect(Math.min(distance, 360 - distance)).toBeLessThanOrEqual(3);
    }
  }
  expect(dialHeading(0, -100, 100)).toBe(0);
  expect(dialHeading(70, -68, 100)).toBe(45);
  expect(dialHeading(100, 0, 100)).toBe(90);
  expect(dialHeading(0, 100, 100)).toBe(180);
  expect(dialHeading(-100, 0, 100)).toBe(270);
  expect(dialHeading(-1, -90, 100)).toBe(0);
  expect(dialHeading(50, -86.6, 100)).toBe(30);
});

test("the centre, an unmeasured dial and invalid pointer positions cannot steer", () => {
  expect(dialHeading(0, 0, 100)).toBeNull();
  expect(dialHeading(12, -22, 100)).toBeNull();
  expect(dialHeading(4, 10, 0)).toBeNull();
  expect(dialHeading(NaN, 58, 80)).toBeNull();
  expect(dialHeading(58, Infinity, 80)).toBeNull();
});

test("keyboard steps wrap through north and leave unrelated keys alone", () => {
  expect(turnWithKey(0, "ArrowLeft")).toBe(359);
  expect(turnWithKey(359, "ArrowRight")).toBe(0);
  expect(turnWithKey(359, "ArrowUp", true)).toBe(9);
  expect(turnWithKey(6, "ArrowDown", true)).toBe(356);
  expect(turnWithKey(50, "Home")).toBe(0);
  expect(turnWithKey(50, "End")).toBe(359);
  expect(turnWithKey(10, "Tab")).toBeNull();
});
