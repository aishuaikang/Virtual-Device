import { Segmented } from "antd";
import { useTranslation } from "react-i18next";
import Icon from "./Icon";
import type { config } from "../models";
import { Advanced, HostsField, NumberField, TextField } from "./ConfigFields";

interface Props {
  settings: config.AnalysisConfig;
  addresses: string[];
  patch: (value: Partial<config.AnalysisConfig>) => void;
  disabled: boolean;
}

export default function AnalysisEditor({ settings, addresses, patch, disabled }: Props) {
  const { t } = useTranslation();
  const isUDP = settings.transport === "udp_server";

  return (
    <section className="surface module-editor analysis-connection">
      <header className="section-heading">
        <h2><Icon name="network" />{t("workspace.transport")}</h2>
        <Segmented aria-label={t("config.transport")} value={isUDP ? "udp_server" : "tcp_client"}
          onChange={(transport) => patch({ transport })} disabled={disabled}
          options={[{ value: "tcp_client", label: "TCP Client" }, { value: "udp_server", label: "UDP Server" }]} />
      </header>
      <div className="form-grid">
        {isUDP ? (
          <TextField label={t("config.listenHost")} value={settings.listen_host}
            onChange={(listen_host) => patch({ listen_host })} options={addresses} disabled={disabled} />
        ) : (
          <HostsField value={settings.hosts} onChange={(hosts) => patch({ hosts })} disabled={disabled} />
        )}
        <NumberField label={t("config.port")} value={settings.port}
          onChange={(port) => patch({ port })} min={1} max={65535} disabled={disabled} />
        <TextField label={t("config.analysisDeviceIDs")} value={settings.deviceID} placeholder="3000,3001"
          onChange={(value) => patch({ deviceID: value.replace(/，/g, ",") })} disabled={disabled} />
        <NumberField label={t("config.droneCount")} value={settings.drone_count}
          onChange={(drone_count) => patch({ drone_count })} min={0} disabled={disabled} />
      </div>
      <Advanced>
        <NumberField label={t("config.emptyPacketProb")} value={settings.empty_packet_probability}
          onChange={(empty_packet_probability) => patch({ empty_packet_probability })} min={0} max={100} disabled={disabled} />
        <NumberField label={t("config.rebootOfflineSeconds")} value={settings.reboot_offline_seconds}
          onChange={(reboot_offline_seconds) => patch({ reboot_offline_seconds })} min={1} disabled={disabled} />
      </Advanced>
    </section>
  );
}
