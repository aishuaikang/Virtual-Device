import { expect, test } from "bun:test";
import { deviceEndpoint, deviceState, toggleDevice } from "../src/devices";
import { config, engine } from "../wailsjs/go/models";

const settings = {
  directional_defense: { enabled: true, host: "localhost", port: 21001 },
  omnidirectional_defense: { enabled: true, hosts: ["localhost"], port: 21002 },
  directional_narrowband_defense: { enabled: true, host: "localhost", port: 21003 },
};

for (const id of Object.keys(settings) as Array<keyof typeof settings>) {
  test(`${id} uses the same ID for configuration, status and toggling`, () => {
    const cfg = new config.Config(settings);
    const status = new engine.Status({
      running: true,
      modules: [{ name: id, connected: true }],
    });

    expect(deviceEndpoint(cfg, id)).toBe(`localhost:${settings[id].port}`);
    expect(deviceState(cfg, id, status)).toBe("connected");
    const disabled = toggleDevice(cfg, id, false);
    expect(deviceState(disabled, id, status)).toBe("disabled");
    expect(cfg[id].enabled).toBe(true);
    expect(disabled[id].port).toBe(settings[id].port);
  });
}
