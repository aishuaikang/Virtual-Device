import { expect, test } from "bun:test";
import { altitudeValue, coordinateValue, decimalValue, validGPSFix } from "../src/coordinates";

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

test("station altitude accepts finite signed values and rejects incomplete drafts", () => {
  expect(decimalValue("−125,25")).toBe(-125.25);
  expect(decimalValue("0")).toBe(0);
  expect(decimalValue("5000.25")).toBe(5000.25);
  expect(altitudeValue("-12.375", true)).toBe(-12.375);
  expect(altitudeValue("1e100", true)).toBeNull();
  expect(altitudeValue("1e100", false)).toBe(1e100);
  for (const value of ["", "-", "1e999", "NaN", "12m"]) expect(decimalValue(value)).toBeNull();
});

test("GPS reporting validates coordinates at the same precision as the platform", () => {
  expect(validGPSFix(90, -180)).toBe(true);
  expect(validGPSFix(-0.1, 0.01)).toBe(true);
  expect(validGPSFix(0, 100)).toBe(false);
  expect(validGPSFix(45, 1e-10)).toBe(false);
  expect(validGPSFix(-0.02, 0.09)).toBe(false);
});
