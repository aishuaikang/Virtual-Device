import type { AddressOptions } from "../addresses";
import type { config, engine } from "../models";
import { gpsDefaults, gpsLocationIP } from "../devices";
import { GPSLocation, GPSReadings } from "./GPSStatus";
import StationFields from "./StationFields";

interface Props {
  cfg: config.Config;
  status: engine.Status;
  addresses: AddressOptions;
  disabled: boolean;
  patch: (value: Partial<config.GPSConfig>) => void;
}

export default function GPSEditor({ cfg, status, addresses, disabled, patch }: Props) {
  const gps = cfg.gps;
  const defaults = gpsDefaults(cfg);
  const server = status.gps?.host || gps.host.trim() || defaults.host;
  const ip = gpsLocationIP(server, status.gps?.sourceIP || gps.source_ip);

  return (
    <>
      <StationFields settings={gps} addresses={addresses} disabled={disabled} patch={patch} autoHost={defaults.host} />
      <GPSLocation status={status} ip={ip}>
        {status.gps && <GPSReadings status={status} />}
      </GPSLocation>
    </>
  );
}
