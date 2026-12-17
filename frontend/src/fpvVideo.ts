import { moduleStatus } from "./devices";
import type { config, engine } from "./models";
import coast from "./assets/fpv/coast.webp";
import forest from "./assets/fpv/forest.webp";
import ridge from "./assets/fpv/ridge.webp";
import vineyard from "./assets/fpv/vineyard.webp";

export const FPV_PRESETS = [
  {
    id: "coast", thumbnail: coast, author: "Holler FPV", videoID: "RuRq5ZeLp94",
    title: "Cinematic FPV Flight on Washington Coast | 4K",
  },
  {
    id: "forest", thumbnail: forest, author: "anotherview", videoID: "YIVmkSoJFqE",
    title: "Finnland == Wald! Viel! Eigentlich sogar noch mehr!",
  },
  {
    id: "ridge", thumbnail: ridge, author: "DanielPeckham", videoID: "1ACmyjBgjuY",
    title: "Mountain Cloud Surfing - Mt. Baldy - DJI FPV Drone with GoPro Bones",
  },
  {
    id: "vineyard", thumbnail: vineyard, author: "DanielPeckham", videoID: "25MSStMWjOA",
    title: "Golden California Cinematic FPV: Paso Robles Vineyards, Deer & Golden Hills - iFlight BOB57 O3 6s",
  },
] as const;

export type FPVVideoSource = Pick<config.BaseConfig, "video_file" | "video_preset">;

// Selecting a local file keeps the last preset for "Restore built-in video".
export function activeFPVPreset(source: FPVVideoSource) {
  if (source.video_file) return null;
  const id = source.video_preset || FPV_PRESETS[0].id;
  return FPV_PRESETS.find((item) => item.id === id) ?? null;
}

export function canSwitchFPVPreset(settings: config.BaseConfig, status: engine.Status, live: boolean) {
  return live && settings.enabled && settings.rtsp_enabled && !settings.video_file &&
    status.running && !!moduleStatus(status, "fpv")?.running && !!status.fpvRTSPURL;
}

// A wildcard listener serves every interface. Keep the backend's loopback URL
// and offer a copyable link for each network using the actual port and path.
export function fpvStreamURLs(url: string, host: string, interfaces: string[]) {
  if (host.trim() !== "0.0.0.0") return [url];
  const stream = new URL(url);
  return [url, ...interfaces.map(ip => {
    stream.hostname = ip;
    return stream.href;
  })];
}
