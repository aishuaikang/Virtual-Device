import { Select } from "antd";
import { useTranslation } from "react-i18next";
import { config, type engine } from "../models";
import type { AddressOptions } from "../addresses";
import type { DeviceId } from "../devices";
import AddressField, { HostsField } from "./AddressField";
import { Advanced, Field, NumberField } from "./ConfigFields";
import ConfigSection, { ConnectionSection, PortField } from "./ConfigSection";
import { TimingFields } from "./TargetEditor";
import DetectionEditor from "./DetectionEditor";
import AnalysisEditor from "./AnalysisEditor";
import ConnectionGuide from "./ConnectionGuide";
import GPSEditor from "./GPSEditor";
import DHYPEditor from "./DHYPEditor";

interface Props {
  cfg: config.Config;
  device: DeviceId;
  addresses: AddressOptions;
  status: engine.Status;
  onChange: (cfg: config.Config) => void;
  disabled: boolean;
  live: boolean;
  timingLocked: boolean;
}

export default function ConfigEditor({
  cfg, device, addresses, status, onChange, disabled, live, timingLocked,
}: Props) {
  const { t } = useTranslation();

  const patch = <K extends Exclude<DeviceId, "detection">>(id: K, value: Partial<config.Config[K]>) =>
    onChange(new config.Config({ ...cfg, [id]: { ...cfg[id], ...value } }));
  const patchDefaults = (value: Partial<config.TargetSettings>) =>
    onChange(new config.Config({ ...cfg, ...value }));

  return (
    <>
      <div className={device === "detection" ? "panel-stack" : "device-layout"}>
        {device === "detection" && (
          <DetectionEditor cfg={cfg} addresses={addresses.listen} disabled={disabled} live={live} onChange={onChange} />
        )}
        {device === "analysis" && (
          <AnalysisEditor settings={cfg.analysis} addresses={addresses} disabled={disabled}
            patch={value => patch(device, value)} />
        )}
        {device === "gps" && (
          <GPSEditor cfg={cfg} status={status} addresses={addresses} disabled={disabled}
            patch={value => patch(device, value)} />
        )}
        {device === "dhyp" && (
          <DHYPEditor settings={cfg.dhyp} addresses={addresses} disabled={disabled}
            patch={value => patch(device, value)} />
        )}
        {device === "precision_df" && (
          <>
            <ConnectionSection>
              <div className="field-wide">
                <AddressField label={t("config.listenHost")} value={cfg.precision_df.host}
                  onChange={host => patch(device, { host })} addresses={addresses.listen} disabled={disabled} />
              </div>
              <PortField label={t("config.commandPort")} value={cfg.precision_df.command_port}
                onChange={command_port => patch(device, { command_port })} disabled={disabled} />
              <PortField label={t("config.dataPort")} value={cfg.precision_df.data_port}
                onChange={data_port => patch(device, { data_port })} disabled={disabled} />
            </ConnectionSection>
            <ConfigSection title={t("home.direction")} icon="compass">
              <div className="form-grid">
                <NumberField label={t("config.bearing")} value={cfg.precision_df.bearing_deg}
                  onChange={bearing_deg => patch(device, { bearing_deg })} min={-1} max={359.99} step={0.1} disabled={disabled} />
                <NumberField label={t("config.compass")} value={cfg.precision_df.compass_deg}
                  onChange={compass_deg => patch(device, { compass_deg })} min={0} max={359.99} step={0.1} disabled={disabled} />
                <NumberField label={t("config.intervalMS")} value={cfg.precision_df.interval_ms}
                  onChange={interval_ms => patch(device, { interval_ms })} min={20} max={60000} disabled={disabled} />
              </div>
              <Advanced>
                <NumberField label={t("config.level")} value={cfg.precision_df.level_dbuv}
                  onChange={level_dbuv => patch(device, { level_dbuv })} min={-100} max={200} step={0.1} disabled={disabled} />
                <NumberField label={t("config.quality")} value={cfg.precision_df.quality}
                  onChange={quality => patch(device, { quality })} min={0} max={100} disabled={disabled} />
              </Advanced>
            </ConfigSection>
          </>
        )}
        {(device === "directional_defense" || device === "directional_narrowband_defense") && (
          <>
            <ConnectionSection>
              <AddressField label={t("config.listenHost")} value={cfg[device].host}
                onChange={host => patch(device, { host })} addresses={addresses.listen} disabled={disabled} />
              <PortField value={cfg[device].port} onChange={port => patch(device, { port })} disabled={disabled} />
            </ConnectionSection>
            <ConfigSection title={t("config.parameters")} icon="settings">
              <NumberField label={t("config.responseDelay")} value={cfg[device].response_delay_ms}
                onChange={response_delay_ms => patch(device, { response_delay_ms })} min={0} max={10000} disabled={disabled} />
              {device === "directional_narrowband_defense" && (
                <p className="subtle-hint">{t("config.directionalNarrowbandDefenseHint")}</p>
              )}
            </ConfigSection>
          </>
        )}
        {(device === "fpv" || device === "omnidirectional_defense") && (
          <>
            <ConnectionSection>
              <HostsField value={cfg[device].hosts ?? []} addresses={addresses.platform}
                onChange={hosts => patch(device, { hosts })} disabled={disabled} />
              <PortField value={cfg[device].port} onChange={port => patch(device, { port })} disabled={disabled} />
              <div className="field-wide">
                <NumberField label={t("config.deviceID")} value={cfg[device].deviceID}
                  onChange={deviceID => patch(device, { deviceID })}
                  min={device === "omnidirectional_defense" ? 1 : 0}
                  max={device === "omnidirectional_defense" ? 65535 : undefined} disabled={disabled} />
              </div>
            </ConnectionSection>
            <ConfigSection title={t("home.reporting")} icon="wave">
              <TimingFields cfg={cfg} patch={patchDefaults} disabled={disabled || timingLocked} />
              <p className="subtle-hint">{t("workspace.timing")}</p>
              {device === "omnidirectional_defense" && (
                <Advanced>
                  <Field label={t("omnidirectionalDefense.faultMode")}>
                    <Select aria-label={t("omnidirectionalDefense.faultMode")}
                      value={cfg[device].fault_mode || "normal"} onChange={fault_mode => patch(device, { fault_mode })}
                      disabled={disabled && !live}
                      options={[
                        "normal", "drop_ack", "drop_status", "silent", "stuck_on", "partial_status", "disconnected",
                      ].map(value => ({ value, label: t(`omnidirectionalDefense.${value}`) }))} />
                  </Field>
                  <NumberField label={t("config.responseDelay")} value={cfg[device].response_delay_ms ?? 0}
                    onChange={response_delay_ms => patch(device, { response_delay_ms })}
                    min={0} max={10000} disabled={disabled && !live} />
                  {cfg[device].fault_mode === "stuck_on" && (
                    <NumberField label={t("omnidirectionalDefense.faultChannel")} value={cfg[device].fault_channel ?? 1}
                      onChange={fault_channel => patch(device, { fault_channel })} min={1} max={10} disabled={disabled && !live} />
                  )}
                  <p className="subtle-hint field-wide">{t("omnidirectionalDefense.hint")}</p>
                </Advanced>
              )}
            </ConfigSection>
          </>
        )}
      </div>
      <ConnectionGuide cfg={cfg} device={device} localIPs={addresses.interfaces} />
    </>
  );
}
