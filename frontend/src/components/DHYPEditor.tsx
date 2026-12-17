import { Select } from "antd";
import { useTranslation } from "react-i18next";
import type { AddressOptions } from "../addresses";
import type { config } from "../models";
import { Field, TextField } from "./ConfigFields";
import ConfigSection from "./ConfigSection";
import StationFields from "./StationFields";

export default function DHYPEditor({ settings, addresses, disabled, patch }: {
  settings: config.DHYPConfig;
  addresses: AddressOptions;
  disabled: boolean;
  patch: (value: Partial<config.DHYPConfig>) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <StationFields settings={settings} addresses={addresses} disabled={disabled} patch={patch} />
      <ConfigSection icon="settings" title={t("config.parameters")}>
        <div className="form-grid">
          <TextField label={t("config.deviceID")} value={settings.device_id} disabled={disabled}
            onChange={device_id => patch({ device_id })} />
          <Field label={t("dhyp.protocol")}>
            <Select aria-label={t("dhyp.protocol")} value={settings.protocol} disabled={disabled}
              onChange={protocol => patch({ protocol })}
              options={["modern", "legacy"].map(value => ({ value, label: t("dhyp." + value) }))} />
          </Field>
        </div>
        <p className="subtle-hint">{t("dhyp.setupHint")}</p>
      </ConfigSection>
    </>
  );
}
