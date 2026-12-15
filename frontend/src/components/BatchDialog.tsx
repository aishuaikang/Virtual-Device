import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button, Checkbox } from "antd";
import { DEVICES, batchSelection, deviceEnabled, deviceEndpoint, isSimulation, moduleStatus } from "../devices";
import type { config, engine } from "../models";
import Modal from "./Modal";
import Icon from "./Icon";

export default function BatchDialog({ cfg, status, onClose, onApply }: {
  cfg: config.Config;
  status: engine.Status;
  onClose: () => void;
  onApply: (next: config.Config) => void;
}) {
  const { t } = useTranslation();
  const [selection, setSelection] = useState(() =>
    new Set(DEVICES.filter(({ id }) => deviceEnabled(cfg, id)).map(({ id }) => id)),
  );
  const { available, count, next } = batchSelection(cfg, status, selection);
  const all = count === available.length;

  return (
    <Modal title={t("workspace.batch")} onClose={onClose} wide>
      <div className="dialog-body">
        <div className="batch-heading">
          <p>{t("workspace.batchHint")}</p>
          {!!available.length && (
            <Button type="link" onClick={() => setSelection(new Set(all ? [] : available))}>
              {t(all ? "workspace.clearAll" : "workspace.selectAll")}
            </Button>
          )}
        </div>
        <div className="batch-list">
          {DEVICES.map(({ id, icon }) => {
            const label = t(isSimulation(id) ? `workspace.${id}` : `devices.${id}`);
            const running = !!moduleStatus(status, id)?.running;
            const selectable = available.includes(id);
            const endpoint = deviceEndpoint(cfg, id);
            return (
              <Checkbox key={id} aria-label={label} disabled={!selectable} checked={running || (selectable && selection.has(id))}
                onChange={(event) => {
                  const updated = new Set(selection);
                  if (event.target.checked) updated.add(id);
                  else updated.delete(id);
                  setSelection(updated);
                }}>
                <Icon name={icon} />
                <span>
                  {label}
                  {!selectable && !running ? (
                    <><br /><small>{t("workspace.noneEnabled")}</small></>
                  ) : <code title={endpoint}>{endpoint}</code>}
                </span>
                {running && <em>{t("app.running")}</em>}
              </Checkbox>
            );
          })}
        </div>
      </div>
      <footer className="dialog-actions">
        <Button onClick={onClose}>{t("app.cancel")}</Button>
        <Button type="primary" disabled={!count} onClick={() => onApply(next)}>
          {t("workspace.applySelection")} ({count})
        </Button>
      </footer>
    </Modal>
  );
}
