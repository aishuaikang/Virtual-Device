import { expect, test } from "bun:test";
import { angleText, gimbalReadings } from "../src/gimbal";
import { engine } from "../src/models";

function sample(horizontalAngle: number, pitchAngle: number) {
  return engine.Status.createFrom({
    running: true,
    modules: [{ name: "directional_defense", running: true }],
    directionalDefense: { ptz: { horizontalAngle, pitchAngle } },
  });
}

test("the readout follows each virtual snapshot without a separate editable angle", () => {
  for (const [h, v] of [[11.37, 0], [0, -3.25], [176.42, 16.51], [359.99, 1], [0, 0]]) {
    const state = sample(h, v);
    expect(gimbalReadings(state)).toEqual({ horizontal: h, pitch: v });
  }
  expect(angleText(11.37)).toBe("11.37°");
  expect(angleText(0)).toBe("0.00°");
  expect(angleText(-3.25)).toBe("-3.25°");
  expect(angleText(null)).toBe("—");
});

test("a missing or stopped session never looks like a zero-angle reading", () => {
  const empty = { horizontal: null, pitch: null };
  const state = sample(11.37, 0);
  state.running = false;
  expect(gimbalReadings(state)).toEqual(empty);
  state.running = true;
  state.modules[0].running = false;
  expect(gimbalReadings(state)).toEqual(empty);
  state.modules[0].running = true;
  state.directionalDefense = null;
  expect(gimbalReadings(state)).toEqual(empty);
  expect(gimbalReadings(sample(NaN, 0))).toEqual({ horizontal: null, pitch: 0 });
  expect(gimbalReadings(sample(0, Infinity))).toEqual({ horizontal: 0, pitch: null });
});
