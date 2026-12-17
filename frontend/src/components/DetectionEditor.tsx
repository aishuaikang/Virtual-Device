import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button, Popconfirm } from "antd";
import { config } from "../models";
import { detections, nextDetector, signalCount } from "../devices";
import { syncJointFaces } from "../jointDirection";
import AddressField from "./AddressField";
import { NumberField, Toggle } from "./ConfigFields";
import { PortField } from "./ConfigSection";
import Icon from "./Icon";
import JointDirectionEditor from "./JointDirectionEditor";

interface Props {
  cfg: config.Config;
  addresses: string[];
  onChange: (cfg: config.Config) => void;
  disabled: boolean;
  live: boolean;
}

export default function DetectionEditor({ cfg, addresses, disabled, live, onChange }: Props) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState<number | null>(null);
  const items = detections(cfg);
  const joint = cfg.joint_direction;
  const candidate = nextDetector(items);
  const enabled = items.filter((item) => item.enabled);
  const conflict = enabled.some((item, i) => enabled.slice(0, i).some((other) =>
    other.port === item.port && (other.host.trim() === item.host.trim() ||
      other.host.trim() === "0.0.0.0" || item.host.trim() === "0.0.0.0"),
  ));

  const update = (next: config.DetectionConfig[]) =>
    onChange(new config.Config({
      ...cfg,
      detections: next,
      detection: next[0],
      joint_direction: syncJointFaces(joint, items, next),
    }));

  return (
    <>
      <section className="surface detector-editor" aria-label={t("workspace.detectors")}>
        <header className="section-heading">
          <h2><Icon name="network" />{t("workspace.transport")}<span className="count">{items.length}</span></h2>
          <Button className="add-device" disabled={disabled || !candidate} onClick={() => {
            if (candidate) update([...items, candidate]);
          }}>
            <Icon name="plus" />{t("workspace.addDevice")}
          </Button>
        </header>
        <div className="detector-grid detector-columns" aria-hidden="true">
          {["workspace.enabled", "config.listenHost", "config.port", "config.deviceID", "signalEditor.count"].map((key) => (
            <span key={key}>{t(key)}</span>
          ))}
        </div>
        {items.map((item, index) => {
          const patch = (value: Partial<config.DetectionConfig>) =>
            update(items.map((entry, i) => i === index ? { ...entry, ...value } : entry));
          const more = t("workspace.advancedFor", { id: item.deviceID });
          const label = (field: string) => t("workspace.deviceLabel", { index: index + 1, field: t(field) });
          const open = expanded === index;

          return (
            <fieldset key={index} className={item.enabled ? "detector" : "detector muted-device"}>
              <legend className="sr-only">{t("config.deviceNumber", { index: index + 1 })}</legend>
              <div className="detector-grid">
                <div className="detector-toggle">
                  <Toggle checked={item.enabled} label={label("config.enableDevice")}
                    onChange={(enabled) => patch({ enabled })} disabled={disabled} />
                  <strong>{t("config.deviceNumber", { index: index + 1 })}</strong>
                </div>
                <AddressField label={t("config.listenHost")} value={item.host}
                  onChange={host => patch({ host })} addresses={addresses} disabled={disabled} />
                <PortField value={item.port} onChange={port => patch({ port })} disabled={disabled} />
                <NumberField label={t("config.deviceID")} value={item.deviceID}
                  onChange={(deviceID) => patch({ deviceID })} min={1} disabled={disabled} />
                <NumberField label={t("signalEditor.count")} min={0}
                  value={signalCount(item, joint)}
                  onChange={(drone_count) => patch({ drone_count })} disabled={disabled || joint.enabled} />
                <div className="detector-actions">
                  <Button type="text" className="icon-button" title={more} aria-label={more} aria-expanded={open}
                    onClick={() => setExpanded(open ? null : index)}>
                    <Icon name="channels" />
                  </Button>
                  <Popconfirm title={t("config.deleteDevice")} description={t("config.deviceNumber", { index: index + 1 }) + " · " + item.deviceID}
                    okText={t("scene.delete")} cancelText={t("app.cancel")} okButtonProps={{ danger: true }}
                    disabled={disabled || items.length <= 1} onConfirm={() => {
                      update(items.filter((_, i) => i !== index));
                      setExpanded(null);
                    }}>
                    <Button type="text" className="icon-button remove-device" aria-label={label("config.deleteDevice")}
                      title={t("config.deleteDevice")} disabled={disabled || items.length <= 1}>
                      <Icon name="trash" />
                    </Button>
                  </Popconfirm>
                </div>
              </div>
              {open && (
                <div className="form-grid detector-extra">
                  <NumberField label={t("config.heartbeatInterval")} value={item.heartbeat_interval}
                    onChange={(heartbeat_interval) => patch({ heartbeat_interval })} min={1} disabled={disabled} />
                  <NumberField label={t("config.rebootOfflineSeconds")} value={item.reboot_offline_seconds}
                    onChange={(reboot_offline_seconds) => patch({ reboot_offline_seconds })} min={1} disabled={disabled} />
                </div>
              )}
            </fieldset>
          );
        })}
        {(!enabled.length || conflict) && (
          <p className="inline-error" role="alert">{t(!enabled.length ? "workspace.noneEnabled" : "workspace.portConflict")}</p>
        )}
      </section>
      <section className="surface joint-panel">
        <JointDirectionEditor settings={joint} items={items} disabled={disabled} live={live}
          onChange={(joint_direction) => onChange(new config.Config({ ...cfg, joint_direction }))} />
      </section>
    </>
  );
}
