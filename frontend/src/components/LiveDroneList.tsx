import { useId, useMemo, useState } from "react";
import { Button, Input, Select } from "antd";
import { useTranslation } from "react-i18next";
import { SetDroneFlight, SetDroneReporting } from "../../wailsjs/go/main/App";
import type { engine, mocks } from "../../wailsjs/go/models";
import ErrorMessage from "./ErrorMessage";
import Modal from "./Modal";

const MAX_SPEED = 30;
const MAX_REPORT_HZ = 10;
const REPORT_MODES = {
  module: "drones.moduleRate",
  speed: "drones.speedRate",
  fixed: "drones.fixedRate",
} as const;
type ReportMode = keyof typeof REPORT_MODES;
const DIRECTION_PAD = [
  ["north", 0, "↑"],
  ["west", 270, "←"],
  ["hover", null, ""],
  ["east", 90, "→"],
  ["south", 180, "↓"],
] as const;

function coordinates(position: { lng: number; lat: number }) {
  return `${position.lng.toFixed(6)},${position.lat.toFixed(6)}`;
}

function headingText(heading: number | undefined) {
  return heading === undefined ? "—" : `${((Math.round(heading * 10) / 10) % 360).toFixed(1)}°`;
}

function speedText(speed: number | undefined) {
  return speed === undefined ? "—" : `${speed.toFixed(1)} m/s`;
}

