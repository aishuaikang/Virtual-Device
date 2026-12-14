import { useEffect, useState } from "react";
import { Button, Input, Select } from "antd";
import { useTranslation } from "react-i18next";
import { config } from "../../wailsjs/go/models";
import { GetLocalIPs, SelectFile } from "../../wailsjs/go/main/App";
import { detections, type DeviceId } from "../devices";
import { syncJointFaces } from "../jointDirection";
import {
  Advanced,
  Field,
  HostsField,
  NumberField,
  TextField,
  Toggle,
} from "./ConfigFields";
import Icon from "./Icon";
import JointDirectionEditor from "./JointDirectionEditor";

interface Props {
  cfg: config.Config;
  device: DeviceId;
  onChange: (cfg: config.Config) => void;
  onError: (error: unknown) => void;
  disabled: boolean;
  liveJointDirection: boolean;
  liveOmnidirectionalDefense: boolean;
}

export default function ConfigEditor({
  cfg,
  device,
  onChange,
  onError,
  disabled,
  liveJointDirection,
  liveOmnidirectionalDefense,
}: Props) {
  const { t } = useTranslation();
  const [localIPs, setLocalIPs] = useState<string[]>([]);
  const [detectionIndex, setDetectionIndex] = useState(0);
  const addressOptions = [...new Set(["0.0.0.0", "127.0.0.1", ...localIPs])];
  const items = detections(cfg);
  const index = Math.min(detectionIndex, items.length - 1);
  const detection = items[index];
  const isUDPAnalysis = cfg.analysis.transport === "udp_server";
  const isUDPServer = device === "detection" || (device === "analysis" && isUDPAnalysis);
  const analysisListenHost = cfg.analysis.listen_host ?? "127.0.0.1";
  const connectionConfig = device === "detection"
    ? detection
    : device === "analysis" && isUDPAnalysis
      ? { host: analysisListenHost, port: cfg.analysis.port }
      : cfg[device];
  const isTCPClient = "hosts" in connectionConfig;
  const connectionType = isTCPClient
    ? "client"
    : isUDPServer ? "udp" : "server";
  const connectionRole = isTCPClient
    ? "TCP Client"
    : isUDPServer ? "UDP Server" : "TCP Server";
  const interfaceIPs = localIPs.filter((ip) => !ip.startsWith("127.") && ip !== "::1");

  useEffect(() => {
    let cancelled = false;
    GetLocalIPs()
      .then((ips) => {
        if (!cancelled) setLocalIPs(ips ?? []);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, []);

  const patch = <K extends Exclude<DeviceId, "detection">>(
    id: K,
    value: Partial<config.Config[K]>,
  ) => {
    onChange(new config.Config({ ...cfg, [id]: { ...cfg[id], ...value } }));
  };
  const setDetections = (next: config.DetectionConfig[]) => {
    onChange(
      new config.Config({
        ...cfg,
        detections: next,
        detection: next[0],
        joint_direction: syncJointFaces(cfg.joint_direction, items, next),
      }),
    );
  };
  const patchDetection = (value: Partial<config.DetectionConfig>) => {
    setDetections(
      items.map((item, i) =>
        i === index ? new config.DetectionConfig({ ...item, ...value }) : item,
      ),
    );
  };

  const addDetection = () => {
    const last = items[items.length - 1];
    setDetections([
      ...items,
      new config.DetectionConfig({
        ...last,
        enabled: true,
        deviceID: last.deviceID + 1,
        port: last.port + 2,
      }),
    ]);
    setDetectionIndex(items.length);
  };

  const pickFile = async () => {
    try {
      const path = await SelectFile(
        cfg.analysis.o3_plus_o4_data_file ?? "",
        t("config.o3DataFile"),
      );
      if (path) patch("analysis", { o3_plus_o4_data_file: path });
    } catch (error) {
      onError(error);
    }
  };

  return (
    <div className="device-config">
      <aside className="connection-guide" aria-label={t("connection.title")}>
        <div className="connection-guide-heading">
          <span className="connection-role">
            {connectionRole}{device === "directional_narrowband_defense" && " · Modbus TCP"}
          </span>
          <strong>{t(`connection.${connectionType}Direction`)}</strong>
        </div>
        <p>{t(`connection.${connectionType}Hint`)}</p>
        <dl className="connection-endpoints">
          <div>
            <dt>{t(isTCPClient ? "connection.platformEndpoint" : "connection.listenEndpoint")}</dt>
            <dd>
              {"hosts" in connectionConfig ? (
                (connectionConfig.hosts ?? []).map((host, i) => (
                  <code key={i}>{host}:{connectionConfig.port}</code>
                ))
              ) : "command_port" in connectionConfig ? (
                <>
                  <span>{t("config.commandPort")} <code>{connectionConfig.host}:{connectionConfig.command_port}</code></span>
                  <span>{t("config.dataPort")} <code>{connectionConfig.host}:{connectionConfig.data_port}</code></span>
                </>
              ) : (
                <code>{connectionConfig.host}:{connectionConfig.port}</code>
              )}
            </dd>
          </div>
        </dl>
        {!isTCPClient && (
          <p className="connection-note">{t("connection.listenHint")}</p>
        )}
        {!("hosts" in connectionConfig) && connectionConfig.host === "0.0.0.0" && interfaceIPs.length > 0 && (
          <p className="connection-note">{t("connection.localIPs", { ips: interfaceIPs.join(", ") })}</p>
        )}
        {device === "precision_df" && (
          <p className="connection-note">{t("connection.precisionHint")}</p>
        )}
      </aside>
      {device === "detection" && (
        <>
          <JointDirectionEditor
            settings={cfg.joint_direction}
            items={items}
            disabled={disabled}
            live={liveJointDirection}
            onChange={(joint_direction) =>
              onChange(new config.Config({ ...cfg, joint_direction }))
            }
          />
          <div className="device-toolbar">
            <Select<number>
              aria-label={t("config.detectionDevice")}
              value={index}
              onChange={setDetectionIndex}
              options={items.map((item, i) => ({ value: i,
                label: `${t("config.deviceNumber", { index: i + 1 })} · ${item.deviceID}`,
              }))}
            />
            <Toggle
              checked={detection.enabled}
              label={t("config.enableDevice")}
              onChange={(enabled) => patchDetection({ enabled })}
              disabled={disabled}
            />
            <Button type="text"
              className="button button-quiet"
              onClick={addDetection}
              disabled={disabled}
            >
              <Icon name="plus" />
              {t("config.add")}
            </Button>
            <Button type="text" danger
              className="icon-button danger"
              aria-label={t("config.deleteDevice")}
              title={t("config.deleteDevice")}
              disabled={disabled || items.length <= 1}
              onClick={() => {
                setDetections(items.filter((_, i) => i !== index));
                setDetectionIndex(Math.max(0, index - 1));
              }}
            >
              <Icon name="trash" />
            </Button>
          </div>
          <div className="form-grid">
            <TextField
              label={t("config.listenHost")}
              value={detection.host}
              onChange={(host) => patchDetection({ host })}
              options={addressOptions}
              disabled={disabled}
            />
            <NumberField
              label={t("config.port")}
              value={detection.port}
              onChange={(port) => patchDetection({ port })}
              min={1}
              max={65535}
              disabled={disabled}
            />
            <NumberField
              label={t("config.deviceID")}
              value={detection.deviceID}
              onChange={(deviceID) => patchDetection({ deviceID })}
              min={0}
              disabled={disabled}
            />
            <NumberField
              label={t("config.droneCount")}
              value={
                cfg.joint_direction.enabled
                  ? (cfg.joint_direction.targets?.length ?? 0)
                  : detection.drone_count
              }
              onChange={(drone_count) => patchDetection({ drone_count })}
              min={0}
              disabled={disabled || cfg.joint_direction.enabled}
            />
          </div>
          <Advanced>
            <NumberField
              label={t("config.heartbeatInterval")}
              value={detection.heartbeat_interval}
              onChange={(heartbeat_interval) =>
                patchDetection({ heartbeat_interval })
              }
              min={1}
              disabled={disabled}
            />
            <NumberField
              label={t("config.rebootOfflineSeconds")}
              value={detection.reboot_offline_seconds}
              onChange={(reboot_offline_seconds) =>
                patchDetection({ reboot_offline_seconds })
              }
              min={1}
              disabled={disabled}
            />
          </Advanced>
        </>
      )}

      {device === "analysis" && (
        <>
          <div className="form-grid">
            <div className="field-wide">
              <Field label={t("config.transport")}>
                <Select
                  aria-label={t("config.transport")}
                  value={isUDPAnalysis ? "udp_server" : "tcp_client"}
                  onChange={(transport) => patch("analysis", { transport })}
                  options={[
                    { value: "tcp_client", label: "TCP Client" },
                    { value: "udp_server", label: "UDP Server" },
                  ]}
                  disabled={disabled}
                />
              </Field>
            </div>
            {isUDPAnalysis ? (
              <TextField
                label={t("config.listenHost")}
                value={analysisListenHost}
                onChange={(listen_host) => patch("analysis", { listen_host })}
                options={addressOptions}
                disabled={disabled}
              />
            ) : (
              <HostsField
                value={cfg.analysis.hosts ?? []}
                onChange={(hosts) => patch("analysis", { hosts })}
                disabled={disabled}
              />
            )}
            <NumberField
              label={t("config.port")}
              value={cfg.analysis.port}
              onChange={(port) => patch("analysis", { port })}
              min={1}
              max={65535}
              disabled={disabled}
            />
            <TextField
              label={t("config.analysisDeviceIDs")}
              value={cfg.analysis.deviceID}
              placeholder="3000,3001"
              onChange={(deviceID) => patch("analysis", { deviceID })}
              disabled={disabled}
            />
            <NumberField
              label={t("config.droneCount")}
              value={cfg.analysis.drone_count}
              onChange={(drone_count) => patch("analysis", { drone_count })}
              min={0}
              disabled={disabled}
            />
          </div>
          <Advanced>
            <NumberField
              label={t("config.emptyPacketProb")}
              value={cfg.analysis.empty_packet_probability}
              onChange={(empty_packet_probability) =>
                patch("analysis", { empty_packet_probability })
              }
              min={0}
              max={100}
              disabled={disabled}
            />
            <NumberField
              label={t("config.rebootOfflineSeconds")}
              value={cfg.analysis.reboot_offline_seconds}
              onChange={(reboot_offline_seconds) =>
                patch("analysis", { reboot_offline_seconds })
              }
              min={1}
              disabled={disabled}
            />
            <Field label={t("config.o3DataFile")}>
              <div className="file-input">
                <Input
                  aria-label={t("config.o3DataFile")}
                  value={cfg.analysis.o3_plus_o4_data_file ?? ""}
                  placeholder={t("config.randomData")}
                  readOnly
                  title={cfg.analysis.o3_plus_o4_data_file}
                />
                <Button type="default"
                  className="button"
                  disabled={disabled}
                  onClick={() => void pickFile()}
                >
                  {t("config.choose")}
                </Button>
                {cfg.analysis.o3_plus_o4_data_file && (
                  <Button type="text"
                    className="icon-button"
                    aria-label={t("app.clear")}
                    disabled={disabled}
                    onClick={() =>
                      patch("analysis", { o3_plus_o4_data_file: undefined })
                    }
                  >
                    <Icon name="close" />
                  </Button>
                )}
              </div>
            </Field>
          </Advanced>
        </>
      )}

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
                disabled={disabled && !liveOmnidirectionalDefense}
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
              disabled={disabled && !liveOmnidirectionalDefense}
            />
            {cfg.omnidirectional_defense.fault_mode === "stuck_on" && (
              <NumberField
                label={t("omnidirectionalDefense.faultChannel")}
                value={cfg.omnidirectional_defense.fault_channel ?? 1}
                onChange={(fault_channel) => patch(device, { fault_channel })}
                min={1}
                max={10}
                disabled={disabled && !liveOmnidirectionalDefense}
              />
            )}
          </Advanced>
          <p className="defense-hint">{t("omnidirectionalDefense.hint")}</p>
        </>
      )}
    </div>
  );
}
