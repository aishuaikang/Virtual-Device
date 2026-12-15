import type { SVGProps } from "react";

const paths = {
  remote: "M7 6h10c2.6 0 3.5 1.9 4 4.7l1.1 6c.5 3.1-2.6 4.2-4.3 2.2L15.3 16H8.7l-2.5 2.9c-1.7 2-4.8.9-4.3-2.2l1.1-6C3.5 7.9 4.4 6 7 6Zm.3 3v4.5M5 11.2h4.5m5.3 1h.2m2.4-2.3h.2",
  pause: "M6.5 5h3v14h-3zm8 0h3v14h-3z",
  pin: "M20 10c0 5.3-8 12-8 12S4 15.3 4 10a8 8 0 1 1 16 0Zm-5 0a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z",
  copy: "M8 8h12v13H8zM4 16H3V3h12v1",
  check: "m4 12 5 5L20 6",
  maximise: "M5 5h14v14H5Z",
  restore: "M8 6V4h12v12h-2M4 8h12v12H4Z",
  external: "M14 4h6v6m0-6-9 9m-1-8H5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1v-5",
  back: "M20 12H4m7-7-7 7 7 7",
  settings: "M9 4l1-2h4l1 2 2 .9 2.2-.4 2 3.4-1.6 1.7.2 2.4-.2 2.4 1.6 1.7-2 3.4-2.2-.4-2 .9-1 2h-4l-1-2-2-.9-2.2.4-2-3.4 1.6-1.7-.2-2.4.2-2.4-1.6-1.7 2-3.4 2.2.4L9 4Zm-.5 8a3.5 3.5 0 1 0 7 0 3.5 3.5 0 1 0-7 0Z",
  radio: "M10 10a2 2 0 1 1 4 0 2 2 0 1 1-4 0ZM8 15a6.5 6.5 0 0 1 0-10m8 0a6.5 6.5 0 0 1 0 10M5 18A10.5 10.5 0 0 1 5 2m14 0a10.5 10.5 0 0 1 0 16m-7-6-3 10h6l-3-10Z",
  analysis: "M3 17V7m4 7V4m5 16V9m5 4V3m4 14V7M3 21v-1m4-3v1m10-1v2m4 1v1",
  shield: "m12 2 8 3v6c0 5-3.7 8.8-8 11-4.3-2.2-8-6-8-11V5l8-3Zm0 5v9m-4-5h8",
  channels: "M5 3v5m0 4v9m7-18v10m0 4v4m7-18v2m0 4v12M3 8h4v4H3zm7 5h4v4h-4zm7-8h4v4h-4z",
  orbit: "M6 12a6 6 0 1 1 12 0 6 6 0 1 1-12 0Zm0-2c-4 3-5.3 7-3 8.2 3.2 1.9 16.8-5 18.6-10.5 1-3-2.4-3.2-5.7-2.2",
  layers: "m3 7 9-5 9 5-9 5-9-5Zm0 5 9 5 9-5M3 17l9 5 9-5",
  list: "m4 7 1 1 3-4m3 2h9M4 13l1 1 3-4m3 2h9M4 19l1 1 3-4m3 2h9",
  menu: "M3 6h18M3 12h18M3 18h18",
  folder: "M3 7V5a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Zm0 3h18",
  network: "M9 3h6v5H9zm-6 13h6v5H3zm12 0h6v5h-6zM6 16v-4h12v4m-6-8v4",
  activity: "M2 12h4l3-8 5 16 3-8h5",
  info: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 11v5m0-9v.4",
  laptop: "M4 16V5h16v11H4ZM2 19h20",
  server: "M4 3h16a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1Zm0 11h16a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-5a1 1 0 0 1 1-1ZM7 6.5h.1M7 17.5h.1",
  compass: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Zm-5-4-2 6-6 2 2-6 6-2Z",
  crosshair: "M19 12a7 7 0 1 1-14 0 7 7 0 0 1 14 0ZM12 2v5m0 10v5M2 12h5m10 0h5",
  video: "M3 6h12v12H3Zm12 4 6-3v10l-6-3",
  wave: "M3 12h3l3-7 6 14 3-7h3",
  globe: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM3 12h18M12 3c4 5 4 13 0 18-4-5-4-13 0-18Z",
  play: "m9 5 10 7-10 7Z",
  stop: "M6 6h12v12H6Z",
  plus: "M12 5v14M5 12h14",
  close: "m6 6 12 12M6 18 18 6",
  chevron: "m9 5 7 7-7 7",
  more: "M5 11a1 1 0 1 0 0 2 1 1 0 1 0 0-2Zm7 0a1 1 0 1 0 0 2 1 1 0 1 0 0-2Zm7 0a1 1 0 1 0 0 2 1 1 0 1 0 0-2Z",
  minus: "M5 12h14",
  fit: "M9 4H4v5m11-5h5v5M4 15v5h5m11-5v5h-5M9 12a3 3 0 1 1 6 0 3 3 0 1 1-6 0Z",
  route: "M8 6a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Zm0 0h9a3 3 0 1 1 0 6H7a3 3 0 1 0 0 6h9m5 0a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Z",
  trash: "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7",
  save: "M5 3h12l4 4v14H3V3h2Zm2 0v6h10V3M7 21v-8h10v8",
  download: "M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5",
} as const;

export type IconName = keyof typeof paths;

export default function Icon({
  name,
  ...props
}: SVGProps<SVGSVGElement> & { name: IconName }) {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      {...props}
    >
      <path d={paths[name]} />
    </svg>
  );
}
