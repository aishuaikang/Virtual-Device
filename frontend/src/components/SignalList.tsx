import { useTranslation } from "react-i18next";
import type { engine } from "../models";
import Icon from "./Icon";

function strength(rssi: number) {
  return Math.max(0, Math.min(100, (rssi + 120) / 1.2)) + "%";
}

export default function SignalList({ status }: { status: engine.Status }) {
  const { t } = useTranslation();
  const groups = status.droneGroups ?? [];
  const columns = ["tracks.signalType", "monitor.frequency", "monitor.strength", "signalEditor.width"];

  return (
    <section className="drone-panel signals-panel" aria-label={t("monitor.detection")}>
      <header className="signals-heading">
        <Icon name="radio" width={18} height={18} />
        <h2>{t("monitor.detection")}</h2>
        <span className="count">{status.droneCount}</span>
      </header>
      {!groups.length && (
        <p className="drone-empty">{t(status.running ? "monitor.noSignals" : "monitor.signalsOff")}</p>
      )}
      {groups.map(({ deviceIds, drones, module }, index) => (
        <table key={`${module}-${index}-${deviceIds.join(",")}`} className="signals-table">
          {groups.length > 1 && <caption>{t("config.detectionDevice")} {index + 1} · {deviceIds.join(", ")}</caption>}
          <thead>
            <tr>{columns.map((key) => <th key={key} scope="col">{t(key)}</th>)}</tr>
          </thead>
          <tbody>
            {drones.map((signal) => (
              <tr key={signal.id}>
                <th scope="row">{signal.model}</th>
                <td><span>{Number(signal.freq.toFixed(2))} <small>MHz</small></span></td>
                <td>
                  <div className="signal-strength">
                    <span className="strength-bar" aria-hidden="true"><i style={{ width: strength(signal.rssi) }} /></span>
                    <span>{Number(signal.rssi.toFixed(1))} <small>dBm</small></span>
                  </div>
                </td>
                <td>{signal.bandwidthMHz ? <span>{signal.bandwidthMHz} <small>MHz</small></span> : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ))}
    </section>
  );
}
