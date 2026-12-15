import { Button, Select } from "antd";
import { useTranslation } from "react-i18next";
import { config } from "../models";
import { Field, NumberField } from "./ConfigFields";
import Icon from "./Icon";
import PresetHeading from "./PresetHeading";
import TargetNameField, { type CatalogState } from "./TargetNameField";
import "../styles/signal-editor.css";

interface Props {
  catalog: CatalogState;
  signals: config.PredefinedDrone[];
  total?: number;
  onChange: (signals: config.PredefinedDrone[]) => void;
  disabled: boolean;
}

export default function SignalEditor({ catalog, signals, total, onChange, disabled }: Props) {
  const { t } = useTranslation();
  const fixedWidths = catalog.data?.fixedBandwidthMHz;
  const widths = [
    { value: 0, label: t("signalEditor.auto") },
    ...(catalog.data?.bandwidthOptionsMHz ?? []).map((value) => ({ value, label: `${value} MHz` })),
  ];

  return (
    <section className="targets-section signal-presets">
      <PresetHeading mode="detection" catalog={catalog} disabled={disabled} total={total}
        presets={signals.length} onAdd={name => onChange([
          ...signals,
          new config.PredefinedDrone({ signal_type: name || undefined, freq: 2437, rssi: -70, type: "AUTO" }),
        ])} />
      {signals.map((signal, index) => {
        const name = signal.signal_type ?? "";
        const fixed = fixedWidths?.[name];
        const widthLabel = t(fixed ? "signalEditor.fixedWidth" : "signalEditor.width");
        const remove = t("signalEditor.remove", { index: index + 1 });
        const patch = (changes: Partial<config.PredefinedDrone>) =>
          onChange(signals.map((row, i) => i === index ? new config.PredefinedDrone({ ...row, ...changes }) : row));

        return (
          <fieldset key={index} className="signal-row">
            <legend className="sr-only">{t("signalEditor.number", { index: index + 1 })}</legend>
            <TargetNameField mode="detection" catalog={catalog} value={name} disabled={disabled}
              onChange={(signal_type) => patch({
                signal_type: signal_type || undefined,
                bandwidth_mhz: fixedWidths?.[signal_type] || fixed ? undefined : signal.bandwidth_mhz,
              })} />
            <NumberField label={t("signalEditor.frequency")} value={signal.freq}
              onChange={(freq) => patch({ freq })} min={0} step={0.1} disabled={disabled} />
            <NumberField label={t("signalEditor.level")} value={signal.rssi}
              onChange={(rssi) => patch({ rssi })} disabled={disabled} />
            <Field label={widthLabel}>
              <Select<number> aria-label={widthLabel} options={widths}
                value={catalog.data ? fixed ?? signal.bandwidth_mhz ?? 0 : undefined}
                placeholder="—"
                disabled={disabled || !catalog.data || !!fixed}
                onChange={(bandwidth_mhz) => patch({ bandwidth_mhz: bandwidth_mhz || undefined })} />
            </Field>
            <Button type="text" className="icon-button" danger disabled={disabled}
              title={remove} aria-label={remove} onClick={() => onChange(signals.filter((_, i) => i !== index))}>
              <Icon name="trash" />
            </Button>
          </fieldset>
        );
      })}
    </section>
  );
}
