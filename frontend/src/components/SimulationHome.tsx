import { lazy, Suspense, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button, Spin, Switch } from "antd";
import { OpenTracksWindow } from "../../bindings/virtual-device-ui/app";
import {
  deviceEnabled, deviceState, gpsDefaults, gpsLocationIP, hasEnabledDetector, simulationPlan, toggleDevice, withStation,
  type PageId, type Panel,
} from "../devices";
import { issueDestination, pageContent, pageLabel } from "../homeNavigation";
import type { useSimulator } from "../hooks/useSimulator";
import type { config, engine } from "../models";
import { compactFPVURL } from "../monitorModes";
import BatchDialog from "./BatchDialog";
import ErrorMessage from "./ErrorMessage";
import FlightIllustration from "./FlightIllustration";
import FPVAddress from "./FPVAddress";
import { GPSAddress } from "./GPSStatus";
import HomeNavigation from "./HomeNavigation";
import HomeToolbar from "./HomeToolbar";
import Icon from "./Icon";
import LiveResults from "./LiveResults";
import type { SceneState } from "./SceneSelector";

const FPVHome = lazy(() => import("./FPVHome"));
const MapPicker = lazy(() => import("./MapPicker"));
const ModuleEditor = lazy(() => import("./ModuleEditor"));

interface Props {
  cfg: config.Config;
  status: engine.Status;
  simulator: ReturnType<typeof useSimulator>;
  scene: SceneState;
  onSceneChange: (next: SceneState) => void;
}