function DroneFlightControl({ drone, disabled, refreshStatus }: {
  drone: mocks.DroneSnapshot;
  disabled: boolean;
  refreshStatus: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const headingID = useId();
  const speedID = useId();
  const [speed, setSpeed] = useState(() => Math.round((drone.speed || 10) * 10) / 10);
  const [heading, setHeading] = useState(() => (drone.heading ?? 0).toFixed(1));
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<{ cause: unknown } | null>(null);

  const applyFlight = async (value: number, targetSpeed: number, manual: boolean) => {
    if (pending || disabled) return;
    setPending(true);
    setError(null);
    try {
      await SetDroneFlight(drone.id, value, targetSpeed, manual);
      if (manual) setHeading(String(value % 360));
      void refreshStatus().catch(() => undefined);
    } catch (cause) {
      setError({ cause });
    } finally {
      setPending(false);
    }
  };

  return (
    <form className="drone-control" aria-label={t("drones.control")} onSubmit={(event) => {
      event.preventDefault();
      void applyFlight(Number(heading), speed, true);
    }}>
      <div className="drone-control-summary">
        <strong>{drone.model}</strong>
        <code>{drone.serial}</code>
      </div>
      <dl className="metrics">
        <div>
          <dt>{t("drones.heading")}</dt>
          <dd>{headingText(drone.heading)} · {t(drone.manual ? "drones.manual" : "drones.auto")}</dd>
        </div>
        <div>
          <dt>{t("drones.speed")}</dt>
          <dd>{speedText(drone.speed)}</dd>
        </div>
        {drone.position && (
          <div>
            <dt>{t("drones.coordinates")}</dt>
            <dd><code>{coordinates(drone.position)}</code></dd>
          </div>
        )}
      </dl>
      <label className="field" htmlFor={speedID}>
        <span className="field-label drone-speed-label">
          {t("drones.targetSpeed")}
          <strong aria-hidden="true">{speedText(speed)}</strong>
        </span>
        <input id={speedID} type="range" name="speed" min={0} max={MAX_SPEED} step={0.1}
          value={speed} aria-valuetext={speedText(speed)} disabled={pending || disabled}
          onChange={(event) => setSpeed(event.target.valueAsNumber)} />
      </label>
      <div className="drone-control-directions" role="group" aria-label={t("drones.heading")}>
        {DIRECTION_PAD.map(([direction, value, arrow]) => {
          const hovering = drone.speed === 0;
          const active = drone.manual && (value === null ? hovering : !hovering && drone.heading === value);
          return (
            <Button key={direction} type={active ? "primary" : "default"} style={{ gridArea: direction }}
              aria-pressed={active} disabled={pending || disabled}
              onClick={() => void applyFlight(value ?? drone.heading ?? 0, value === null ? 0 : speed, true)}>
              {arrow && <span aria-hidden="true">{arrow}</span>}
              {t(`drones.${direction}`)}
            </Button>
          );
        })}
      </div>
      <label className="field" htmlFor={headingID}>
        <span className="field-label">{t("drones.headingInput")}</span>
        <Input id={headingID} type="number" name="heading" inputMode="decimal" min={0} max={360} step="any" required
          value={heading} disabled={pending || disabled} onChange={(event) => setHeading(event.target.value)} />
      </label>
      {error && <div className="inline-error" role="alert"><ErrorMessage error={error.cause} messageKey="drones.controlError" /></div>}
      <div className="drone-control-actions">
        <Button disabled={pending || disabled || !drone.manual} onClick={() => void applyFlight(0, 0, false)}>
          {t("drones.resumeAuto")}
        </Button>
        <Button type="primary" htmlType="submit" disabled={pending || disabled}>{t("drones.apply")}</Button>
      </div>
    </form>
  );
}

function DroneReportingControl({ drone, disabled, refreshStatus }: {
  drone: mocks.DroneSnapshot;
  disabled: boolean;
  refreshStatus: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const modeID = useId();
  const frequencyID = useId();
  const [draftMode, setDraftMode] = useState<ReportMode | null>(null);
  const [draftFrequency, setDraftFrequency] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<{ cause: unknown } | null>(null);
  const currentMode = drone.reportMode === "speed" || drone.reportMode === "fixed" ? drone.reportMode : "module";
  const mode = draftMode ?? currentMode;
  const frequency = draftFrequency ?? String(currentMode === "fixed" ? drone.reportHz : 5);

  const applyReporting = async () => {
    if (disabled || pending) return;
    setPending(true);
    setError(null);
    try {
      await SetDroneReporting(drone.id, mode, mode === "fixed" ? Number(frequency) : 0);
      await refreshStatus().catch(() => undefined);
      setDraftMode(null);
      setDraftFrequency(null);
    } catch (cause) {
      setError({ cause });
    } finally {
      setPending(false);
    }
  };

  return (
    <form className="drone-control drone-reporting" aria-label={t("drones.reporting")} onSubmit={(event) => {
      event.preventDefault();
      void applyReporting();
    }}>
      <div className="drone-report-summary">
        <strong>{t("drones.reporting")}</strong>
        <span>{drone.reportHz ? `${drone.reportHz} Hz` : t("drones.moduleRate")}</span>
      </div>
      <div className="drone-report-fields">
        <label className="field" htmlFor={modeID}>
          <span className="field-label">{t("drones.reportingMode")}</span>
          <Select<ReportMode> id={modeID} value={mode} disabled={disabled || pending} onChange={setDraftMode}
            options={Object.entries(REPORT_MODES).map(([value, label]) => ({ value, label: t(label) }))} />
        </label>
        {mode === "fixed" && (
          <label className="field" htmlFor={frequencyID}>
            <span className="field-label">{t("drones.fixedFrequency")}</span>
            <Input id={frequencyID} type="number" name="frequency" inputMode="numeric" min={1} max={MAX_REPORT_HZ}
              step={1} required value={frequency} disabled={disabled || pending}
              onChange={(event) => setDraftFrequency(event.target.value)} />
          </label>
        )}
      </div>
      {error && <div className="inline-error" role="alert"><ErrorMessage error={error.cause} messageKey="drones.reportingError" /></div>}
      <div className="drone-control-actions">
        <Button htmlType="submit" disabled={disabled || pending}>{t("drones.applyReporting")}</Button>
      </div>
    </form>
  );
}

export default function LiveDroneList({ status, disabled, refreshStatus }: {
  status: engine.Status | null;
  disabled: boolean;
  refreshStatus: () => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const [selectedID, setSelectedID] = useState<string | null>(null);
  const timeFormat = useMemo(() => new Intl.DateTimeFormat(i18n.language, {
    hour: "2-digit", minute: "2-digit", second: "2-digit", fractionalSecondDigits: 3,
  }), [i18n.language]);
  const rows = (status?.droneGroups ?? []).flatMap((group) =>
    group.drones.map((drone) => ({ drone, module: group.module, deviceIds: group.deviceIds })),
  );
  const selected = rows.find(({ drone }) => drone.id === selectedID)?.drone;

  return (
    <section className="drone-panel">
      {rows.length === 0 ? (
        <p className="drone-empty">{t(status?.running ? "drones.empty" : "drones.startHint")}</p>
      ) : (
        <div className="drone-table-scroll" role="region" tabIndex={0} aria-labelledby="simulator-page-title">
          <table className="drone-table" aria-labelledby="simulator-page-title">
            <thead>
              <tr>
                <th scope="col">{t("config.model")}</th>
                <th scope="col">SN / ID</th>
                <th scope="col">{t("drones.signal")}</th>
                <th scope="col">{t("drones.coordinates")}</th>
                <th scope="col">{t("drones.speed")}</th>
                <th scope="col">{t("drones.heading")}</th>
                <th scope="col">{t("drones.reporting")}</th>
                <th scope="col">{t("drones.generatedAt")}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map(({ drone, module, deviceIds }) => (
                <tr key={drone.id}>
                  <th scope="row">
                    <strong>{drone.model}</strong>
                    <small>{t(module === "joint_direction" ? "joint.title" : `devices.${module}`)} · {deviceIds.join(", ")}
                      {drone.protocol && ` · ${drone.protocol}`}</small>
                  </th>
                  <td>
                    {drone.serial && <code>{drone.serial}</code>}
                    {drone.signalId && <code>ID {drone.signalId}</code>}
                    {!drone.serial && !drone.signalId && "—"}
                  </td>
                  <td>
                    <code>{drone.freq.toFixed(1)} MHz</code>
                    <code>{drone.rssi.toFixed(1)} dBm</code>
                  </td>
                  <td>{drone.position ? <code>{coordinates(drone.position)}</code> : <small>{t("drones.noPosition")}</small>}</td>
                  <td><code>{speedText(drone.speed)}</code></td>
                  <td>
                    {drone.position ? (
                      <div className="drone-heading-cell">
                        <div>
                          <code>{headingText(drone.heading)}</code>
                          {drone.manual && <small>{t("drones.manual")}</small>}
                        </div>
                        <Button size="small" disabled={disabled} onClick={() => setSelectedID(drone.id)}
                          aria-label={`${t("drones.control")} · ${drone.serial || drone.model} · ${deviceIds.join(", ")}`}>
                          {t("drones.control")}
                        </Button>
                      </div>
                    ) : "—"}
                  </td>
                  <td>{drone.position ? (
                    drone.reportHz ? <code>{drone.reportHz} Hz</code> : <small>{t("drones.moduleRate")}</small>
                  ) : "—"}</td>
                  <td>{drone.sampleAt ? (
                    <time dateTime={drone.sampleAt}>{timeFormat.format(new Date(drone.sampleAt))}</time>
                  ) : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {selectedID !== null && (
        <Modal title={t("drones.control")} onClose={() => setSelectedID(null)}>
          {selected?.position ? (
            <div key={selected.id}>
              <DroneFlightControl drone={selected} disabled={disabled} refreshStatus={refreshStatus} />
              <DroneReportingControl drone={selected} disabled={disabled} refreshStatus={refreshStatus} />
            </div>
          ) : <p className="drone-empty">{t(selected ? "drones.noPosition" : "drones.removed")}</p>}
        </Modal>
      )}
    </section>
  );
}
