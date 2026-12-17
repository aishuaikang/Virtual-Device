import { useTranslation } from "react-i18next";
import { isSimulation, moduleStatus, type DeviceId, type Panel } from "../devices";
import { useAddresses } from "../hooks/useAddresses";
import type { config, engine } from "../models";
import ConfigEditor from "./ConfigEditor";
import DeviceTelemetry from "./DeviceTelemetry";
import Icon from "./Icon";
import TargetEditor from "./TargetEditor";

interface Props {
  cfg: config.Config;
  status: engine.Status;
  device: DeviceId;
  panel: Panel;
  locked: boolean;
  applyConfig: (next: config.Config) => void;
  onPanel: (panel: Panel) => void;
}

export default function ModuleEditor({ cfg, status, device, panel, locked, applyConfig, onPanel }: Props) {
  const { t } = useTranslation();
  const addresses = useAddresses(cfg, device);
  const running = !!moduleStatus(status, device)?.running;
  const live = running && !locked;
  const hint = device === "detection" && panel === "settings" && cfg.joint_direction.enabled
    ? "joint.runtimeEditable" : device === "omnidirectional_defense"
      ? "omnidirectionalDefense.runtimeEditable" : "workspace.readOnly";
  const timingLocked = status.modules.some(item => item.running &&
    (item.name === "fpv" || item.name === "omnidirectional_defense"));

  return (
    <div className="panel-stack">
      {running && device !== "gps" && (
        <p className="read-only"><Icon name="info" />{t(hint)}</p>
      )}
      {isSimulation(device) && panel === "targets" ? (
        <TargetEditor mode={device} scene={cfg} disabled={running || locked}
          applyConfig={applyConfig} onDevices={() => onPanel("settings")} />
      ) : (
        <>
          {running && device !== "gps" && device !== "dhyp" && <DeviceTelemetry device={device} status={status} />}
          <ConfigEditor cfg={cfg} device={device} addresses={addresses} status={status} onChange={applyConfig}
            disabled={running || locked} live={live} timingLocked={timingLocked} />
        </>
      )}
    </div>
  );
}
