import { useTranslation } from "react-i18next";
import { monitorModes, type Mode } from "../monitorModes";
import type { engine } from "../models";
import Icon from "./Icon";

const icons = {
  drones: "layers", detection: "radio", analysis: "route", dhyp: "crosshair",
  orientation: "shield", narrowband: "channels", fpv: "video",
} as const;

export default function ModeSwitch({ mode, status, onChange }: {
  mode: Mode;
  status: engine.Status | null;
  onChange: (mode: Mode) => void;
}) {
  const { t } = useTranslation();
  const modes = monitorModes(status, true);
  return (
    <nav className="home-modes" aria-label={t("monitor.title")}>
      {modes.map((id) => (
        <button key={id} type="button" aria-pressed={mode === id}
          title={t("monitor." + id)} onClick={() => onChange(id)}>
          <Icon name={icons[id]} width={17} height={17} />
          {t("monitor." + id)}
        </button>
      ))}
    </nav>
  );
}
