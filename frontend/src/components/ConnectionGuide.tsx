import { useTranslation } from "react-i18next";
import type { config } from "../models";
import { deviceEndpoint, detections, type DeviceId } from "../devices";
import Icon from "./Icon";

export default function ConnectionGuide({ cfg, device, localIPs }: {
  cfg: config.Config;
  device: DeviceId;
  localIPs: string[];
}) {
  const { t } = useTranslation();
  const isUDPServer = device === "detection" || (device === "analysis" && cfg.analysis.transport === "udp_server");
  const isClient = device === "gps" || device === "dhyp" || "hosts" in cfg[device];
  const direction = isUDPServer ? "udp" : isClient ? "client" : "server";
  const role = isUDPServer ? "UDP Server" : device === "dhyp" ? "UDP Client" : isClient ? "TCP Client" : "TCP Server";
  const endpoints = deviceEndpoint(cfg, device);
  const showIPs = device === "detection"
    ? detections(cfg).some((item) => item.enabled && item.host === "0.0.0.0")
    : direction !== "client" && endpoints.startsWith("0.0.0.0:");

  return (
    <details className="connection-guide">
      <summary>
        <span className="connection-icon"><Icon name="network" width={19} height={19} /></span>
        <strong>{role}{device === "directional_narrowband_defense" && " · Modbus TCP"}</strong>
        <span className="connection-direction">{t(`connection.${direction}Direction`)}</span>
        <span className="guide-action">{t("workspace.details")}<Icon name="chevron" /></span>
      </summary>
      <div className="connection-body">
        <p>{t(device === "dhyp" ? "connection.dhypHint" : `connection.${direction}Hint`)}</p>
        <div className="endpoint-list">
          <span>{t(direction === "client" ? "connection.platformEndpoint" : "connection.listenEndpoint")}</span>
          <code>{endpoints || "—"}</code>
        </div>
        {direction !== "client" && <p>{t("connection.listenHint")}</p>}
        {showIPs && localIPs.length > 0 && <p>{t("connection.localIPs", { ips: localIPs.join(", ") })}</p>}
        {device === "precision_df" && <p>{t("connection.precisionHint")}</p>}
      </div>
    </details>
  );
}
