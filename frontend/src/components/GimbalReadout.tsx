import { memo, useId } from "react";
import { useTranslation } from "react-i18next";
import { angleText, gimbalReadings } from "../gimbal";
import { directionalStatus, stateLabel } from "../panelStatus";
import type { engine } from "../models";
import Icon from "./Icon";

const AngleGauge = memo(function AngleGauge({ angle }: { angle: number | null }) {
  const id = useId();
  return (
    <svg className="angle-gauge" viewBox="-220 -220 440 440" aria-hidden="true" focusable="false" fill="none">
      <defs>
        <radialGradient id={id + "-dial"}>
          <stop stopColor="#143551" />
          <stop offset="1" stopColor="#0a1b30" />
        </radialGradient>
      </defs>
      <circle r="179" fill="#091b30" stroke="#274966" />
      <circle r="173" fill={`url(#${id}-dial)`} stroke="#38617f" />
      <circle r="145" stroke="#254968" strokeWidth="6" />
      {Array.from({ length: 72 }, (_, i) => (
        <path key={i} d={i % 9 === 0 ? "M0 -172v20" : i % 3 === 0 ? "M0 -172v13" : "M0 -172v6"}
          transform={`rotate(${i * 5})`} stroke={i % 9 === 0 ? "#c5e4ff" : "#577895"}
          strokeWidth={i % 9 === 0 ? 2 : 1.25} />
      ))}
      <g textAnchor="middle" fill="#b6cce2" fontSize="17" fontWeight="600">
        <text y="-190">0°</text>
        <text x="200" y="6">90°</text>
        <text y="202">180°</text>
        <text x="-198" y="6">270°</text>
      </g>
      {angle !== null && <>
        <circle r="145" pathLength="360" strokeDasharray={`${(angle % 360 + 360) % 360} 360`}
          transform="rotate(-90)" stroke="#43d8e8" strokeWidth="6" strokeLinecap="round" />
        <g className="angle-indicator" transform={`rotate(${angle})`}>
          <circle cy="-145" r="17" fill="#36e7ff" opacity=".18" />
          <circle cy="-145" r="7" fill="#5cf3e0" stroke="#d1fffb" strokeWidth="2" />
          <path d="M0 -137L-7 -116H7Z" fill="#5cf3e0" />
        </g>
      </>}
      <text className="dial-number" y="14" textAnchor="middle" fill="#f1f7ff">{angleText(angle)}</text>
    </svg>
  );
});

export default function GimbalReadout({ status, compact = false }: { status: engine.Status; compact?: boolean }) {
  const { t } = useTranslation();
  const { horizontal, pitch } = gimbalReadings(status);
  const missing = horizontal === null && pitch === null;
  const active = directionalStatus(status);
  const badge = (
    <span className={"output-state" + (active ? " active" : "")} role="status">
      <i />{t(stateLabel(active))}
    </span>
  );
  return (
    <section className={"gimbal-readout" + (compact ? " inline" : "")} aria-label={t("monitor.orientation")}>
      {!compact && (
        <header>
          <h2><Icon name="shield" width={19} height={19} />{t("devices.directional_defense")}</h2>
          {badge}
        </header>
      )}
      <div className="gimbal-body">
        <div className="gimbal-paper"><AngleGauge angle={horizontal} /></div>
        <div className="gimbal-copy">
          {compact && <h2>{t("monitor.orientation")}{badge}</h2>}
          <dl>
            <div><dt>{t("orientation.bearing")} · H</dt><dd>{angleText(horizontal)}</dd></div>
            <div><dt>{t("orientation.pitch")} · V</dt><dd>{angleText(pitch)}</dd></div>
          </dl>
          {missing ? null
            : <p className="gimbal-reference">{t("orientation.length")} <span>3 km</span></p>}
        </div>
      </div>
    </section>
  );
}
