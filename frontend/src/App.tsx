import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button, Spin } from "antd";
import { Window } from "@wailsio/runtime";
import { SetLanguage } from "../bindings/virtual-device-ui/app";
import { getCurrentLanguage } from "./i18n";
import { useSimulator } from "./hooks/useSimulator";
import ErrorMessage from "./components/ErrorMessage";
import ExitConfirmation from "./components/ExitConfirmation";
import SimulationHome from "./components/SimulationHome";
import type { SceneState } from "./components/SceneSelector";
import TitleBar from "./components/TitleBar";
import "./App.css";

export default function App() {
  const { t, i18n } = useTranslation();
  const simulator = useSimulator();
  const { cfg, initial, status, issue, showError } = simulator;
  const [scene, setScene] = useState<SceneState | null>(null);
  const currentScene = useMemo(() => scene ?? (initial && {
    name: initial.scene, baseline: initial.dirty ? null : JSON.stringify(initial.config),
  }), [scene, initial]);

  useEffect(() => {
    document.title = t("app.title");
    document.documentElement.lang = i18n.language;
    void Window.SetTitle(document.title).catch((cause) => console.error(cause));
    void SetLanguage(getCurrentLanguage()).catch((cause) => console.error(cause));
  }, [i18n.language, t]);

  const loading = <div className="loading" role="status"><Spin size="small" />{t("app.loading")}</div>;
  if (!cfg || !status || !currentScene) {
    if (!issue) return <div className="editor-shell"><TitleBar compact>{t("app.title")}</TitleBar>{loading}</div>;
    return (
      <div className="editor-shell">
        <TitleBar compact>{t("app.title")}</TitleBar>
        <div className="loading" role="alert">
          <div className="surface">
            <ErrorMessage error={issue.cause} messageKey={issue.messageKey} />
            <p>{t("workspace.checkDesktop")}</p>
            <Button onClick={simulator.retry}>{t("workspace.retry")}</Button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <>
      <ExitConfirmation flush={simulator.currentConfig} onError={showError} />
      <SimulationHome cfg={cfg} status={status} simulator={simulator}
        scene={currentScene} onSceneChange={setScene} />
    </>
  );
}
