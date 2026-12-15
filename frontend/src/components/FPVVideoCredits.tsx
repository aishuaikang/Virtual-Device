import { useState, type MouseEvent } from "react";
import { Browser } from "@wailsio/runtime";
import { useTranslation } from "react-i18next";
import { FPV_PRESETS } from "../fpvVideo";
import ErrorMessage from "./ErrorMessage";
import Icon from "./Icon";

export default function FPVVideoCredits() {
  const { t } = useTranslation();
  const [error, setError] = useState<unknown>(null);
  const open = (event: MouseEvent<HTMLAnchorElement>) => {
    event.preventDefault();
    setError(null);
    void Browser.OpenURL(event.currentTarget.href).catch(setError);
  };

  return (
    <details className="fpv-disclosure">
      <summary><Icon name="chevron" />{t("fpv.sources")}</summary>
      <div className="fpv-credits">
        {FPV_PRESETS.map(({ id, author, title, videoID }) => (
          <p key={id}>
            {t("fpv." + id)} · {author} ·{" "}
            <a href={`https://www.youtube.com/watch?v=${videoID}`} onClick={open}>{title}</a>
          </p>
        ))}
        <p>{t("fpv.excerpt")} · <a href="https://creativecommons.org/licenses/by/3.0/" onClick={open}>CC BY 3.0</a></p>
        {!!error && <div role="alert" className="inline-error"><ErrorMessage error={error} messageKey="fpv.linkFailed" /></div>}
      </div>
    </details>
  );
}
