import { useEffect, useRef, useState } from "react";
import { Button, Dropdown } from "antd";
import { useTranslation } from "react-i18next";
import { AVAILABLE_LANGUAGES, LANGUAGE_LABELS, changeLanguage, getCurrentLanguage } from "../i18n";
import type { useSimulator } from "../hooks/useSimulator";
import type { config, engine } from "../models";
import Brand from "./Brand";
import ErrorMessage from "./ErrorMessage";
import Icon from "./Icon";
import SceneSelector, { type SceneState } from "./SceneSelector";
import TitleBar from "./TitleBar";

interface Props {
  cfg: config.Config;
  status: engine.Status;
  scene: SceneState;
  simulator: ReturnType<typeof useSimulator>;
  onSceneChange: (next: SceneState) => void;
  onBusy: (busy: boolean) => void;
  locked: boolean;
  enabledCount: number;
  onBatch: () => void;
}

export default function HomeToolbar({ cfg, status, scene, simulator, onSceneChange, onBusy, locked, enabledCount, onBatch }: Props) {
  const { t } = useTranslation();
  const languageButton = useRef<HTMLButtonElement>(null);
  const [notice, setNotice] = useState<{ message: string; type: "success" | "error" } | null>(null);
  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 3000);
    return () => window.clearTimeout(timer);
  }, [notice]);
  const language = getCurrentLanguage();

  return (
    <>
      <TitleBar>
        <div className="home-toolbar">
          <Brand />
          <SceneSelector currentCfg={cfg} getCurrentConfig={simulator.currentConfig}
            scene={scene} onSceneChange={onSceneChange} onBusy={onBusy}
            discardDraft={simulator.discardDraft} onLoad={simulator.loadConfig}
            onToast={(message, type) => setNotice({ message, type })} running={status.running} locked={locked} />
          <div className="home-tools">
            <Button className="batch-button" type="text" disabled={locked || status.running}
              title={t("workspace.batch")} aria-label={t("workspace.batch")} onClick={onBatch}>
              <Icon name="list" width={18} height={18} /><span>{t("workspace.batch")}</span>
              <span className="count">{enabledCount}</span>
            </Button>
            {AVAILABLE_LANGUAGES.length > 1 && (
              <Dropdown trigger={["click"]} placement="bottomRight" autoFocus menu={{
                selectable: true, selectedKeys: [language],
                items: AVAILABLE_LANGUAGES.map(value => ({
                  key: value, label: LANGUAGE_LABELS[value],
                  onClick: ({ domEvent }) => {
                    domEvent.preventDefault();
                    void changeLanguage(value);
                    languageButton.current?.focus();
                  },
                })),
              }}>
                <button ref={languageButton} type="button" className="language-button" aria-haspopup="menu"
                  title={t("app.language")} aria-label={t("app.language")}>
                  <Icon name="globe" /><span>{LANGUAGE_LABELS[language]}</span>
                  <Icon name="chevron" width={13} height={13} />
                </button>
              </Dropdown>
            )}
          </div>
        </div>
      </TitleBar>
      {notice && (
        <div className={`notice notice-${notice.type}`} role={notice.type === "error" ? "alert" : "status"}>
          {notice.type === "error" ? <ErrorMessage error={notice.message} messageKey="errors.scene" /> : t(notice.message)}
        </div>
      )}
    </>
  );
}