export default function SimulationHome({ cfg, status, simulator, scene, onSceneChange }: Props) {
  const { t } = useTranslation();
  const { action, issue, refreshStatus, applyConfig } = simulator;
  const [sceneBusy, setSceneBusy] = useState(false);
  const [dialog, setDialog] = useState<"batch" | "station" | null>(null);
  const [selection, select] = useState<{ page: PageId; panel?: Panel }>({ page: "drones" });
  const { page } = selection;
  const { running } = status;
  const locked = !!action || sceneBusy;
  const plan = simulationPlan(cfg);
  const idle = !running && page === "drones";
  const { mode, panel, panels, running: moduleRunning } = pageContent(page, cfg, status, selection.panel);
  const title = t(pageLabel(page));
  const state = page === "drones" ? null : deviceState(cfg, page, status);
  const fpvURL = mode && compactFPVURL(status, mode);
  const destination = issue && issueDestination(issue.cause, cfg);
  const openIssue = () => {
    if (destination?.page === "station") setDialog("station");
    else if (destination) select(destination);
  };
  // Navigate once per failed start. Polling and manual page changes must
  // leave the user free to inspect other devices while the banner remains.
  useLayoutEffect(() => {
    if (issue?.messageKey === "errors.start" || issue?.messageKey === "fpv.startFailed") openIssue();
  }, [issue]);

  const main = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    if (main.current) main.current.scrollTop = 0;
  }, [page, panel, moduleRunning, simulator.sceneRevision, issue]);

  const navigate = (next: PageId, tab?: Panel) => {
    if (locked) return;
    // Resolve the default once so editing devices does not switch the open panel.
    select({ page: next, panel: pageContent(next, cfg, status, tab).panel });
  };
  const choose = !running && !plan.enabled.length;
  const label = action ? t("app." + action)
    : choose ? t("home.choose") : running ? t("home.stop") : t("home.start");
  const toggle = (
    <Button type={running ? "default" : "primary"} danger={running} disabled={locked} loading={!!action}
      className={"home-run " + (running ? "home-stop" : "home-start")} aria-label={label} aria-busy={!!action}
      title={!running && !choose ? t("workspace.batchHint") : label}
      onClick={async () => {
        if (choose) return setDialog("batch");
        // Keep the current module in view when it joins the run.
        if (await simulator.run(!running) && !running) {
          select({ page: page !== "drones" && !deviceEnabled(cfg, page) ? "drones" : page });
        }
      }}>
      {!action && <Icon name={choose ? "channels" : running ? "stop" : "play"} width={idle ? 21 : 17}
        height={idle ? 21 : 17} fill={choose ? "none" : "currentColor"} />}
      {label}
    </Button>
  );
  const panelLabels = {
    live: page === "detection" ? "monitor.detection" : page === "analysis" ? "monitor.analysis" : "monitor.title",
    targets: page === "detection" ? "monitor.signalSettings" : "config.targetsAndPosition",
    settings: "config.deviceConfig",
  };
  const shortcut = (next: PageId, text: string, tab?: Panel) => (
    <button key={next + (tab ?? "")} type="button" disabled={locked}
      title={t(tab ? panelLabels[tab] : pageLabel(next))} onClick={() => navigate(next, tab)}>
      {text}<Icon name="chevron" width={12} height={12} />
    </button>
  );

  return (
    <div className="home main-window">
      <HomeToolbar cfg={cfg} status={status} scene={scene} onSceneChange={onSceneChange}
        simulator={simulator} locked={locked} onBusy={setSceneBusy}
        enabledCount={plan.enabled.length} onBatch={() => setDialog("batch")} onStation={() => setDialog("station")} />
      <HomeNavigation cfg={cfg} status={status} page={page} disabled={locked} onSelect={navigate} />
      <main ref={main} className={"home-main " + (idle ? "idle" : "live")} data-view={page}>
        {idle && <div className="home-floor" aria-hidden="true" />}
        {issue && (
          <div className="error-banner" role="alert">
            <ErrorMessage error={issue.cause} messageKey={issue.messageKey} />
            {destination && (destination.page !== page || (page !== "fpv" && destination.panel !== panel)) && (
              <Button type="text" disabled={locked} onClick={openIssue}>
                {t(destination.page === "station" ? "gps.position" : pageLabel(destination.page))}
              </Button>
            )}
            <Button type="text" className="icon-button" onClick={simulator.dismissIssue} aria-label={t("app.close")}>
              <Icon name="close" />
            </Button>
          </div>
        )}
        <Suspense fallback={<div className="loading" role="status"><Spin size="small" />{t("app.loading")}</div>}>
          {page === "fpv" ? (
            <FPVHome key={simulator.sceneRevision} cfg={cfg} status={status} simulator={simulator} busy={sceneBusy} />
          ) : idle ? (
            <div className="home-ready">
              <h1 id="simulator-page-title" className="sr-only">{t("app.title")}</h1>
              <FlightIllustration />
              {toggle}
              <div className="home-summary">
                {choose ? t("config.enableFirst") : <>
                  {plan.detectors > 0 && shortcut("detection", t("home.devices", { count: plan.detectors }), "settings")}
                  {plan.signals !== null && shortcut("detection", t("monitor.signals", { count: plan.signals }),
                    cfg.joint_direction.enabled ? "settings" : "targets")}
                  {plan.aircraft !== null && shortcut("analysis", t("home.targets", { count: plan.aircraft }), "targets")}
                  {plan.aircraft === null && !plan.detectors && plan.enabled.map(({ id }) => shortcut(id, t("devices." + id)))}
                </>}
              </div>
            </div>
          ) : (
            <div className={"home-live " + (mode ? "monitor-workspace" : "module-workspace")}>
              <header className="home-status">
                <h1 id="simulator-page-title" className={page === "drones" ? "sr-only" : "module-title"}>{title}</h1>
                {page === "drones" ? (
                  <span role="status"><i className="state-dot state-connected" />{t("app.running")}</span>
                ) : (
                  <span className={`device-state state-${state}`} role="status">
                    <i className={`state-dot state-${state}`} />{t(`states.${state}`)}
                  </span>
                )}
                {panels.length > 1 && (
                  <nav className="panel-nav" aria-label={title}>
                    {panels.map(key => (
                      <button type="button" key={key} data-panel={key} aria-current={panel === key ? "page" : undefined}
                        disabled={locked} onClick={() => navigate(page, key)}>{t(panelLabels[key])}</button>
                    ))}
                  </nav>
                )}
                {status.gps && (mode === "drones" || (mode === "analysis" && !plan.detectors)) && plan.aircraft !== null &&
                  <GPSAddress compact ip={gpsLocationIP(status.gps.host, status.gps.sourceIP)} status={status} />}
                {fpvURL && <FPVAddress compact url={fpvURL} />}
                <div className="page-actions">
                  {page !== "drones" && (!running || (page === "dhyp" && !moduleRunning)) && (
                    <label className="module-enabled">
                      {t("workspace.enabled")}
                      <Switch checked={deviceEnabled(cfg, page)} aria-label={t("config.enableModule", { name: title })}
                        disabled={locked || (page === "detection" && !hasEnabledDetector(cfg))}
                        onChange={enabled => applyConfig(toggleDevice(cfg, page, enabled))} />
                    </label>
                  )}
                  {page === "dhyp" && cfg.dhyp.enabled && (!moduleRunning ||
                    status.modules.some(row => row.running && row.name !== "dhyp")) && (
                    <Button disabled={locked} onClick={async () => {
                      if (await simulator.run(!moduleRunning, "dhyp")) select({ page: "dhyp" });
                    }}>{t(moduleRunning ? "dhyp.stopOnly" : "dhyp.startOnly")}</Button>
                  )}
                  {mode && (
                    <Button type="text" className="open-tracks" aria-label={t("window.detach")} title={t("window.detach")}
                      onClick={() => void OpenTracksWindow(mode).catch(cause => simulator.showError(cause, "window.failed"))}>
                      <Icon name="external" /><span>{t("window.detach")}</span>
                    </Button>
                  )}
                  {toggle}
                </div>
              </header>
              {mode ? (
                <LiveResults key={mode} mode={mode} status={status} disabled={locked} refreshStatus={refreshStatus} />
              ) : page !== "drones" && panel && (
                <ModuleEditor device={page} panel={panel} key={`${page}:${panel}:${simulator.sceneRevision}`}
                  cfg={cfg} status={status} locked={locked} applyConfig={applyConfig} onPanel={tab => navigate(page, tab)} />
              )}
            </div>
          )}
        </Suspense>
      </main>
      {dialog === "station" && (
        <Suspense fallback={null}>
          <MapPicker position={gpsDefaults(cfg).position} altitude={cfg.gps.altitude} gpsEnabled={cfg.gps.enabled}
            precisionDFEnabled={cfg.precision_df.enabled} readOnly={running || locked} onClose={() => setDialog(null)}
            onConfirm={(point, altitude) => {
              applyConfig(withStation(cfg, point, altitude));
              setDialog(null);
            }} />
        </Suspense>
      )}
      {dialog === "batch" && (
        <BatchDialog cfg={cfg} status={status} onClose={() => setDialog(null)}
          onApply={next => { setDialog(null); applyConfig(next); }} />
      )}
    </div>
  );
}
