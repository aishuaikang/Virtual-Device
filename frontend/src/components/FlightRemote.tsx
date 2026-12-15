import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Select } from "antd";
import { useTranslation } from "react-i18next";
import { SetDroneFlight, SetDroneHeading, SetDroneReporting, SetDroneSpeed } from "../../bindings/virtual-device-ui/app";
import type { mocks } from "../models";
import { fixedRates, maxFlightSpeed } from "../flightControl";
import HeadingDial from "./HeadingDial";
import Icon from "./Icon";

interface ValueProps {
  name: "heading" | "speed";
  label: string;
  value: number;
  disabled: boolean;
  onChange: (value: number) => void;
}

// While idle, always show live values, including changes made in another window.
function FlightValue({ name, label, value, disabled, onChange }: ValueProps) {
  const [draft, setDraft] = useState<string | null>(null);
  const edited = useRef(false);
  const heading = name === "heading";
  const display = heading ? String(value) : value.toFixed(1);
  return (
    <span className="remote-value" title={label}>
      <input name={name} type="number" aria-label={label} inputMode="decimal" min={0}
        style={heading ? { width: draft === null ? `${display.length + 0.2}ch` : "5.2ch" } : undefined}
        max={heading ? 360 : maxFlightSpeed} required step={heading ? "any" : 0.1}
        value={draft ?? display} disabled={disabled}
        onFocus={(e) => {
          setDraft(display);
          e.currentTarget.select();
        }}
        onChange={(e) => {
          setDraft(e.target.value);
          edited.current = true;
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.stopPropagation();
            edited.current = false;
            e.currentTarget.blur();
          } else if (e.key === "Enter") {
            e.preventDefault();
            if (e.currentTarget.reportValidity()) e.currentTarget.blur();
          }
        }}
        onBlur={(e) => {
          if (edited.current && e.target.validity.valid && !disabled) onChange(e.target.valueAsNumber);
          edited.current = false;
          setDraft(null);
        }} />
      <span>{heading ? "°" : "m/s"}</span>
    </span>
  );
}

function FlightSpeed({ value, disabled, onChange, multiplier }: Omit<ValueProps, "name" | "label"> & { multiplier: number }) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<number | null>(null);
  const slider = useRef<HTMLInputElement>(null);
  const speed = draft ?? value;
  // React's onChange previews each input. Let the native range own pointer
  // capture (required by WebKit) and commit once on release or a keyboard step.
  useEffect(() => {
    const input = slider.current!;
    const commit = () => {
      if (!input.disabled) onChange(input.valueAsNumber);
      setDraft(null);
    };
    input.addEventListener("change", commit);
    return () => input.removeEventListener("change", commit);
  }, [onChange]);
  // A drag back to the starting value can end without a change event.
  // Wait until after the browser commits, even if released outside the track.
  const previewing = draft !== null;
  useEffect(() => {
    if (!previewing) return;
    let frame = 0;
    const release = () => { frame = requestAnimationFrame(() => setDraft(null)); };
    window.addEventListener("pointerup", release, { once: true, capture: true });
    return () => {
      window.removeEventListener("pointerup", release, true);
      cancelAnimationFrame(frame);
    };
  }, [previewing]);
  return (
    <div className="remote-speed">
      <div>
        <span>{t("drones.targetSpeed")}</span>
        <FlightValue name="speed" label={t("drones.targetSpeed")} value={speed} disabled={disabled} onChange={onChange} />
      </div>
      <input ref={slider} type="range" aria-label={t("drones.speed")} aria-valuetext={speed.toFixed(1) + " m/s"}
        min={0} max={maxFlightSpeed} step={0.1} value={speed} disabled={disabled}
        style={{ "--fill": (speed / maxFlightSpeed * 100) + "%" } as CSSProperties}
        onChange={(e) => setDraft(e.target.valueAsNumber)}
        onPointerCancel={() => setDraft(null)} />
      {multiplier > 1 && <small>{t("drones.realDistance", {
        rate: multiplier, meters: Math.round(speed * multiplier * 10) / 10,
      })}</small>}
    </div>
  );
}

