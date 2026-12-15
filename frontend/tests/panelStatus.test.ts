import { expect, test } from "bun:test";
import { engine } from "../src/models";
import { directionalStatus, faceRows, stateLabel } from "../src/panelStatus";

function simulatedStatus() {
  return engine.Status.createFrom({
    running: true,
    modules: [
      { name: "directional_defense", running: true },
      { name: "directional_narrowband_defense", running: true },
    ],
    directionalDefense: { signalSources: [{ enabled: false }] },
    directionalNarrowbandDefense: { outputMask: 0 },
  });
}

test("the status badge distinguishes an active, inactive and unavailable simulation", () => {
  const status = simulatedStatus();
  expect(stateLabel(directionalStatus(status))).toBe("runtime.outputOff");
  status.directionalDefense!.signalSources[0].enabled = true;
  expect(stateLabel(directionalStatus(status))).toBe("runtime.outputOn");
  status.modules[0].running = false;
  expect(stateLabel(directionalStatus(status))).toBe("orientation.empty");
  status.modules[0].running = true;
  status.directionalDefense = null;
  expect(directionalStatus(status)).toBeNull();
});

test("the five display positions stay visible and clear stale highlights", () => {
  const status = simulatedStatus();
  const flags = () => faceRows(status).map((row) => row.active);
  const unknown = Array(5).fill(null);
  expect(faceRows(status).map((row) => row.number)).toEqual([1, 2, 3, 4, 5]);
  expect(flags()).toEqual(Array(5).fill(false));
  status.directionalNarrowbandDefense!.outputMask = 4161;
  expect(flags()).toEqual([true, false, true, false, true]);
  status.modules[1].running = false;
  expect(flags()).toEqual(unknown);
  status.modules[1].running = true;
  status.running = false;
  expect(flags()).toEqual(unknown);
  status.running = true;
  status.directionalNarrowbandDefense = null;
  expect(flags()).toEqual(unknown);
});
