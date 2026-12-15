import { useTranslation } from "react-i18next";
import { Collapse } from "antd";
import type { engine } from "../models";
import type { DeviceId } from "../devices";
import ErrorMessage from "./ErrorMessage";
import GimbalReadout from "./GimbalReadout";
import FaceStatus from "./FaceStatus";
import { faceRows } from "../panelStatus";
import { localizeCommand } from "../i18n/runtime";

export default function DeviceTelemetry({
  device,
  status,
}: {
  device: DeviceId;
  status: engine.Status | null;
}) {
  const { t, i18n } = useTranslation();
  if (!status?.running) return null;
  const module = status.modules?.find((item) => item.name === device);
  if (!module?.running) return null;
  const receiver = device === "precision_df" ? status.precisionDF : undefined;
  const directionalDefense =
    device === "directional_defense" ? status.directionalDefense : undefined;
  const narrowbandDefense =
    device === "directional_narrowband_defense" ? status.directionalNarrowbandDefense : undefined;
  const faces = narrowbandDefense ? faceRows(status) : [];
  const activeOutputs = faces.flatMap(({ cells }) => cells).filter(({ enabled }) => enabled).length;
  const metrics = receiver
    ? [
        ["RX", receiver.receivedCommands],
        ["TX", receiver.sentFrames],
        ["IQ", `${(receiver.iqBytes / 1048576).toFixed(2)} MiB`],
      ]
    : directionalDefense
      ? [
          ["RX", directionalDefense.receivedFrames],
          ["TX", directionalDefense.sentFrames],
          [t("runtime.heartbeats"), directionalDefense.heartbeatCount],
        ]
      : narrowbandDefense
        ? [
            ["RX", narrowbandDefense.receivedFrames],
            ["TX", narrowbandDefense.sentFrames],
            [t("runtime.outputs"), `${activeOutputs}/15`],
          ]
        : [[t("runtime.connections"), module?.connectionCount ?? 0]];
  const formatTime = (value: string) => new Date(value).toLocaleTimeString(i18n.language);
  if (module.startedAt) metrics.push([t("workspace.startedAt"), formatTime(module.startedAt)]);
  if (module.lastActivityAt) metrics.push([t("workspace.lastActivity"), formatTime(module.lastActivityAt)]);
  const lastCommand =
    receiver?.lastCommand ?? directionalDefense?.lastCommand ?? narrowbandDefense?.lastCommand;
  const lastError =
    receiver?.lastError ?? directionalDefense?.lastError ?? narrowbandDefense?.lastError;
  const clients = module?.clientAddresses ?? [];

  return (
    <section className={receiver || directionalDefense || narrowbandDefense ? "telemetry" : "telemetry compact"} aria-label={t("runtime.title")}>
      <div className="section-heading">
        <h2>{t("runtime.title")}</h2>
        {receiver?.running && (
          <code>
            {receiver.mode} · {t("runtime.task", { id: receiver.taskID })}
            {receiver.frequencyHz > 0 && ` · ${receiver.frequencyHz / 1e6} MHz`}
          </code>
        )}
      </div>
      <dl className="metrics">
        {metrics.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      {receiver && (
        <div className="receiver-links">
          <span>
            <i
              className={`state-dot state-${receiver.commandConnected ? "connected" : "stopped"}`}
            />
            {t("runtime.commandLink")}
            <code>{receiver.commandAddress}</code>
          </span>
          <span>
            <i
              className={`state-dot state-${receiver.dataConnected ? "connected" : "stopped"}`}
            />
            {t("runtime.dataLink")}
            <code>{receiver.dataAddress}</code>
          </span>
        </div>
      )}
      {device === "directional_defense" && <GimbalReadout status={status} compact />}
      {directionalDefense && (
        <>
          <div className="telemetry-columns">
            <div>
              <h3>{t("runtime.wideband")}</h3>
              <div className="source-list">
                {directionalDefense.signalSources?.map((source) => {
                  const frequency = directionalDefense.widebandConfigs?.find(
                    (item) => item.address === source.address,
                  );
                  return (
                    <div className="source-row" key={source.address}>
                      <i
                        className={`state-dot state-${source.enabled ? "connected" : "disabled"}`}
                      />
                      <code>{source.address}</code>
                      <span>
                        {frequency
                          ? `${frequency.startFreqMHz}–${frequency.endFreqMHz} MHz`
                          : "—"}
                      </span>
                    </div>
                  );
                })}
              </div>
            </div>
            <div>
              <h3>{t("runtime.narrowband")}</h3>
              <div className="amp-list">
                {directionalDefense.narrowbandAmps?.map((amp) => (
                  <span key={amp.address}>
                    <i
                      className={`state-dot state-${amp.enabled ? "connected" : "disabled"}`}
                    />
                    <code>{amp.address}</code>
                  </span>
                ))}
              </div>
            </div>
          </div>
        </>
      )}
      {device === "directional_narrowband_defense" && <FaceStatus status={status} compact />}
      {narrowbandDefense && (
        <details className="face-details">
          <summary>{t("app.details")}</summary>
          <div className="directional-narrowband-defense-board">
            {faces.map(({ number, cells }) => (
              <div className="directional-narrowband-defense-face" key={number}>
                <h3>{t("runtime.face", { number })}</h3>
                <div className="directional-narrowband-defense-outputs">
                  {["433/800/900 MHz", "1.2/1.5 GHz", "2.4/5.2/5.8 GHz"].map(
                    (band, group) => {
                      const { channel, enabled } = cells[group];
                      const state = t(
                        enabled ? "runtime.outputOn" : "runtime.outputOff",
                      );
                      return (
                        <span
                          className="directional-narrowband-defense-coil"
                          key={channel}
                          aria-label={`IO${channel}: ${state}`}
                        >
                          <code>IO{channel}</code>
                          <i
                            className={`state-dot state-${enabled ? "connected" : "disabled"}`}
                          />
                          <span>{state}</span>
                          <small>{band}</small>
                        </span>
                      );
                    },
                  )}
                </div>
              </div>
            ))}
            <div className="directional-narrowband-defense-summary">
              <span>
                {t("runtime.reservedOutput")} · {t(
                  narrowbandDefense.outputMask & 0x8000 ? "runtime.outputOn" : "runtime.outputOff",
                )}
              </span>
              <code>
                0x{narrowbandDefense.outputMask.toString(16).toUpperCase().padStart(4, "0")}
              </code>
            </div>
          </div>
        </details>
      )}
      {lastCommand && (
        <div className="last-command">
          <span>{t("runtime.lastCommand")}</span>
          <code>{localizeCommand(lastCommand, t)}</code>
          {directionalDefense?.lastCommandDetail && (
            <Collapse className="runtime-command-details" ghost size="small" items={[{
              key: "details", label: t("app.details"), children: <pre>{directionalDefense.lastCommandDetail}</pre>,
            }]} />
          )}
        </div>
      )}
      {clients.length > 0 && (
        <div className="runtime-clients">
          <span>{t("runtime.clients")}</span>
          <code>{clients.join(", ")}</code>
        </div>
      )}
      {lastError && (
        <div className="inline-error" role="alert">
          <ErrorMessage error={lastError} />
        </div>
      )}
    </section>
  );
}
