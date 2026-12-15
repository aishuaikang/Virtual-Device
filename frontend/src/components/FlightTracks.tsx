import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { Button, Segmented, Select, Spin } from "antd";
import { useTranslation } from "react-i18next";
import { SetFlightSpeed } from "../../bindings/virtual-device-ui/app";
import { useFlightTracks } from "../hooks/useFlightTracks";
import {
  distanceText, miniTrack, recentTrack, svgPoints, trackColor, trackDistance, trackNumber,
  type TargetRow, type Flight, type FlightPoint,
} from "../flightTracks";
import Icon from "./Icon";
import FlightRemote from "./FlightRemote";

const FlightMap = lazy(() => import("./FlightMap"));
const rates = [1, 2, 5, 10].map((value) => ({ value, label: value + "×" }));

function Preview({ points, color }: { points: FlightPoint[]; color: string }) {
  const path = miniTrack(points);
  const last = path.at(-1);
  if (!last) return null;
  return (
    <svg viewBox="0 0 62 38" className="flight-mini" aria-hidden="true">
      <polyline points={svgPoints(path)} fill="none" stroke={color} strokeWidth="1.6" strokeLinejoin="round" />
      <circle cx={path[0].x} cy={path[0].y} r="2.3" fill="#0e1c2c" stroke={color} strokeWidth="1.4" />
      <circle cx={last.x} cy={last.y} r="3.7" fill={color} stroke="#0e1c2c" strokeWidth="1.3" />
    </svg>
  );
}

interface Props {
  rows: TargetRow[];
  focus: string | null;
  remote: boolean;
  onFocus: (id: string | null) => void;
  onControl: (id: string) => void;
  disabled: boolean;
  speed: number;
  refreshStatus: () => Promise<void>;
}

