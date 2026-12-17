import { Button, Switch } from "antd";
import { useTranslation } from "react-i18next";
import { moduleStatus, toggleDevice } from "../devices";
import { canSwitchFPVPreset, fpvStreamURLs } from "../fpvVideo";
import { useAddresses } from "../hooks/useAddresses";
import type { useSimulator } from "../hooks/useSimulator";
import { config, type engine } from "../models";
import ConfigEditor from "./ConfigEditor";
import AddressField from "./AddressField";
import { Toggle } from "./ConfigFields";
import { PortField } from "./ConfigSection";
import FPVAddress from "./FPVAddress";
import FPVVideoPicker from "./FPVVideoPicker";
import DeviceTelemetry from "./DeviceTelemetry";
import FPVVideoCredits from "./FPVVideoCredits";
import Icon from "./Icon";

export default function FPVHome({ cfg, status, simulator, busy }: {
  cfg: config.Config;
  status: engine.Status;
  simulator: ReturnType<typeof useSimulator>;
  busy: boolean;
}) {
  const { t } = useTranslation();
  const { action, applyConfig } = simulator;
  const { fpv } = cfg;
  const { enabled } = fpv;
  const addresses = useAddresses(cfg, "fpv");
  const allInterfaces = fpv.rtsp_host.trim() === "0.0.0.0";
  const patch = (value: Partial<config.BaseConfig>) =>
    applyConfig(new config.Config({ ...cfg, fpv: { ...fpv, ...value } }));
  const running = !!moduleStatus(status, "fpv")?.running;
  const locked = running || !!action || busy;
  const live = running && !action && !busy;
  const label = action ? t("app." + action) : t(running ? "fpv.stop" : "fpv.start");
  const state = running ? "state-connected" : enabled ? "state-stopped" : "state-disabled";
  const platform = (
    <ConfigEditor device="fpv" cfg={cfg} addresses={addresses} status={status} onChange={applyConfig}
      disabled={locked} live={live} timingLocked={running || !!moduleStatus(status, "omnidirectional_defense")?.running} />
  );

  return (
    <div className="home-live module-workspace fpv-home">
      <header className="home-status">
        <h1 id="simulator-page-title" className="module-title">{t("monitor.fpv")}</h1>
        <span role="status" className={"device-state " + state}>
          <i className={"state-dot " + state} />
          {t(running ? "app.running" : enabled ? "app.stopped" : "states.disabled")}
        </span>
        <div className="page-actions">
          {!running && <label className="module-enabled">
            {t("workspace.enabled")}
            <Switch checked={enabled} aria-label={t("config.enableModule", { name: t("devices.fpv") })}
              disabled={locked} onChange={(value) => applyConfig(toggleDevice(cfg, "fpv", value))} />
          </label>}
          <Button type={running ? "default" : "primary"} danger={running} className={running ? "home-stop" : ""}
            disabled={busy || !!action || (!enabled && !running)} loading={!!action} aria-busy={!!action} aria-label={label}
            onClick={() => void simulator.run(!running, "fpv")}>
            {!action && <Icon name={running ? "stop" : "play"} width={17} height={17} fill="currentColor" />}
            {label}
          </Button>
        </div>
      </header>
      <div className="panel-stack">
        {!running && platform}
        {running && (
          <p className="read-only"><Icon name="info" />
            {t(canSwitchFPVPreset(cfg.fpv, status, live) ? "fpv.runtimeEditable" : "fpv.readOnly")}
          </p>
        )}
        <div className="fpv-layout">
          <section className="surface fpv-gallery">
            <FPVVideoPicker source={fpv} disabled={locked || !enabled || !fpv.rtsp_enabled}
              live={canSwitchFPVPreset(fpv, status, live)} onChange={patch} />
          </section>
          <section className="surface fpv-stream">
            <header className="section-heading">
              <h2><Icon name="network" />{t("fpv.stream")}</h2>
              <Toggle label={t("fpv.stream")} checked={fpv.rtsp_enabled} disabled={locked}
                onChange={rtsp_enabled => patch({ rtsp_enabled })} />
            </header>
            {status.fpvRTSPURL ? (
              <>
                <div className="fpv-stream-links">
                  {fpvStreamURLs(status.fpvRTSPURL, fpv.rtsp_host, addresses.interfaces)
                    .map(url => <FPVAddress key={url} url={url} />)}
                </div>
                <p className="subtle-hint">{t(allInterfaces ? "fpv.allInterfaces" : "fpv.help")}</p>
              </>
            ) : (
              <>
                <div className="form-grid fpv-endpoint">
                  <AddressField label={t("fpv.host")} value={fpv.rtsp_host} addresses={addresses.listen}
                    disabled={locked || !fpv.rtsp_enabled} onChange={rtsp_host => patch({ rtsp_host })} />
                  <PortField label={t("fpv.port")} value={fpv.rtsp_port} disabled={locked || !fpv.rtsp_enabled}
                    onChange={rtsp_port => patch({ rtsp_port })} />
                </div>
                <p className="subtle-hint">{t(allInterfaces ? "fpv.allInterfaces" : "fpv.local")}</p>
              </>
            )}
          </section>
        </div>
        {running && (
          <details className="fpv-disclosure">
            <summary><Icon name="chevron" />{t("fpv.platform")}</summary>
            <div className="panel-stack">{platform}</div>
          </details>
        )}
        {running && (
          <details className="fpv-disclosure">
            <summary><Icon name="chevron" />{t("runtime.title")}</summary>
            <DeviceTelemetry device="fpv" status={status} />
          </details>
        )}
        <FPVVideoCredits />
      </div>
    </div>
  );
}