interface Props {
  drone: mocks.DroneSnapshot;
  motion: Pick<mocks.DroneSnapshot, "heading" | "speed">;
  color: string;
  multiplier: number;
  disabled: boolean;
  onClose: () => void;
  refreshStatus: () => Promise<void>;
}

export default function FlightRemote({ drone, motion, color, multiplier, disabled, onClose, refreshStatus }: Props) {
  const { t } = useTranslation();
  const [error, setError] = useState<string | null>(null);
  const commands = useRef(Promise.resolve());
  const hovering = drone.manual && drone.speed === 0;
  const resumeSpeed = drone.resumeSpeed || 1;
  const heading = (Math.round((motion.heading ?? 0) * 10) / 10) % 360;
  const speed = Math.round((motion.speed ?? 0) * 10) / 10;
  const rate = drone.reportMode === "fixed" ? drone.reportHz : drone.reportMode === "speed" ? "speed" : "module";
  const mode = hovering ? "hover" : drone.manual ? "manual" : "auto";

  // Keep quick, successive actions in order, including an immediate hover
  // after a slider release. The caller keys each controller by live target ID.
  const run = (command: () => Promise<void>, message = "drones.controlError") => {
    if (disabled) return;
    commands.current = commands.current.then(async () => {
      setError(null);
      try {
        await command();
        await refreshStatus();
      } catch {
        setError(message);
      }
    });
  };
  const turn = (angle: number) => run(() => hovering
    ? SetDroneFlight(drone.id, angle, resumeSpeed, true)
    : SetDroneHeading(drone.id, angle, true));
  const setSpeed = (value: number) => run(() => SetDroneSpeed(drone.id, value));
  const chooseRate = (value: string | number) => run(() => typeof value === "number"
    ? SetDroneReporting(drone.id, "fixed", value)
    : SetDroneReporting(drone.id, value, 0), "drones.reportingError");

  return (
    <aside className="flight-remote" aria-label={t("drones.control")} style={{ "--aircraft": color } as CSSProperties}
      onKeyDown={(e) => { if (e.key === "Escape" && !e.defaultPrevented) onClose(); }}>
      <header className="remote-header">
        <Icon name="remote" width={20} height={20} />
        <h3>{t("drones.control")}</h3>
        <span className={"remote-mode " + mode} role="status">{t("drones." + mode)}</span>
        <button className="remote-close" type="button" aria-label={t("app.close")} onClick={onClose}><Icon name="close" /></button>
      </header>
      <HeadingDial value={heading} disabled={disabled} onChange={turn}>
        {(angle) => <>
          <span>{t("drones.heading")}</span>
          <FlightValue name="heading" label={t("drones.headingInput")} value={angle} disabled={disabled} onChange={turn} />
        </>}
      </HeadingDial>
      <div className="remote-actions">
        <FlightSpeed value={speed} disabled={disabled} onChange={setSpeed} multiplier={multiplier} />
        <div className="remote-buttons">
          <button className="remote-hold" type="button" disabled={disabled}
            onClick={() => setSpeed(hovering ? resumeSpeed : 0)}>
            <Icon name={hovering ? "play" : "pause"} />{t(hovering ? "drones.resume" : "drones.hover")}
          </button>
          <button type="button" className="remote-auto" disabled={disabled || !drone.manual}
            onClick={() => run(() => SetDroneHeading(drone.id, 0, false))}>
            <Icon name="route" />{t("drones.resumeAuto")}
          </button>
        </div>
        {error && <div className="inline-error" role="alert">{t(error)}</div>}
      </div>
      <div className="remote-reporting">
        <span>{t("drones.reporting")}</span>
        <Select<string | number> size="small" aria-label={t("drones.reporting")} value={rate}
          disabled={disabled} onChange={chooseRate} popupMatchSelectWidth={195}
          options={[
            { value: "module", label: t("drones.moduleRate") },
            { value: "speed", label: t("drones.speedRate") + (rate === "speed" ? " · " + drone.reportHz + " Hz" : "") },
            { label: t("drones.fixedRate"), options: fixedRates },
          ]} />
      </div>
    </aside>
  );
}
