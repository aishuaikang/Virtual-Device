import { useEffect, useState } from "react";
import { Button, Select } from "antd";
import { useTranslation } from "react-i18next";
import { GetTargetCatalog } from "../../bindings/virtual-device-ui/app";
import type { TargetCatalog } from "../../bindings/virtual-device-ui/models";
import type { Simulation } from "../devices";
import { Field } from "./ConfigFields";

let request: Promise<TargetCatalog> | undefined;

export function useTargetCatalog() {
  const [data, setData] = useState<TargetCatalog>();
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let current = true;
    request ??= Promise.resolve().then(GetTargetCatalog).catch((error) => {
      request = undefined;
      throw error;
    });
    request.then(
      (catalog) => { if (current) setData(catalog); },
      () => { if (current) setFailed(true); },
    );
    return () => { current = false; };
  }, [attempt]);

  return {
    data,
    failed,
    retry() {
      setFailed(false);
      setAttempt((count) => count + 1);
    },
  };
}

export type CatalogState = ReturnType<typeof useTargetCatalog>;

export default function TargetNameField({ catalog, mode, value, onChange, disabled, required }: {
  catalog: CatalogState;
  mode: Simulation;
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
  required?: boolean;
}) {
  const { t } = useTranslation();
  const label = t(mode === "detection" ? "tracks.signalType" : "tracks.droneModel");
  const names = catalog.data?.[mode] ?? [];
  if (catalog.failed) {
    return (
      <Field label={label}>
        <Button aria-label={t("signalEditor.retry")} onClick={catalog.retry}>{t("signalEditor.retry")}</Button>
      </Field>
    );
  }
  const loading = !catalog.data;
  return (
    <Field label={label}>
      <Select<string>
        className="catalog-select"
        aria-label={label}
        aria-required={required}
        showSearch
        virtual={false}
        optionFilterProp="label"
        allowClear={!required}
        popupMatchSelectWidth={248}
        value={names.includes(value) ? value : undefined}
        options={names.map((name) => ({ label: name, value: name }))}
        loading={loading}
        disabled={disabled || loading}
        placeholder={loading ? t("app.loading") : t("signalEditor.auto")}
        onChange={(selected) => {
          if (names.includes(selected)) onChange(selected);
          else if (!required && selected == null) onChange("");
        }}
      />
    </Field>
  );
}
