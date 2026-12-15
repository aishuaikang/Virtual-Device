import { useEffect, useState, type ReactNode } from "react";
import { System, Window } from "@wailsio/runtime";
import { useTranslation } from "react-i18next";
import Icon from "./Icon";

const mac = System.IsMac();

export default function TitleBar({ children, compact = false }: { children: ReactNode; compact?: boolean }) {
  const { t } = useTranslation();
  const [maximised, setMaximised] = useState(false);
  useEffect(() => {
    let alive = true;
    const readSize = () => void Window.IsMaximised().then((next) => {
      if (alive) setMaximised(next);
    }).catch(console.error);
    readSize();
    window.addEventListener("resize", readSize);
    return () => {
      alive = false;
      window.removeEventListener("resize", readSize);
    };
  }, []);

  const zoomTitle = t(maximised ? "window.restore" : "window.maximise");
  const zoom = () => void Window.ToggleMaximise().catch(console.error);
  const controls = (
    <div className="window-controls">
      <button type="button" className="window-min" onClick={() => void Window.Minimise().catch(console.error)}
        aria-label={t("window.minimise")} title={t("window.minimise")}><Icon name="minus" /></button>
      <button type="button" className="window-max" onClick={zoom} aria-label={zoomTitle} title={zoomTitle}>
        <Icon name={maximised ? "restore" : "maximise"} />
      </button>
      <button type="button" className="window-close" onClick={() => void Window.Close().catch(console.error)}
        aria-label={t("app.close")} title={t("app.close")}><Icon name="close" /></button>
    </div>
  );

  return (
    <header className={"titlebar " + (mac ? "mac" : "pc") + (compact ? " compact-title" : "")}
      onDoubleClick={(e) => {
        // On macOS Wails applies the system's title-bar double-click preference.
        if (!mac && getComputedStyle(e.target as Element).getPropertyValue("--wails-draggable").trim() === "drag") zoom();
      }}>
      {mac && controls}
      {children}
      {!mac && controls}
    </header>
  );
}
