import { expect, test } from "bun:test";
import { coordinateValue } from "../src/coordinates";

test("offline coordinate entry preserves signs, decimals and the geographic boundaries", () => {
  expect(coordinateValue(" -33.856784 ", 90)).toBe(-33.856784);
  expect(coordinateValue("−70,671912", 180)).toBe(-70.671912);
  expect(coordinateValue("+.5", 90)).toBe(0.5);
  expect(coordinateValue("0", 180)).toBe(0);
  expect(coordinateValue("1e-7", 90)).toBe(1e-7);
  for (const limit of [90, 180] as const) {
    for (const sign of [-1, 1]) {
      expect(coordinateValue(String(sign * limit), limit)).toBe(sign * limit);
      expect(coordinateValue(String(sign * (limit + 0.0000001)), limit)).toBeNull();
    }
  }
});

test("an incomplete or invalid coordinate cannot confirm a stale point", () => {
  for (const value of ["", " ", "-", "+", ".", "-.", "NaN", "Infinity", "0x40", "10,1.1", "1,2,3", "1e", "1e999"]) {
    expect(coordinateValue(value, 180)).toBeNull();
  }
});
