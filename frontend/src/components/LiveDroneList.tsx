import { useMemo, useRef, useState } from "react";
import { Button } from "antd";
import { useTranslation } from "react-i18next";
import { SetDroneProtocol } from "../../bindings/virtual-device-ui/app";
import type { engine, mocks } from "../models";
import Icon from "./Icon";
import FlightTracks from "./FlightTracks";
import { trackColor, trackNumber } from "../flightTracks";

function coordinates(position: { lng: number; lat: number }) {
  return `${position.lng.toFixed(6)},${position.lat.toFixed(6)}`;
}

function headingText(heading: number | undefined | null) {
  return heading == null ? "—" : `${((Math.round(heading * 10) / 10) % 360).toFixed(1)}°`;
}

function speedText(speed: number | undefined | null) {
  return speed == null ? "—" : `${speed.toFixed(1)} m/s`;
}

function DroneProtocol({ drone, number, disabled, refreshStatus }: {
  drone: mocks.DroneSnapshot;
  number: string;
  disabled: boolean;
  refreshStatus: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);

  const change = async (protocol: "DID" | "RID") => {
    if (disabled || pending || drone.protocol === protocol) return;
    setPending(true);
    setFailed(false);
    try {
      await SetDroneProtocol(drone.id, protocol);
      await refreshStatus();
    } catch {
      setFailed(true);
    } finally {
      setPending(false);
    }
  };

  return (
    <>
      <div className="drone-protocol" role="group" aria-busy={pending}
        aria-label={`${t("config.type")} · ${number} ${drone.model}`}>
        {(["DID", "RID"] as const).map((protocol) => (
          <button key={protocol} type="button" aria-pressed={drone.protocol === protocol}
            title={`${t("config.type")} · ${protocol}`} disabled={disabled} aria-disabled={disabled || pending}
            onClick={() => void change(protocol)}>{protocol}</button>
        ))}
      </div>
      {failed && <span role="alert" className="protocol-error">{t("drones.protocolError")}</span>}
    </>
  );
}

export default function LiveDroneList({ status, disabled, refreshStatus }: {
  status: engine.Status;
  disabled: boolean;
  refreshStatus: () => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const [selection, setSelection] = useState<{ id: string; remote: boolean } | null>(null);
  const panel = useRef<HTMLElement>(null);
  const timeFormat = useMemo(() => new Intl.DateTimeFormat(i18n.language, {
    hour: "2-digit", minute: "2-digit", second: "2-digit", fractionalSecondDigits: 3,
  }), [i18n.language]);
  const rows = (status.droneGroups ?? []).flatMap((group) =>
    group.drones.map((drone) => ({ drone, deviceIds: group.deviceIds })),
  );
  const focusedID = selection?.id ?? null;
  const focus = (id: string | null) => setSelection(id ? { id, remote: false } : null);
  const showTrack = (id: string, remote: boolean) => {
    setSelection({ id, remote });
    panel.current?.scrollIntoView({ block: "start" });
  };
  const columns = {
    model: `${t("tracks.droneModel")} · ${t("config.type")}`,
    serial: "SN / ID",
    signal: t("drones.signal"),
    position: t("tracks.reportPosition"),
    speed: t("drones.speed"),
    heading: t("drones.heading"),
    rate: t("drones.reporting"),
    time: t("drones.generatedAt"),
  };

  return (
    <section className="drone-panel" ref={panel}>
      {rows.length === 0 ? (
        <div className="drone-empty">
          <Icon name="activity" width={26} height={26} />
          <p>{t(status.running ? "drones.empty" : "monitor.flightsOff")}</p>
        </div>
      ) : (
        <>
          <FlightTracks rows={rows} speed={status.flightSpeed} refreshStatus={refreshStatus}
            focus={focusedID} remote={selection?.remote ?? false} onFocus={focus}
            onControl={(id) => showTrack(id, true)} disabled={disabled} />
          <details className="flight-details">
            <summary><Icon name="chevron" />{t("tracks.details")}<span className="count">{rows.length}</span></summary>
            <div className="drone-table-scroll">
              <table className="drone-table" aria-label={t("tracks.details")}>
                <thead>
                  <tr>
                    {Object.entries(columns).map(([field, label]) => (
                      <th key={field} scope="col" className={`drone-col-${field}`}>{label}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {rows.map(({ drone, deviceIds }, index) => (
                    <tr key={drone.id} className={drone.id === focusedID ? "selected-target" : undefined}>
                      <th scope="row">
                        <div className="drone-identity">
                          <button type="button" className="flight-number" style={{ background: trackColor(index) }}
                              aria-label={t("tracks.focus", { name: drone.serial || drone.model })}
                              onClick={() => showTrack(drone.id, false)}>{trackNumber(index)}</button>
                          <div className="drone-description">
                            <strong title={drone.model}>{drone.model}</strong>
                            <div className="drone-origin">
                              <small title={deviceIds.join(", ")}>{t("devices.analysis")} · {deviceIds.join(", ")}</small>
                              <DroneProtocol drone={drone} number={trackNumber(index)} disabled={disabled}
                                refreshStatus={refreshStatus} />
                            </div>
                          </div>
                        </div>
                      </th>
                      <td data-label={columns.serial}>
                        {drone.serial && <code>{drone.serial}</code>}
                        {drone.signalId && <code>ID {drone.signalId}</code>}
                        {!drone.serial && !drone.signalId && "—"}
                      </td>
                      <td data-label={columns.signal}>
                        <code>{drone.freq.toFixed(1)} MHz</code>
                        <code>{drone.rssi.toFixed(1)} dBm</code>
                      </td>
                      <td data-label={columns.position}>{drone.position ? <code>{coordinates(drone.position)}</code> : <small>{t("drones.noPosition")}</small>}</td>
                      <td data-label={columns.speed}><code>{speedText(drone.speed)}</code></td>
                      <td data-label={columns.heading}>
                        {drone.position ? (
                          <div className="drone-heading-cell">
                            <div>
                              <code>{headingText(drone.heading)}</code>
                              {drone.manual && <small>{t(drone.speed === 0 ? "drones.hover" : "drones.manual")}</small>}
                            </div>
                            <Button size="small" disabled={disabled} onClick={() => showTrack(drone.id, true)}
                              aria-label={`${t("drones.control")} · ${drone.serial || drone.model} · ${deviceIds.join(", ")}`}>
                              {t("drones.control")}
                            </Button>
                          </div>
                        ) : "—"}
                      </td>
                      <td data-label={columns.rate}>{drone.position ? (
                        drone.reportHz ? <code>{drone.reportHz} Hz</code> : <small>{t("drones.moduleRate")}</small>
                      ) : "—"}</td>
                      <td data-label={columns.time}>{drone.sampleAt ? (
                        <time dateTime={drone.sampleAt}>{timeFormat.format(new Date(drone.sampleAt))}</time>
                      ) : "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </details>
        </>
      )}
    </section>
  );
}
