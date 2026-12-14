import { useTranslation } from "react-i18next";
import { Collapse } from "antd";
import { engine } from "../../wailsjs/go/models";
import type { DeviceId } from "../devices";
import ErrorMessage from "./ErrorMessage";
import { localizeCommand } from "../i18n/runtime";

export default function DeviceTelemetry({
  device,
  status,
}: {
  device: DeviceId;
  status: engine.Status | null;
}) {
  const { t } = useTranslation();
  if (!status?.running) return null;
  const module = status.modules?.find((item) => item.name === device);
  const receiver = device === "precision_df" ? status.precisionDF : undefined;
  const directionalDefense =
    device === "directional_defense" ? status.directionalDefense : undefined;
  const narrowbandDefense =
    device === "directional_narrowband_defense" ? status.directionalNarrowbandDefense : undefined;
  const activeOutputs = narrowbandDefense
    ? Array.from({ length: 15 }, (_, bit) => (narrowbandDefense.outputMask >> bit) & 1)
        .reduce((sum, value) => sum + value, 0)
    : 0;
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
  const lastCommand =
    receiver?.lastCommand ?? directionalDefense?.lastCommand ?? narrowbandDefense?.lastCommand;
  const lastError =
    receiver?.lastError ?? directionalDefense?.lastError ?? narrowbandDefense?.lastError;
  const clients = module?.clientAddresses ?? [];

  return (
    <section className="telemetry" aria-label={t("runtime.title")}>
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
              <h3>{t("runtime.ptz")}</h3>
              <dl className="ptz-values">
                <div>
                  <dt>H</dt>
                  <dd>{(directionalDefense.ptz?.horizontalAngle ?? 0).toFixed(2)}°</dd>
                </div>
                <div>
                  <dt>V</dt>
                  <dd>{(directionalDefense.ptz?.pitchAngle ?? 0).toFixed(2)}°</dd>
                </div>
              </dl>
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
      {narrowbandDefense && (
        <div className="directional-narrowband-defense-board">
          {Array.from({ length: 5 }, (_, face) => (
            <div className="directional-narrowband-defense-face" key={face}>
              <h3>{t("runtime.face", { number: face + 1 })}</h3>
              <div className="directional-narrowband-defense-outputs">
                {["433/800/900 MHz", "1.2/1.5 GHz", "2.4/5.2/5.8 GHz"].map(
                  (band, group) => {
                    const channel = face * 3 + group + 1;
                    const enabled = (narrowbandDefense.outputMask & (1 << (channel - 1))) !== 0;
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
