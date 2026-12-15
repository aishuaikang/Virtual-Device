import { useEffect, useState } from "react";
import { Events, Window } from "@wailsio/runtime";
import { Spin } from "antd";
import { useTranslation } from "react-i18next";
import { TracksMode } from "../../bindings/events";
import { TracksWindowReady } from "../../bindings/virtual-device-ui/app";
import { useRuntimeStatus } from "../hooks/useRuntimeStatus";
import ErrorMessage from "./ErrorMessage";
import FPVAddress from "./FPVAddress";
import Icon from "./Icon";
import LiveResults from "./LiveResults";
import { compactFPVURL, modeFrom } from "../monitorModes";
import ModeSwitch from "./ModeSwitch";
import TitleBar from "./TitleBar";

export default function TracksWindow() {
  const { t, i18n } = useTranslation();
  const [mode, setMode] = useState(() => modeFrom(new URLSearchParams(location.search).get("mode")));
  const { status, refreshStatus, pollError } = useRuntimeStatus();
  const fpvURL = status && compactFPVURL(status, mode);
  const name = t("monitor." + mode);

  useEffect(() => {
    const unbind = Events.On(TracksMode, ({ data }) => setMode(modeFrom(data)));
    void TracksWindowReady().catch(console.error);
    return unbind;
  }, []);

  useEffect(() => {
    document.documentElement.lang = i18n.language;
    document.title = [t("app.title"), t("monitor.title"), name].join(" · ");
    void Window.SetTitle(document.title).catch(console.error);
  }, [i18n.language, name, t]);

  return (
    <div className="home detached">
      <TitleBar>
        <div className="home-header">
          <h1 className="detached-name" id="simulator-page-title"><Icon name="activity" width={20} height={20} />{t("monitor.title")}</h1>
          <ModeSwitch mode={mode} status={status} onChange={setMode} />
        </div>
      </TitleBar>
      <main key={mode} className="home-main live">
        {pollError && <div className="error-banner" role="alert"><ErrorMessage error={pollError.cause} messageKey={pollError.messageKey} /></div>}
        {status ? (
          <div className="home-live">
            {fpvURL && <FPVAddress compact url={fpvURL} />}
            <LiveResults mode={mode} status={status} disabled={false} refreshStatus={refreshStatus} />
          </div>
        ) : <Spin />}
      </main>
    </div>
  );
}
