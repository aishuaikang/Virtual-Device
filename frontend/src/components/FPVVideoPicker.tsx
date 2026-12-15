import { useId, useLayoutEffect, useRef, useState } from "react";
import { Button } from "antd";
import { useTranslation } from "react-i18next";
import { SelectFPVVideo } from "../../bindings/virtual-device-ui/app";
import { activeFPVPreset, FPV_PRESETS, type FPVVideoSource } from "../fpvVideo";
import ErrorMessage from "./ErrorMessage";
import Icon from "./Icon";

interface Props {
  source: FPVVideoSource;
  disabled: boolean;
  live: boolean;
  onChange: (value: Partial<FPVVideoSource>) => void;
}

export default function FPVVideoPicker({ source, disabled, live, onChange }: Props) {
  const { t } = useTranslation();
  const radioGroup = useId();
  const file = source.video_file;
  const selected = activeFPVPreset(source);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ messageKey: string; cause: unknown } | null>(null);
  const editor = useRef<{ file: string; onChange: Props["onChange"] } | null>(null);

  // The native dialog can outlive the editor or another change to the draft.
  useLayoutEffect(() => {
    editor.current = disabled ? null : { file, onChange };
    return () => { editor.current = null; };
  }, [file, disabled, onChange]);

  const choose = async () => {
    if (busy || disabled) return;
    setBusy(true);
    setError(null);
    try {
      const next = await SelectFPVVideo(file, t("fpv.choose"));
      if (next && next !== file && editor.current?.file === file) editor.current.onChange({ video_file: next });
    } catch (cause) {
      if (editor.current?.file === file) setError({ messageKey: "fpv.pickFailed", cause });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fpv-video">
      <div className="fpv-source">
        <span className="fpv-file" title={file || undefined}>
          <Icon name="video" /><span>{file ? file.split(/[\\/]/).pop() || file : t("fpv.builtIn")}</span>
        </span>
        <Button disabled={disabled || busy} loading={busy} onClick={() => void choose()}>
          <Icon name="folder" />{t("fpv.choose")}
        </Button>
        {file && <Button type="link" disabled={disabled || busy}
          onClick={() => { setError(null); onChange({ video_file: "" }); }}>{t("fpv.restore")}</Button>}
      </div>
      <div className="fpv-presets" role="radiogroup" aria-label={t("fpv.builtIn")}>
        {FPV_PRESETS.map((preset) => (
          <label key={preset.id} className="fpv-preset">
            <input type="radio" className="sr-only" name={radioGroup} value={preset.id}
              aria-label={t("fpv." + preset.id)}
              checked={selected === preset} disabled={busy || (disabled && !live)}
              onChange={() => {
                setError(null);
                onChange({ video_preset: preset.id, video_file: "" });
              }} />
            <span className="fpv-thumb">
              <img src={preset.thumbnail} alt="" draggable={false} />
              {t("fpv." + preset.id)}
              {selected === preset && <Icon name="check" width={21} height={21} />}
            </span>
          </label>
        ))}
      </div>
      {!disabled && <p className="subtle-hint">{t("fpv.formats")}</p>}
      {error && <div className="inline-error" role="alert">
        <ErrorMessage error={error.cause} messageKey={error.messageKey} />
      </div>}
    </div>
  );
}
