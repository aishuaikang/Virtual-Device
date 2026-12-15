import { useEffect, useState } from "react";
import { Select } from "antd";
import { useTranslation } from "react-i18next";
import { config, type engine } from "../models";
import { GetLocalIPs } from "../../bindings/virtual-device-ui/app";
import type { DeviceId } from "../devices";
import { Advanced, Field, HostsField, NumberField, TextField } from "./ConfigFields";
import { CenterFields, TimingFields } from "./TargetEditor";
import DetectionEditor from "./DetectionEditor";
import AnalysisEditor from "./AnalysisEditor";
import ConnectionGuide from "./ConnectionGuide";
import GPSEditor from "./GPSEditor";
import Icon from "./Icon";

interface Props {
  cfg: config.Config;
  device: DeviceId;
  status: engine.Status;
  onChange: (cfg: config.Config) => void;
  disabled: boolean;
  live: boolean;
  timingLocked: boolean;
}

export default function ConfigEditor({
  cfg, device, status, onChange, disabled, live, timingLocked,
}: Props) {
  const { t } = useTranslation();
  const [localIPs, setLocalIPs] = useState<string[]>([]);
  const addressOptions = [...new Set(["0.0.0.0", "127.0.0.1", ...localIPs])];

  useEffect(() => {
    const request = GetLocalIPs();
    void request.then(setLocalIPs).catch(() => undefined);
    return () => { void request.cancel(); };
  }, []);

  const patch = <K extends Exclude<DeviceId, "detection">>(id: K, value: Partial<config.Config[K]>) =>
    onChange(new config.Config({ ...cfg, [id]: { ...cfg[id], ...value } }));
  const patchDefaults = (value: Partial<config.TargetSettings>) =>
    onChange(new config.Config({ ...cfg, ...value }));

  if (device === "gps") {
    return <GPSEditor cfg={cfg} status={status} disabled={disabled} addresses={localIPs}
      patch={(value) => patch("gps", value)} />;
  }

  return (
    <>
      {device === "detection" ? (
        <DetectionEditor cfg={cfg} addresses={addressOptions} disabled={disabled}
          live={live} onChange={onChange} />
      ) : device === "analysis" ? (
        <AnalysisEditor settings={cfg.analysis} addresses={addressOptions} disabled={disabled}
          patch={(value) => patch("analysis", value)} />
      ) : (
        <div className="device-layout">
          <section className="surface module-editor">
            <header className="section-heading"><h2><Icon name="network" />{t("workspace.transport")}</h2></header>
            {device === "precision_df" && (
              <>
                <div className="form-grid">
                  <div className="field-wide">
                    <TextField
                      label={t("config.listenHost")}
                      value={cfg.precision_df.host}
                      onChange={(host) => patch("precision_df", { host })}
                      options={addressOptions}
                      disabled={disabled}
                    />
                  </div>
                  <NumberField
                    label={t("config.commandPort")}
                    value={cfg.precision_df.command_port}
                    onChange={(command_port) =>
                      patch("precision_df", { command_port })
                    }
                    min={1}
                    max={65535}
                    disabled={disabled}
                  />
                  <NumberField
                    label={t("config.dataPort")}
                    value={cfg.precision_df.data_port}
                    onChange={(data_port) => patch("precision_df", { data_port })}
                    min={1}
                    max={65535}
                    disabled={disabled}
                  />
                </div>
                <Advanced>
                  <NumberField
                    label={t("config.level")}
                    value={cfg.precision_df.level_dbuv}
                    onChange={(level_dbuv) => patch("precision_df", { level_dbuv })}
                    min={-100}
                    max={200}
                    step={0.1}
                    disabled={disabled}
                  />
                  <NumberField
                    label={t("config.quality")}
                    value={cfg.precision_df.quality}
                    onChange={(quality) => patch("precision_df", { quality })}
                    min={0}
                    max={100}
                    disabled={disabled}
                  />
                </Advanced>
              </>
            )}

            {(device === "directional_defense" || device === "directional_narrowband_defense") && (
              <>
                <div className="form-grid">
                  <TextField
                    label={t("config.listenHost")}
                    value={cfg[device].host}
                    onChange={(host) => patch(device, { host })}
                    options={addressOptions}
                    disabled={disabled}
                  />
                  <NumberField
                    label={t("config.port")}
                    value={cfg[device].port}
                    onChange={(port) => patch(device, { port })}
                    min={1}
                    max={65535}
                    disabled={disabled}
                  />
                </div>
                <Advanced>
                  <NumberField
                    label={t("config.responseDelay")}
                    value={cfg[device].response_delay_ms}
                    onChange={(response_delay_ms) =>
                      patch(device, { response_delay_ms })
                    }
                    min={0}
                    max={10000}
                    disabled={disabled}
                  />
                </Advanced>
                {device === "directional_narrowband_defense" && (
                  <p className="defense-hint">{t("config.directionalNarrowbandDefenseHint")}</p>
                )}
              </>
            )}

            {(device === "fpv" || device === "omnidirectional_defense") && (
              <div className="form-grid">
                <HostsField
                  value={cfg[device].hosts ?? []}
                  onChange={(hosts) => patch(device, { hosts })}
                  disabled={disabled}
                />
                <NumberField
                  label={t("config.port")}
                  value={cfg[device].port}
                  onChange={(port) => patch(device, { port })}
                  min={1}
                  max={65535}
                  disabled={disabled}
                />
                <NumberField
                  label={t("config.deviceID")}
                  value={cfg[device].deviceID}
                  onChange={(deviceID) => patch(device, { deviceID })}
                  min={device === "omnidirectional_defense" ? 1 : 0}
                  max={device === "omnidirectional_defense" ? 65535 : undefined}
                  disabled={disabled}
                />
              </div>
            )}
            {device === "omnidirectional_defense" && (
              <>
                <Advanced>
                  <Field label={t("omnidirectionalDefense.faultMode")}>
                    <Select
                      aria-label={t("omnidirectionalDefense.faultMode")}
                      value={cfg.omnidirectional_defense.fault_mode || "normal"}
                      onChange={(fault_mode) => patch(device, { fault_mode })}
                      disabled={disabled && !live}
                      options={[
                        "normal", "drop_ack", "drop_status", "silent", "stuck_on",
                        "partial_status", "disconnected",
                      ].map((value) => ({ value, label: t(`omnidirectionalDefense.${value}`) }))}
                    />
                  </Field>
                  <NumberField
                    label={t("config.responseDelay")}
                    value={cfg.omnidirectional_defense.response_delay_ms ?? 0}
                    onChange={(response_delay_ms) => patch(device, { response_delay_ms })}
                    min={0}
                    max={10000}
                    disabled={disabled && !live}
                  />
                  {cfg.omnidirectional_defense.fault_mode === "stuck_on" && (
                    <NumberField
                      label={t("omnidirectionalDefense.faultChannel")}
                      value={cfg.omnidirectional_defense.fault_channel ?? 1}
                      onChange={(fault_channel) => patch(device, { fault_channel })}
                      min={1}
                      max={10}
                      disabled={disabled && !live}
                    />
                  )}
                </Advanced>
                <p className="defense-hint">{t("omnidirectionalDefense.hint")}</p>
              </>
            )}
          </section>
          {device === "precision_df" && (
            <section className="surface module-editor">
              <CenterFields cfg={cfg} patch={patchDefaults} disabled={disabled} />
              <div className="secondary-fields">
                <div className="section-heading"><h2><Icon name="compass" />{t("home.position")}</h2></div>
                <div className="form-grid">
                  <NumberField
                    label={t("config.bearing")}
                    value={cfg.precision_df.bearing_deg}
                    onChange={(bearing_deg) => patch("precision_df", { bearing_deg })}
                    min={-1}
                    max={359.99}
                    step={0.1}
                    disabled={disabled}
                  />
                  <NumberField
                    label={t("config.compass")}
                    value={cfg.precision_df.compass_deg}
                    onChange={(compass_deg) => patch("precision_df", { compass_deg })}
                    min={0}
                    max={359.99}
                    step={0.1}
                    disabled={disabled}
                  />
                  <NumberField
                    label={t("config.intervalMS")}
                    value={cfg.precision_df.interval_ms}
                    onChange={(interval_ms) => patch("precision_df", { interval_ms })}
                    min={20}
                    max={60000}
                    disabled={disabled}
                  />
                </div>
              </div>
            </section>
          )}
          {(device === "fpv" || device === "omnidirectional_defense") && (
            <section className="surface module-editor">
              <header className="section-heading"><h2><Icon name="wave" />{t("home.reporting")}</h2></header>
              <p className="subtle-hint">{t("workspace.timing")}</p>
              <TimingFields cfg={cfg} patch={patchDefaults} disabled={disabled || timingLocked} />
            </section>
          )}
        </div>
      )}
      <ConnectionGuide cfg={cfg} device={device} localIPs={localIPs} />
    </>
  );
}
