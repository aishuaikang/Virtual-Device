import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { moduleStatus } from "../devices";
import type { engine } from "../models";
import CopyAddress from "./CopyAddress";
import Icon from "./Icon";

type Props = { status: engine.Status; ip: string };

export function GPSAddress({ status, ip, compact = false }: Props & { compact?: boolean }) {
  const { t } = useTranslation();
  const row = moduleStatus(status, "gps");
  const state = row?.running ? (row.connected ? "connected" : "waiting") : "stopped";
  const label = compact ? `GPS · ${t("states." + state)} · ${t("gps.address")}` : t("gps.address");
  const hint = ip ? label + " · " + t("gps.copy", { ip }) : label;
  return (
    <CopyAddress key={ip} value={ip} hint={hint} copied={compact ? t("gps.paste") : undefined}
      className={`gps-address ${compact ? "compact" : ""} ${state}`}>
      {compact && <><Icon name="pin" width={15} height={15} />GPS</>}
    </CopyAddress>
  );
}

export function GPSLocation({ status, ip, showState, children }: Props & { showState?: boolean; children?: ReactNode }) {
  const { t } = useTranslation();
  const row = moduleStatus(status, "gps");
  const station = status.gps;
  const state = row?.connected ? "connected" : "waiting";

  return (
    <section className="surface gps-summary" aria-label={t("devices.gps")}>
      <div className="gps-summary-heading">
        <span className="gps-icon"><Icon name="network" width={18} height={18} /></span>
        <h2>{t("gps.address")}</h2>
        {station && showState && <span className={"device-state state-" + state}>
          <i className={"state-dot state-" + state} />{t("states." + state)}
        </span>}
      </div>
      {ip ? <><GPSAddress ip={ip} status={status} /><p>{t("gps.help")}</p></>
        : !station && <p>{t("gps.pending")}</p>}
      {station && (
        <div className="gps-connection">
          <p className="gps-destination">
            <Icon name="server" />{t("gps.server")}
            <code>{station.host}:{station.port}</code>
          </p>
          {!row?.connected && <p className="gps-retry" role="status">{t("gps.retry")}</p>}
        </div>
      )}
      {children}
    </section>
  );
}

export function GPSReadings({ status }: { status: engine.Status }) {
  const { t } = useTranslation();
  const station = status.gps;
  if (!station) return null;
  return (
    <dl className="gps-readings">
      <div><dt>{t("config.lat")}</dt><dd>{station.position.lat.toFixed(7)}°</dd></div>
      <div><dt>{t("config.lng")}</dt><dd>{station.position.lng.toFixed(7)}°</dd></div>
      <div><dt>{t("gps.altitude")}</dt><dd>{station.altitude}</dd></div>
      <div><dt>{t("gps.sent")}</dt><dd>{moduleStatus(status, "gps")?.sentCount ?? 0}</dd></div>
    </dl>
  );
}

export default function GPSStatus({ status, ip }: Props) {
  const { t } = useTranslation();
  const others = status.modules.filter((module) => module.running && module.name !== "gps");
  return (
    <GPSLocation status={status} ip={ip} showState>
      <GPSReadings status={status} />
      {others.length > 0 && <p>{t("app.running")} · {others.map(({ name }) => t("devices." + name)).join(" · ")}</p>}
    </GPSLocation>
  );
}
