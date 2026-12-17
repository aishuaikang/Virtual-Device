import { useTranslation } from "react-i18next";
import type { AddressOptions } from "../addresses";
import type { config } from "../models";
import AddressField from "./AddressField";
import { ConnectionSection, PortField } from "./ConfigSection";

type Station = Pick<config.GPSConfig, "host" | "port" | "source_ip">;

export default function StationFields({ settings, addresses, disabled, patch, autoHost }: {
  settings: Station;
  addresses: AddressOptions;
  disabled: boolean;
  patch: (value: Partial<Station>) => void;
  autoHost?: string;
}) {
  const { t } = useTranslation();
  return (
    <ConnectionSection>
      <AddressField label={t("gps.server")} value={settings.host} addresses={addresses.platform}
        automatic={autoHost ? t("gps.automatic", { value: autoHost }) : undefined}
        disabled={disabled} onChange={host => patch({ host })} />
      <PortField value={settings.port} disabled={disabled} onChange={port => patch({ port })} />
      <div className="field-wide">
        <AddressField label={t("gps.source")} value={settings.source_ip} addresses={addresses.source}
          automatic={t("drones.auto")} disabled={disabled} onChange={source_ip => patch({ source_ip })} />
      </div>
    </ConnectionSection>
  );
}
