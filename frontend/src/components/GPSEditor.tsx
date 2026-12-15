import { Button, Select } from "antd";
import { useTranslation } from "react-i18next";
import type { config, engine } from "../models";
import { gpsDefaults, gpsLocationIP } from "../devices";
import { Advanced, Field, NumberField, TextField } from "./ConfigFields";
import { GPSLocation, GPSReadings } from "./GPSStatus";
import Icon from "./Icon";
import { CenterFields } from "./TargetEditor";

interface Props {
  cfg: config.Config;
  status: engine.Status;
  addresses: string[];
  disabled: boolean;
  patch: (value: Partial<config.GPSConfig>) => void;
}

export default function GPSEditor({ cfg, status, addresses, disabled, patch }: Props) {
  const { t } = useTranslation();
  const gps = cfg.gps;
  const defaults = gpsDefaults(cfg);
  const server = status.gps?.host || gps.host.trim() || defaults.host;
  const ip = gpsLocationIP(server, status.gps?.sourceIP || gps.source_ip);
  const options = [...new Set(["127.0.0.1", ...addresses])];

  return (
    <div className="gps-layout">
      <GPSLocation status={status} ip={ip}>
        {!status.gps && (
          <div className="gps-connection">
            <TextField label={t("gps.server")} value={gps.host} disabled={disabled}
              placeholder={t("gps.automatic", { value: defaults.host })}
              onChange={(host) => patch({ host })} />
            <Advanced>
              <Field label={t("gps.source")}>
                <Select aria-label={t("gps.source")} disabled={disabled} value={gps.source_ip}
                  options={[{ value: "", label: t("drones.auto") }, ...options.map((ip) => ({ value: ip, label: ip }))]}
                  onChange={(source_ip) => patch({ source_ip })} />
              </Field>
              <NumberField label={t("config.port")} min={1} max={65535} value={gps.port}
                disabled={disabled} onChange={(port) => patch({ port })} />
            </Advanced>
          </div>
        )}
      </GPSLocation>
      <section className="surface module-editor gps-editor" aria-label={t("gps.position")}>
        {status.gps ? (
          <>
            <div className="section-heading">
              <h2><Icon name="pin" />{t("gps.position")}</h2>
            </div>
            <GPSReadings status={status} />
          </>
        ) : (
          <>
            <CenterFields cfg={{ center_point: gps.position ?? defaults.position }}
              title={t("gps.position")} disabled={disabled}
              patch={({ center_point }) => patch({ position: center_point })} />
            <NumberField label={t("gps.altitude")} value={gps.altitude} step="any"
              disabled={disabled} onChange={(altitude) => patch({ altitude })} />
          </>
        )}
        <div className="gps-follow">
          <span className="gps-position-mode">
            <Icon name={gps.position ? "pin" : "crosshair"} />
            {t(gps.position ? "drones.manual" : "drones.auto")}
          </span>
          {!gps.position && <span>{t(status.gps ? "config.centerPoint" : "gps.inherit")}</span>}
          {!status.gps && gps.position && (
            <Button className="gps-reset" type="link" disabled={disabled}
              onClick={() => patch({ position: undefined })}>{t("gps.reset")}</Button>
          )}
        </div>
      </section>
    </div>
  );
}
