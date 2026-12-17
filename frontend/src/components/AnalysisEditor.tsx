import { Segmented } from "antd";
import { useTranslation } from "react-i18next";
import type { AddressOptions } from "../addresses";
import type { config } from "../models";
import AddressField, { HostsField } from "./AddressField";
import { Advanced, NumberField, TextField } from "./ConfigFields";
import ConfigSection, { ConnectionSection, PortField } from "./ConfigSection";

interface Props {
  settings: config.AnalysisConfig;
  addresses: AddressOptions;
  patch: (value: Partial<config.AnalysisConfig>) => void;
  disabled: boolean;
}

export default function AnalysisEditor({ settings, addresses, patch, disabled }: Props) {
  const { t } = useTranslation();
  const isUDP = settings.transport === "udp_server";

  return (
    <>
      <ConnectionSection actions={
        <Segmented aria-label={t("config.transport")} value={isUDP ? "udp_server" : "tcp_client"}
          onChange={(transport) => patch({ transport })} disabled={disabled}
          options={[{ value: "tcp_client", label: "TCP Client" }, { value: "udp_server", label: "UDP Server" }]} />
      }>
        {isUDP ? (
          <AddressField label={t("config.listenHost")} value={settings.listen_host}
            onChange={listen_host => patch({ listen_host })} addresses={addresses.listen} disabled={disabled} />
        ) : (
          <HostsField value={settings.hosts} addresses={addresses.platform} onChange={hosts => patch({ hosts })} disabled={disabled} />
        )}
        <PortField value={settings.port} disabled={disabled} onChange={port => patch({ port })} />
      </ConnectionSection>
      <ConfigSection icon="settings" title={t("config.parameters")}>
        <div className="form-grid">
          <TextField label={t("config.analysisDeviceIDs")} value={settings.deviceID} placeholder="3000,3001"
            onChange={value => patch({ deviceID: value.replace(/，/g, ",") })} disabled={disabled} />
          <NumberField label={t("config.droneCount")} value={settings.drone_count}
            onChange={drone_count => patch({ drone_count })} min={0} disabled={disabled} />
        </div>
        <Advanced>
          <NumberField label={t("config.emptyPacketProb")} value={settings.empty_packet_probability}
            onChange={empty_packet_probability => patch({ empty_packet_probability })} min={0} max={100} disabled={disabled} />
          <NumberField label={t("config.rebootOfflineSeconds")} value={settings.reboot_offline_seconds}
            onChange={reboot_offline_seconds => patch({ reboot_offline_seconds })} min={1} disabled={disabled} />
        </Advanced>
      </ConfigSection>
    </>
  );
}
