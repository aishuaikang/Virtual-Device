import { expect, test } from "bun:test";
import { activeFPVPreset, canSwitchFPVPreset, fpvStreamURLs, FPV_PRESETS } from "../src/fpvVideo";
import { config, engine } from "../src/models";

test("stream links use the selected interface, with usable URLs for a wildcard listener", () => {
  const loopback = "rtsp://127.0.0.1:8554/live/1_1";
  const lan = "rtsp://192.0.2.5:8554/live/1_1";
  const interfaces = ["192.0.2.5", "10.0.0.6"];
  expect(fpvStreamURLs(lan, "192.0.2.5", interfaces)).toEqual([lan]);
  expect(fpvStreamURLs(loopback, "127.0.0.1", interfaces)).toEqual([loopback]);
  expect(fpvStreamURLs(loopback, " 0.0.0.0 ", interfaces))
    .toEqual([loopback, lan, "rtsp://10.0.0.6:8554/live/1_1"]);
  expect(fpvStreamURLs(loopback, "0.0.0.0", [])).toEqual([loopback]);
});

test("a local file takes priority and restoring the built-in video remembers the last preset", () => {
  const settings = new config.BaseConfig();
  expect(activeFPVPreset(settings)?.id).toBe("coast");
  settings.video_preset = "missing";
  expect(activeFPVPreset(settings)).toBeNull();
  expect(FPV_PRESETS.map(({ id }) => id)).toEqual(["coast", "forest", "ridge", "vineyard"]);
  for (const preset of FPV_PRESETS) {
    settings.video_preset = preset.id;
    expect(activeFPVPreset(settings)).toBe(preset);
    settings.video_file = "/videos/drone.mp4";
    expect(activeFPVPreset(settings)).toBeNull();
    settings.video_file = "";
    expect(activeFPVPreset(settings)).toBe(preset);
  }
});

test("only an active built-in stream allows live changes outside pending operations", () => {
  const settings = new config.BaseConfig({ enabled: true, rtsp_enabled: true, video_preset: "forest" });
  const status = engine.Status.createFrom({
    running: true, modules: [{ name: "fpv", running: true, connected: false }],
    fpvRTSPURL: "rtsp://127.0.0.1:554/live/1_1",
  });
  expect(canSwitchFPVPreset(settings, status, true)).toBe(true);
  expect(canSwitchFPVPreset(settings, status, false)).toBe(false);
  for (const change of [{ enabled: false }, { rtsp_enabled: false }, { video_file: "clip.mp4" }]) {
    expect(canSwitchFPVPreset(new config.BaseConfig({ ...settings, ...change }), status, true)).toBe(false);
  }
  for (const change of [{ running: false }, { modules: [] }, { fpvRTSPURL: undefined }]) {
    expect(canSwitchFPVPreset(settings, new engine.Status({ ...status, ...change }), true)).toBe(false);
  }
});
