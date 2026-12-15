import { useEffect, useId, useRef, useState, type PointerEvent } from "react";
import { useTranslation } from "react-i18next";
import { dialHeading, turnWithKey } from "../flightControl";

const ticks = Array.from({ length: 72 }, (_, i) => (
  <line key={i} x1="100" y1="7" x2="100" y2={i % 9 === 0 ? 17 : i % 3 === 0 ? 14 : 11}
    transform={`rotate(${i * 5} 100 100)`} stroke={i % 9 === 0 ? "currentColor" : "#506989"}
    strokeWidth={i % 9 === 0 ? 2 : 1} />
));
const cardinals = [
  ["north", 100, 33], ["east", 172, 105], ["south", 100, 177], ["west", 28, 105],
] as const;

interface Props {
  value: number;
  disabled: boolean;
  onChange: (angle: number) => void;
  children: (angle: number) => React.ReactNode;
}

export default function HeadingDial({ value, disabled, onChange, children }: Props) {
  const { t, i18n } = useTranslation();
  const hint = useId();
  const ring = useRef<HTMLDivElement>(null);
  useEffect(() => { ring.current?.focus({ preventScroll: true }); }, []);
  const pointer = useRef<number | null>(null);
  const [preview, setPreview] = useState<number | null>(null);
  const heading = preview ?? value;
  const angleAt = (event: PointerEvent<HTMLDivElement>) => {
    const box = event.currentTarget.getBoundingClientRect();
    return dialHeading(event.clientX - box.left - box.width / 2,
      event.clientY - box.top - box.height / 2, box.width / 2);
  };
  const cancel = () => {
    pointer.current = null;
    setPreview(null);
  };

  return (
    <div className="remote-steering">
      <div className="remote-dial">
        <div className="remote-ring" ref={ring} role="slider" tabIndex={disabled ? -1 : 0}
          aria-label={t("drones.heading")} aria-describedby={hint}
          aria-valuemin={0} aria-valuemax={360} aria-valuenow={heading}
          aria-valuetext={`${heading}°`} aria-disabled={disabled}
          onPointerDown={(event) => {
            if (disabled || !event.isPrimary || event.button !== 0) return;
            const angle = angleAt(event);
            if (angle === null) return;
            pointer.current = event.pointerId;
            event.currentTarget.setPointerCapture(event.pointerId);
            setPreview(angle);
          }}
          onPointerMove={(event) => {
            if (event.pointerId === pointer.current) setPreview(angleAt(event));
          }}
          onPointerUp={(event) => {
            if (event.pointerId !== pointer.current) return;
            const angle = angleAt(event);
            cancel();
            if (!disabled && angle !== null) onChange(angle);
          }}
          onLostPointerCapture={cancel} onPointerCancel={cancel}
          onKeyDown={(event) => {
            if (disabled) return;
            if (event.key === "Escape" && pointer.current !== null) {
              event.stopPropagation();
              cancel();
              return;
            }
            const angle = turnWithKey(heading, event.key, event.shiftKey);
            if (angle === null || pointer.current !== null) return;
            event.preventDefault();
            onChange(angle);
          }}>
          <svg viewBox="0 0 200 200" aria-hidden="true">
            <circle cx="100" cy="100" r="98" fill="#0a182b" stroke="#304966" />
            <circle cx="100" cy="100" r="62" fill="none" stroke="#233b57" />
            <circle cx="100" cy="100" r="46" fill="#0d2037" stroke="#2c455e" />
            {ticks}
            <g transform={`rotate(${heading} 100 100)`}>
              <path d="M65 10a97 97 0 0 1 70 0" stroke="currentColor" fill="none" strokeWidth="3" strokeLinecap="round"/>
              <path d="M72 8Q100 0 128 8L113 55Q100 51 87 55Z" fill="currentColor" opacity=".14" />
              <path d="M100 34 109 55 100 51 91 55Z" fill="currentColor" stroke="currentColor" strokeLinejoin="round" />
            </g>
            {cardinals.map(([key, x, y]) => (
              <text key={key} x={x} y={y} textAnchor="middle">
                {t(`drones.${key}`).slice(0, 1).toLocaleUpperCase(i18n.language)}
              </text>
            ))}
          </svg>
        </div>
        <div className="remote-centre">{children(heading)}</div>
      </div>
      <span className="remote-hint" id={hint}>{t("drones.turnHint")}</span>
    </div>
  );
}
