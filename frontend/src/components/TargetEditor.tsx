import { lazy, Suspense, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button, InputNumber, Select } from "antd";
import { config } from "../models";
import { Advanced, Field, NumberField, TextField } from "./ConfigFields";
import Icon from "./Icon";
import TargetNameField, { useTargetCatalog, type CatalogState } from "./TargetNameField";
import SignalEditor from "./SignalEditor";
import PresetHeading from "./PresetHeading";
import {
  editableCount, hasUnusedPresets, targetProfile, withCount, withTargetProfile, type Simulation,
} from "../devices";

const MapPicker = lazy(() => import("./MapPicker"));

interface Props {
  mode: Simulation;
  scene: config.Config;
  applyConfig: (scene: config.Config) => void;
  onDevices: () => void;
  disabled: boolean;
}

function TargetRow({ catalog, drone, index, onChange, onDelete, disabled }: {
  catalog: CatalogState;
  drone: config.PredefinedDrone;
  index: number;
  onChange: (patch: Partial<config.PredefinedDrone>) => void;
  onDelete: () => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const assigned = [drone.drone_gps, drone.pilot_gps].some(point => point?.lat || point?.lng);
  const coordinates = (key: "drone_gps" | "pilot_gps") => (
    <>
      <NumberField label={t(key === "drone_gps" ? "config.droneLat" : "config.pilotLat")}
        value={drone[key]?.lat ?? 0} step="any" min={-90} max={90} disabled={disabled}
        onChange={lat => onChange({ [key]: { ...drone[key], lat } })} />
      <NumberField label={t(key === "drone_gps" ? "config.droneLng" : "config.pilotLng")}
        value={drone[key]?.lng ?? 0} step="any" min={-180} max={180} disabled={disabled}
        onChange={lng => onChange({ [key]: { ...drone[key], lng } })} />
    </>
  );
  const label = t("config.targetNumber", { index: index + 1 });

  return (
    <fieldset className="target-row">
      <legend className="sr-only">{label}</legend>
      <div className="target-basics">
        <span className="target-number" aria-hidden="true">{String(index + 1).padStart(2, "0")}</span>
        <TargetNameField mode="analysis" catalog={catalog} value={drone.model} disabled={disabled}
          onChange={model => onChange({ model })} />
        <Field label={t("config.type")}>
          <Select aria-label={t("config.type")} value={drone.type || "AUTO"}
            onChange={type => onChange({ type })} disabled={disabled} popupMatchSelectWidth={false}
            options={[{ value: "AUTO", label: t("config.auto") }, { value: "DID", label: "DID" }, { value: "RID", label: "RID" }]} />
        </Field>
        <Button type="text" danger className="icon-button" title={t("config.deleteTarget")}
          aria-label={`${t("config.deleteTarget")} · ${label}`} onClick={onDelete} disabled={disabled}>
          <Icon name="trash" />
        </Button>
      </div>
      <details className="target-extra">
        <summary><Icon name="chevron" width={13} height={13} />
          {t("config.serial")} {drone.serial && <code>{drone.serial}</code>} · {t(assigned ? "config.customCoordinates" : "home.parameters")}
        </summary>
        <div className="form-grid">
          <div className="field-wide">
            <TextField label={t("config.serial")} value={drone.serial} onChange={serial => onChange({ serial })} disabled={disabled} />
          </div>
          <NumberField label={t("config.freq")} value={drone.freq} onChange={freq => onChange({ freq })}
            min={0} step={0.01} disabled={disabled} />
          <NumberField label={t("config.rssi")} value={drone.rssi} onChange={rssi => onChange({ rssi })} disabled={disabled} />
        </div>
        <details className="coordinate-settings">
          <summary>{t(assigned ? "config.customCoordinates" : "config.autoCoordinates")}</summary>
          <div className="form-grid">
            {coordinates("drone_gps")}
            {coordinates("pilot_gps")}
          </div>
          {assigned && <Button type="link" disabled={disabled} onClick={() => onChange({
            drone_gps: { lat: 0, lng: 0 }, pilot_gps: { lat: 0, lng: 0 },
          })}>{t("config.resetCoordinates")}</Button>}
        </details>
      </details>
    </fieldset>
  );
}

function TargetQuantity({ scene, mode, applyConfig, disabled, onDevices }: Props) {
  const { t } = useTranslation();
  const count = editableCount(scene, mode);
  const label = t(mode === "analysis" ? "config.droneCount" : "signalEditor.count");
  const change = (next: number | null) => {
    if (next !== null && Number.isSafeInteger(next) && next >= 0) applyConfig(withCount(scene, mode, next));
  };

  return (
    <div className="target-quantity">
      <h2><Icon name={mode === "analysis" ? "route" : "radio"} width={19} height={19} />{label}</h2>
      {count === undefined ? (
        <Button type="link" onClick={onDevices}>{t("config.deviceConfig")}<Icon name="chevron" /></Button>
      ) : (
        <div className="count-stepper">
          <button type="button" disabled={disabled || count === 0} aria-label={t("home.decrease", { name: label })}
            onClick={() => change(count - 1)}><Icon name="minus" /></button>
          <InputNumber aria-label={label} min={0} precision={0} controls={false} value={count}
            onChange={change} disabled={disabled} />
          <button type="button" disabled={disabled} aria-label={t("home.increase", { name: label })}
            onClick={() => change(count + 1)}><Icon name="plus" /></button>
        </div>
      )}
    </div>
  );
}

export default function TargetEditor(props: Props) {
  const { scene, applyConfig, mode, disabled, onDevices } = props;
  const { t } = useTranslation();
  const catalog = useTargetCatalog();
  const cfg = targetProfile(scene, mode);
  const patch = (value: Partial<config.TargetSettings>) =>
    applyConfig(withTargetProfile(scene, mode, new config.TargetSettings({ ...cfg, ...value })));
  const targets = cfg.predefined_drones ?? [];
  const signals = mode === "detection";
  const count = editableCount(scene, mode);
  const add = (model: string) => patch({
    predefined_drones: [...targets, new config.PredefinedDrone({
      serial: "", model, freq: 2437, rssi: -70, type: "AUTO",
      drone_gps: { lat: 0, lng: 0 }, pilot_gps: { lat: 0, lng: 0 },
    })],
  });

  return (
    <div className="target-layout">
      <section className="surface target-config">
        <TargetQuantity {...props} />
        {hasUnusedPresets(scene, mode) && (
          <p className="inline-error" role="status">{t("workspace.excessPresets")}</p>
        )}
        {signals ? (
          scene.joint_direction.enabled ? (
            <p className="profile-hint"><Icon name="info" />{t("workspace.jointTargets")}
              <Button type="link" onClick={onDevices}>{t("config.deviceConfig")}</Button>
            </p>
          ) : (
            <SignalEditor catalog={catalog} signals={targets} disabled={disabled} total={count}
              onChange={predefined_drones => patch({ predefined_drones })} />
          )
        ) : (
          <section className="targets-section">
            <PresetHeading mode={mode} catalog={catalog} disabled={disabled} total={count}
              presets={targets.length} onAdd={add} />
            {targets.map((drone, index) => (
              <TargetRow key={index} catalog={catalog} drone={drone} index={index} disabled={disabled}
                onChange={value => patch({ predefined_drones: targets.map((item, i) =>
                  i === index ? new config.PredefinedDrone({ ...item, ...value }) : item) })}
                onDelete={() => patch({ predefined_drones: targets.filter((_, i) => i !== index) })} />
            ))}
          </section>
        )}
      </section>
      <div className="panel-stack target-options">
        {!signals && (
          <section className="surface">
            <CenterFields cfg={cfg} patch={patch} disabled={disabled} />
          </section>
        )}
        <section className="surface">
          <header className="section-heading"><h2><Icon name="wave" />{t("home.reporting")}</h2></header>
          <TimingFields cfg={cfg} patch={patch} disabled={disabled} signalRefresh={signals} />
          {!signals && (
            <Advanced>
              <NumberField label={t("config.refreshInterval")} value={cfg.random_drone_refresh_interval} min={0}
                onChange={random_drone_refresh_interval => patch({ random_drone_refresh_interval })} disabled={disabled} />
              <NumberField label={t("config.maxDirectionChange")} value={cfg.max_direction_change}
                onChange={max_direction_change => patch({ max_direction_change })} min={0} max={360} step={0.1} disabled={disabled} />
              <NumberField label={t("config.maxDistance")} value={cfg.max_distance_from_center_point}
                onChange={max_distance_from_center_point => patch({ max_distance_from_center_point })} min={0.1} step={0.1} disabled={disabled} />
            </Advanced>
          )}
        </section>
      </div>
    </div>
  );
}

interface CommonFields {
  cfg: config.TargetSettings;
  patch: (value: Partial<config.TargetSettings>) => void;
  disabled: boolean;
}

export function CenterFields({ cfg, patch, disabled, title }: {
  cfg: Pick<config.TargetSettings, "center_point">;
  patch: (value: Pick<config.TargetSettings, "center_point">) => void;
  disabled: boolean;
  title?: string;
}) {
  const { t } = useTranslation();
  const [showMap, setShowMap] = useState(false);
  return (
    <>
      <div className="section-heading">
        <h2>{title ?? t("config.centerPoint")}</h2>
        <Button type="text"
          className="button button-quiet"
          disabled={disabled}
          onClick={() => setShowMap(true)}
        >
          <Icon name="pin" />
          {t("config.map")}
        </Button>
      </div>
      <div className="form-grid">
        <NumberField
          label={t("config.lat")}
          value={cfg.center_point.lat}
          onChange={(lat) =>
            patch({ center_point: { ...cfg.center_point, lat } })
          }
          min={-90}
          max={90}
          step="any"
          disabled={disabled}
        />
        <NumberField
          label={t("config.lng")}
          value={cfg.center_point.lng}
          onChange={(lng) =>
            patch({ center_point: { ...cfg.center_point, lng } })
          }
          min={-180}
          max={180}
          step="any"
          disabled={disabled}
        />
      </div>
      {showMap && (
        <Suspense fallback={<p>{t("app.loading")}</p>}>
          <MapPicker
            lat={cfg.center_point.lat}
            lng={cfg.center_point.lng}
            onClose={() => setShowMap(false)}
            onConfirm={(lat, lng) => {
              patch({ center_point: { lat, lng } });
              setShowMap(false);
            }}
          />
        </Suspense>
      )}
    </>
  );
}

export function TimingFields({ cfg, patch, disabled, signalRefresh }: CommonFields & { signalRefresh?: boolean }) {
  const { t } = useTranslation();
  return (
      <div className={signalRefresh ? "form-grid timing-fields signal-timing" : "form-grid timing-fields"}>
        <NumberField
          label={t("config.minPushSpeed")}
          value={cfg.min_push_speed}
          onChange={(min_push_speed) => patch({ min_push_speed })}
          min={1}
          disabled={disabled}
        />
        <NumberField
          label={t("config.maxPushSpeed")}
          value={cfg.max_push_speed}
          onChange={(max_push_speed) => patch({ max_push_speed })}
          min={1}
          disabled={disabled}
        />
        {signalRefresh && (
          <NumberField
            label={t("signalEditor.refresh")}
            value={cfg.random_drone_refresh_interval}
            onChange={(random_drone_refresh_interval) => patch({ random_drone_refresh_interval })}
            min={0}
            disabled={disabled}
          />
        )}
      </div>
  );
}
