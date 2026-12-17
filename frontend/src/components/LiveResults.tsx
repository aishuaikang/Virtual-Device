import { useTranslation } from "react-i18next";
import { gpsLocationIP, simulationStatus } from "../devices";
import type { engine } from "../models";
import Icon from "./Icon";
import FPVAddress from "./FPVAddress";
import GPSStatus from "./GPSStatus";
import LiveDroneList from "./LiveDroneList";
import SignalList from "./SignalList";
import type { Mode } from "../monitorModes";
import GimbalReadout from "./GimbalReadout";
import FaceStatus from "./FaceStatus";
import DHYPReadout from "./DHYPReadout";

interface Props {
  mode: Mode;
  status: engine.Status;
  disabled: boolean;
  refreshStatus: () => Promise<void>;
}

// Keep a strict boundary here so that none of the views requests flight data
// for a signal, including when both modules are shown in the same window.
export default function LiveResults({ mode, status, disabled, refreshStatus }: Props) {
  const { t } = useTranslation();
  if (mode === "orientation") return <GimbalReadout status={status} />;
  if (mode === "narrowband") return <FaceStatus status={status} />;
  if (mode === "dhyp") return <DHYPReadout status={status} disabled={disabled} refreshStatus={refreshStatus} />;
  const detection = simulationStatus(status, "detection")!;
  const analysis = simulationStatus(status, "analysis")!;
  const showFlights = mode === "analysis" || (mode === "drones" && analysis.running);
  const showSignals = mode === "detection" || (mode === "drones" && detection.running);

  if (!showFlights && !showSignals) {
    if (status.gps || status.fpvRTSPURL || status.dhyp) {
      return (
        <div className="live-results">
          {status.dhyp && <DHYPReadout status={status} disabled={disabled} refreshStatus={refreshStatus} />}
          {status.fpvRTSPURL && (
            <section className="surface fpv-summary">
              <header className="section-heading"><h2><Icon name="video" />{t("fpv.stream")}</h2></header>
              <FPVAddress url={status.fpvRTSPURL} />
              <p className="subtle-hint">{t("fpv.help")}</p>
            </section>
          )}
          {status.gps && <GPSStatus status={status} ip={gpsLocationIP(status.gps.host, status.gps.sourceIP)} />}
        </div>
      );
    }
    return (
      <section className="drone-panel drone-empty">
        <Icon name="activity" width={26} height={26} />
        <p>{status.running ? t("monitor.noSources") : t("monitor.stopped")}</p>
        {status.modules.filter((module) => module.running).map(({ name }) => (
          <p key={name}>{t("devices." + name)}</p>
        ))}
      </section>
    );
  }

  return (
    <div className={showFlights && showSignals ? "live-results overview" : "live-results"}>
      {showFlights && <LiveDroneList status={analysis} disabled={disabled} refreshStatus={refreshStatus} />}
      {showSignals && <SignalList status={detection} />}
    </div>
  );
}
