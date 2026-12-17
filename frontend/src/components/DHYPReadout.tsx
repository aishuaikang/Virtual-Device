import { useState } from "react";
import { useTranslation } from "react-i18next";
import { SetDHYPDemo } from "../../bindings/virtual-device-ui/app";
import { demoModes, positionPlot, type DHYPSnapshot } from "../dhyp";
import type { config, engine } from "../models";
import CopyAddress from "./CopyAddress";
import ErrorMessage from "./ErrorMessage";
import Icon from "./Icon";

function PositionPlot({ data }: { data: DHYPSnapshot }) {
  const { t } = useTranslation();
  const { x, y, radius, step } = positionPlot(data);
  return (
    <div className="dhyp-plot">
      <svg viewBox="-198 -182 396 364" aria-hidden="true">
        <circle r="150" fill="#0a2136" fillOpacity=".58" />
        <g stroke="#345573" fill="none">
          {[50, 100, 150].map(r => <circle key={r} r={r} />)}
          <path d="M0 -150V150 M-150 0H150 M-106 -106L106 106 M-106 106L106 -106" strokeDasharray="3 5" />
          {Array.from({ length: 72 }, (_, i) => (
            <path key={i} transform={`rotate(${i * 5})`} d={i % 3 ? "M0 -150v4" : "M0 -150v9"}
              stroke={i % 3 ? "#42647f" : "#7c9bb7"} />
          ))}
        </g>
        <g textAnchor="middle" dominantBaseline="middle" fill="#bed3e8">
          <text y="-166">0°</text><text x="173">90°</text>
          <text y="168">180°</text><text x="-173">270°</text>
        </g>
        <g className="dhyp-scale">
          {[1, 2, 3].map(n => <text key={n} x={n * 35.36} y={n * 35.36 + 4} textAnchor="middle">
            {step * n >= 1000 ? `${step * n / 1000} km` : `${step * n} m`}
          </text>)}
        </g>
        {data.active && (
          <g fill="none" stroke="#46e6c2">
            {data.mode === "circle" && (
              <g transform={`rotate(${data.bearing}) scale(${data.counterClockwise ? -1 : 1} 1)`}>
                <circle r={radius} strokeOpacity=".72" strokeWidth="1.5" strokeDasharray="5 5" />
                <path d={`M${-radius} 0 A${radius} ${radius} 0 0 1 0 ${-radius}`} strokeWidth="3" />
                <path d={`M-15 ${-radius - 5}l8 5-8 5Z`} fill="#46e6c2" />
              </g>
            )}
            <line x2={x} y2={y} strokeWidth="2" strokeDasharray="5 4" />
          </g>
        )}
        <circle r="13" fill="#268dff" fillOpacity=".22" />
        <circle r="6" fill="#5cbaff" stroke="#cde9ff" strokeWidth="2" />
        {data.active && <g transform={`translate(${x} ${y})`}>
          <circle r="16" fill="#46e6c2" fillOpacity=".18" />
          <path d="M0 -8L8 0 0 8 -8 0Z" fill="#4ef3cc" stroke="#cefff3" strokeWidth="1.5" />
        </g>}
      </svg>
      <div className="dhyp-legend">
        <span><i />{t("dhyp.station")}</span>
        <span><i />{t("dhyp.position")}</span>
      </div>
    </div>
  );
}

function coords(p: config.GPS) {
  return `${p.lat.toFixed(6)}°, ${p.lng.toFixed(6)}°`;
}

export default function DHYPReadout({ status, disabled, refreshStatus }: {
  status: engine.Status;
  disabled: boolean;
  refreshStatus: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const d = status.dhyp;
  if (!d) return (
    <section className="drone-panel drone-empty">
      <Icon name="crosshair" width={26} height={26} />
      <p>{t("dhyp.inactive")}</p>
    </section>
  );

  const choose = async (mode: typeof demoModes[number]) => {
    setPending(true);
    setError(null);
    try {
      await SetDHYPDemo(mode);
      await refreshStatus();
    } catch (cause) {
      setError(cause);
    } finally {
      setPending(false);
    }
  };
  const description = d.mode === "circle"
    ? `${d.radius} m · ${d.cycle} s · ${t(d.counterClockwise ? "dhyp.counterClockwise" : "dhyp.clockwise")}`
    : d.mode === "linear" ? `${d.speed} m/s · ${d.heading}°` : "";
  return (
    <section className="surface dhyp-readout" aria-label={t("devices.dhyp")}>
      <header>
        <Icon name="crosshair" width={19} height={19} />
        <CopyAddress value={d.deviceID} hint={t("dhyp.copyID")} className="dhyp-id" />
        <CopyAddress value={d.sourceIP} hint={t("gps.copy", { ip: d.sourceIP })} className="compact" />
        <strong className={d.active ? "is-active" : ""} role="status">
          {d.active ? `${t(d.demo ? "dhyp.demo" : "dhyp.platform")} · ${t("dhyp." + d.mode)}` : t("dhyp.standby")}
        </strong>
      </header>
      <div className="dhyp-body">
        <PositionPlot data={d} />
        <div className="dhyp-details">
          <dl className="dhyp-measurements">
            <div><dt>{t("dhyp.offset")}</dt><dd>{d.offsetMeters.toFixed(1)} <small>m</small></dd></div>
            <div><dt>{t("orientation.bearing")}</dt><dd>{d.offsetMeters > 0.01 ? `${d.bearing.toFixed(1)}°` : "—"}</dd></div>
          </dl>
          <dl className="dhyp-positions">
            <div><dt>{t("dhyp.station")}</dt><dd>{coords(d.station)}</dd></div>
            <div><dt>{t("dhyp.position")}</dt><dd>{coords(d.position)} · {d.altitude} m</dd></div>
          </dl>
          <div className="dhyp-presets">
            <div><h3>{t("dhyp.demo")}</h3>{description && <span>{description}</span>}</div>
            <div className="dhyp-buttons" role="group" aria-label={t("dhyp.demo")}>
              {demoModes.map(mode => (
                <button type="button" key={mode} disabled={disabled || pending}
                  aria-pressed={mode === "off" ? !d.active : d.demo && mode === d.mode}
                  onClick={() => void choose(mode)}>
                  {t("dhyp." + mode)}
                </button>
              ))}
            </div>
            <p className="subtle-hint">{t("dhyp.demoHint")}</p>
            {!!error && <div className="error-banner" role="alert"><ErrorMessage error={error} messageKey="dhyp.demoError" /></div>}
          </div>
        </div>
      </div>
      <dl className="dhyp-stats">
        <div><dt>{t("dhyp.sent")}</dt><dd>{d.sentFrames}</dd></div>
        <div><dt>{t("dhyp.received")}</dt><dd>{d.commands}</dd></div>
        <div><dt>{t("runtime.lastCommand")}</dt><dd>{d.lastCommand
          ? <>{d.lastCommand} · <span className={d.lastAccepted ? "is-active" : "rejected"}>
            {t(d.lastAccepted ? "dhyp.accepted" : "dhyp.rejected")}</span></> : "—"}</dd></div>
        <div><dt>{t("dhyp.maxSpeed")}</dt><dd>{d.maxSpeed} m/s</dd></div>
        <div><dt>{t("dhyp.delay")}</dt><dd>{d.delayNS} ns</dd></div>
      </dl>
    </section>
  );
}
