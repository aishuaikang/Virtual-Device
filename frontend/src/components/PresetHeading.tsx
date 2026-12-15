import { useTranslation } from "react-i18next";
import { Button, Select } from "antd";
import type { Simulation } from "../devices";
import type { CatalogState } from "./TargetNameField";
import Icon from "./Icon";

interface Props {
  mode: Simulation;
  catalog: CatalogState;
  total?: number;
  presets: number;
  disabled: boolean;
  onAdd: (name: string) => void;
}

// Choosing a name adds a row. Dismissing the picker leaves the scene untouched.
export default function PresetHeading({ mode, catalog, total, presets, disabled, onAdd }: Props) {
  const { t } = useTranslation();
  const signals = mode === "detection";
  const title = t(signals ? "signalEditor.title" : "config.targets");
  const add = t(signals ? "signalEditor.add" : "home.addTarget");
  const automatic = total === undefined ? undefined : Math.max(0, total - presets);
  return (
    <>
      <div className="section-heading">
        <h2>{title}<span className="count">{presets}</span></h2>
        {catalog.failed ? (
          <Button onClick={catalog.retry}>{t("signalEditor.retry")}</Button>
        ) : (
          <Select<string> className="add-preset" aria-label={add} placeholder={add}
            value={null} prefix={<Icon name="plus" />} popupMatchSelectWidth={248}
            virtual={false} showSearch optionFilterProp="label"
            disabled={disabled || !catalog.data} loading={!catalog.data}
            options={[
              { value: "", label: t("config.auto") },
              ...(catalog.data?.[mode] ?? []).map(name => ({ value: name, label: name })),
            ]}
            onSelect={onAdd} />
        )}
      </div>
      {automatic !== undefined && automatic > 0 ? (
        <p className="preset-auto">
          <Icon name={signals ? "radio" : "route"} />
          {t("home.automatic", { amount: t(signals ? "monitor.signals" : "home.targets", { count: automatic }) })}
        </p>
      ) : total === undefined && <p className="subtle-hint">{t("signalEditor.hint")}</p>}
    </>
  );
}
