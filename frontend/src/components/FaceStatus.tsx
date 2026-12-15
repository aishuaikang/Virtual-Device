import { useTranslation } from "react-i18next";
import type { engine } from "../models";
import { faceRows, stateLabel } from "../panelStatus";
import Icon from "./Icon";

export default function FaceStatus({ status, compact = false }: { status: engine.Status; compact?: boolean }) {
  const { t } = useTranslation();
  const faces = faceRows(status);
  const count = faces.filter(({ active }) => active).length;
  const empty = faces.every(({ active }) => active === null);
  return (
    <section className={"face-status" + (compact ? " inline" : "")} aria-label={t("devices.directional_narrowband_defense")}>
      <header>
        <h2><Icon name="channels" width={19} height={19} />
          {t(compact ? "orientation.faces" : "devices.directional_narrowband_defense")}
        </h2>
        <span className={"output-state" + (count ? " active" : "")} role="status">
          <i />{empty ? t("orientation.empty") : t("orientation.openCount", { count })}
        </span>
      </header>
      <ol className="face-strip">
        {faces.map(({ number, active }) => (
          <li key={number} className={active === null ? "unknown" : active ? "active" : "inactive"}>
            <div className="face-tile" aria-hidden="true">
              <i />
              <strong>{String(number).padStart(2, "0")}</strong>
              <span />
            </div>
            <b>{t("runtime.face", { number })}</b>
            <span className="face-state">{active === null ? "—" : t(stateLabel(active))}</span>
          </li>
        ))}
      </ol>
    </section>
  );
}
