import { useEffect, useState } from "react";
import { GetLocalIPs } from "../../bindings/virtual-device-ui/app";
import { addressOptions } from "../addresses";
import type { DeviceId } from "../devices";
import type { config } from "../models";

export function useAddresses(cfg: config.Config, device: DeviceId) {
  const [localIPs, setLocalIPs] = useState<string[]>([]);
  useEffect(() => {
    const request = GetLocalIPs();
    void request.then(ips => setLocalIPs(ips ?? [])).catch(() => undefined);
    return () => { void request.cancel(); };
  }, []);
  return addressOptions(cfg, device, localIPs);
}