export default function FlightTracks({ rows, focus, remote, onFocus, onControl, disabled, speed, refreshStatus }: Props) {
  const { t } = useTranslation();
  const [seconds, setSeconds] = useState(30);
  const [pendingSpeed, setPendingSpeed] = useState<number | null>(null);
  const [speedError, setSpeedError] = useState(false);
  const [hover, setHover] = useState<string | null>(null);
  const list = useRef<HTMLDivElement>(null);
  const restoreControlFocus = useRef(false);
  const ids = rows.map(({ drone }) => drone.id);
  const { history, loading, error } = useFlightTracks(ids, speed);
  const flights: Flight[] = rows.map(({ drone }, index) => ({
    id: drone.id,
    label: drone.model,
    number: trackNumber(index),
    color: trackColor(index),
    manualHeading: drone.manual ? drone.heading ?? undefined : undefined,
    points: recentTrack(history[drone.id] ?? [], seconds),
  }));
  const positioned = flights.filter(({ points }) => points.length);
  const index = focus ? ids.indexOf(focus) : -1;
  const target = flights[index];
  const selected = target?.points.length ? target : undefined;
  const current = selected?.points.at(-1);
  const controlled = rows[index]?.drone;
  const motion = !controlled?.manual && current ? current : controlled;
  const active = remote && controlled?.position ? target : undefined;
  const select = (id: string) => onFocus(focus === id ? null : id);

  const changeSpeed = async (value: number) => {
    if (pendingSpeed !== null || disabled) return;
    setPendingSpeed(value);
    setSpeedError(false);
    try {
      await SetFlightSpeed(value);
      await refreshStatus();
    } catch {
      setSpeedError(true);
    } finally {
      setPendingSpeed(null);
    }
  };

  useEffect(() => {
    const parent = list.current;
    if (!focus || !parent) return;
    const active = parent.querySelector<HTMLElement>('[aria-pressed="true"]');
    if (restoreControlFocus.current) {
      restoreControlFocus.current = false;
      active?.parentElement?.querySelector<HTMLButtonElement>(".remote-launch")?.focus({ preventScroll: true });
    }
    if (active && (active.offsetTop < parent.scrollTop ||
        active.offsetTop + active.offsetHeight > parent.scrollTop + parent.clientHeight)) {
      parent.scrollTop = active.offsetTop - (parent.clientHeight - active.offsetHeight) / 2;
    }
  }, [focus, remote]);

  return (
    <section className={active ? "flight-board controlling" : "flight-board"} aria-label={t("tracks.title")}>
      <header className="flight-header">
        <h2>
          <Icon name="route" width={18} height={18} />
          {active ? (
            <Select className="remote-target" size="small" aria-label={t("drones.chooseTarget")}
              value={active.id} onChange={onControl} popupMatchSelectWidth={260}
              options={flights.map((flight, i) => ({
                value: flight.id,
                disabled: !rows[i].drone.position,
                label: <span className="remote-option">
                  <span className="flight-number" style={{ background: flight.color }}>{flight.number}</span>
                  <span className="flight-heading">{flight.label}</span>
                </span>,
              }))} />
          ) : selected ? <>
            <span className="flight-number" style={{ background: selected.color }}>{selected.number}</span>
            <span className="flight-heading" title={selected.label}>{selected.label}</span>
          </> : <>{t("tracks.title")}<span className="count">{rows.length}</span></>}
        </h2>
        {(selected || active) && <Button type="link" size="small" onClick={() => onFocus(null)}>{t("tracks.all")}</Button>}
        <div className="flight-options">
          <div className="flight-rate" title={t("monitor.rateHelp")}>
            <span>{t("monitor.rate")}</span>
            <Segmented<number> size="small" value={pendingSpeed ?? speed} onChange={changeSpeed}
              aria-label={t("monitor.rate")} disabled={pendingSpeed !== null || disabled} options={rates} />
          </div>
          <Select<number> size="small" variant="borderless" aria-label={t("tracks.range")}
            value={seconds} onChange={setSeconds} popupMatchSelectWidth={false}
            options={[30, 60, 300].map((value) => ({
              value, label: value < 60 ? t("monitor.seconds", { seconds: value }) : t("tracks.minutes", { minutes: value / 60 }),
            }))} />
        </div>
      </header>
      <div className="flight-body">
        <Suspense fallback={<div className="flight-pending"><Spin size="small" /></div>}>
          {positioned.length ? (
            <FlightMap flights={selected ? [selected] : positioned} seconds={seconds}
              hover={selected ? null : hover} onSelect={select} />
          ) : (
            <div className="flight-pending" role="status">
              {loading ? <Spin size="small" /> : t(error ? "tracks.error" : "tracks.none")}
            </div>
          )}
        </Suspense>
        {active && controlled ? (
          <FlightRemote key={controlled.id} drone={controlled} motion={motion ?? controlled}
            color={active.color} multiplier={speed} disabled={disabled} refreshStatus={refreshStatus}
            onClose={() => {
              restoreControlFocus.current = true;
              onFocus(controlled.id);
            }} />
        ) : <div className="flight-list" ref={list} aria-label={t("drones.title")}>
          {rows.map(({ drone, deviceIds }, index) => {
            const { number, color, points, label } = flights[index];
            const detail = drone.serial || drone.signalId || drone.protocol;
            const title = [label, detail, deviceIds.join(", ")].filter(Boolean).join(" · ");
            const mode = drone.manual ? (drone.speed === 0 ? "hover" : "manual") : "auto";
            const controlTitle = t("drones.control") + " · " + t("drones." + mode);
            return (
              <div className="flight-row" key={drone.id}>
                <button type="button" disabled={!points.length}
                  onClick={() => select(drone.id)} aria-label={t("tracks.focus", { name: number + " " + label })} title={title}
                  onMouseEnter={() => setHover(drone.id)} onMouseLeave={() => setHover(null)}
                  onFocus={() => setHover(drone.id)} onBlur={() => setHover(null)}
                  className="flight-item" aria-pressed={drone.id === selected?.id}>
                  <span className="flight-number" style={{ background: points.length ? color : undefined }}>{number}</span>
                  <span className="flight-title">
                    <strong>{label}</strong>
                    <small>{detail}</small>
                  </span>
                  {points.length ? <Preview color={color} points={points} /> : <small>{t("drones.noPosition")}</small>}
                </button>
                {drone.position && (
                  <button className="remote-launch" type="button" disabled={disabled} data-mode={mode}
                    aria-label={`${controlTitle} · ${number} ${label}`} title={controlTitle}
                    onClick={() => { setHover(null); onControl(drone.id); }}>
                    <Icon name="remote" width={19} height={19} />
                  </button>
                )}
              </div>
            );
          })}
        </div>}
      </div>
      <footer className="flight-caption">
        {speedError || (error && positioned.length > 0) ? (
          <span className="inline-error" role="alert">{t(speedError ? "monitor.rateError" : "tracks.error")}</span>
        ) : remote && !controlled ? (
          <span role="status">{t("drones.removed")}</span>
        ) : selected && current ? (
          <>
            <strong>{distanceText(trackDistance(selected.points))}</strong>
            <span>{(motion?.speed ?? current.speed).toFixed(1)} m/s</span>
            <span>{Math.round(motion?.heading ?? current.heading) % 360}°</span>
            <code>{current.lng.toFixed(6)}, {current.lat.toFixed(6)}</code>
            {active ? <code className="remote-serial">{controlled?.serial}</code> :
              controlled?.position && <Button size="small" disabled={disabled}
              onClick={() => onControl(selected.id)}>{t("drones.control")}</Button>}
          </>
        ) : (
          <>
            <span className="flight-key"><i />{t("tracks.start")}</span>
            <span className="flight-key"><svg width="13" height="13" viewBox="0 0 16 16" aria-hidden="true">
              <path d="M14 2 10 15 7 9 1 6Z" fill="currentColor" />
            </svg>{t("tracks.now")}</span>
            <span className="flight-hint">{t("tracks.hint")}</span>
          </>
        )}
      </footer>
    </section>
  );
}
