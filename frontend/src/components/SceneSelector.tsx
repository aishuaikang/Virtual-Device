import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button, Select } from "antd";
import {
  DeleteScene,
  ExportScene,
  GetEditorState,
  ImportScene,
  ListScenes,
  LoadScene,
  RenameScene,
  SaveScene,
} from "../../bindings/virtual-device-ui/app";
import { config } from "../models";
import { ClearableTextInput } from "./ClearableInput";
import Icon from "./Icon";
import Modal from "./Modal";
import ErrorMessage from "./ErrorMessage";

export type SceneState = { name: string; baseline: string | null };

interface Props {
  currentCfg: config.Config;
  scene: SceneState;
  onSceneChange: (next: SceneState) => void;
  locked: boolean;
  onBusy: (busy: boolean) => void;
  discardDraft: () => Promise<void>;
  getCurrentConfig: () => Promise<config.Config | null>;
  onLoad: (cfg: config.Config) => void;
  onToast: (message: string, type: "success" | "error") => void;
  running: boolean;
}

export default function SceneSelector({
  currentCfg, scene, onSceneChange, locked, onBusy, discardDraft,
  getCurrentConfig,
  onLoad,
  onToast,
  running,
}: Props) {
  const { t } = useTranslation();
  const [scenes, setScenes] = useState<string[]>([]);
  const selected = scene.name;
  const [dialog, setDialog] = useState<
    "save" | "manage" | "rename" | "delete" | "switch" | "replace" | null
  >(null);
  const [name, setName] = useState("");
  const [subject, setSubject] = useState("");
  const [busy, setBusy] = useState(false);
  const [operationError, setOperationError] = useState("");
  const dialogBody = useRef<HTMLDivElement>(null);
  const dirty = useMemo(() => JSON.stringify(currentCfg) !== scene.baseline, [currentCfg, scene.baseline]);

  const refresh = async () => setScenes((await ListScenes()) ?? []);
  useEffect(() => {
    void refresh().catch((error) => onToast(String(error), "error"));
  }, []);
  useEffect(() => setOperationError(""), [dialog]);
  useEffect(() => {
    const body = dialogBody.current;
    // A change from rename/delete back to the list replaces the focused button.
    // Keep Escape and Tab inside the existing dialog without a global shortcut.
    if (!body || busy || locked || body.contains(document.activeElement)) return;
    const target = body.querySelector<HTMLElement>("input:enabled, .scene-name.is-current:enabled")
      ?? body.querySelector<HTMLElement>(".dialog-actions button:enabled:not(.ant-btn-dangerous)");
    target?.focus();
  }, [dialog, busy, locked]);

  const perform = async (operation: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    onBusy(true);
    setOperationError("");
    try {
      await operation();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      if (!/^(?:cancel(?:led|ed)?|已取消)$/i.test(message.trim())) {
        if (dialog) setOperationError(message);
        else onToast(message, "error");
      }
    } finally {
      setBusy(false);
      onBusy(false);
    }
  };

  const applyScene = (value: config.Config, sceneName: string) => {
    const next = new config.Config(value);
    onSceneChange({ name: sceneName, baseline: JSON.stringify(next) });
    onLoad(next);
    setDialog(null);
  };

  const load = async (sceneName: string) => {
    if (running || locked) return;
    await discardDraft();
    const next = await LoadScene(sceneName);
    applyScene(next, sceneName);
  };

  const requestLoad = (sceneName: string) => {
    if (running || locked || busy) return;
    if (dirty) {
      setSubject(sceneName);
      setDialog("switch");
    } else void perform(() => load(sceneName));
  };

  const save = async (overwrite = false) => {
    if (locked || !name.trim()) return;
    if (!overwrite) {
      const latestScenes = (await ListScenes()) ?? [];
      setScenes(latestScenes);
      if (latestScenes.includes(name.trim())) {
        setDialog("replace");
        return;
      }
    }
    const latest = await getCurrentConfig();
    if (!latest) return;
    await SaveScene(name.trim(), latest, overwrite);
    onSceneChange({ name: name.trim(), baseline: JSON.stringify(latest) });
    await refresh();
    setDialog(null);
    onToast("scene.saved", "success");
  };

  const importScene = async () => {
    if (running) return;
    const imported = await ImportScene();
    if (!imported) return;
    await refresh();
    if (dirty) {
      setSubject(imported);
      setDialog("switch");
    } else await load(imported);
  };

  const rename = async () => {
    if (running || !name.trim()) return;
    await RenameScene(subject, name.trim());
    if (selected === subject) onSceneChange({ ...scene, name: name.trim() });
    await refresh();
    setDialog("manage");
  };

  const remove = async () => {
    if (running) return;
    if (selected === subject) await getCurrentConfig();
    await DeleteScene(subject);
    if (selected === subject) {
      const editor = await GetEditorState();
      onSceneChange({ name: editor.scene, baseline: editor.dirty ? null : JSON.stringify(editor.config) });
      onLoad(editor.config);
    }
    await refresh();
    setDialog("manage");
  };

  const close = () => {
    if (!busy) setDialog(null);
  };
  const titles = {
    save: t("scene.save"),
    manage: t("scene.manage"),
    rename: t("scene.rename"),
    delete: t("scene.delete"),
    switch: t("scene.switch"),
    replace: t("scene.replace"),
  };

  return (
    <div className="scene-selector" data-dirty={dirty || undefined} title={running ? t("workspace.switchLocked") : undefined}>
      <Select
        className="scene-select"
        popupMatchSelectWidth={240}
        prefix={<Icon name="folder" />}
        aria-label={t("scene.label")}
        value={selected}
        disabled={running || locked || busy}
        onSelect={(value) => { if (value !== selected || dirty) requestLoad(value); }}
        options={[{ value: "", label: `${t("scene.default")}${dirty && selected === "" ? " *" : ""}` },
          ...scenes.map((scene) => ({ value: scene, label: `${scene}${dirty && selected === scene ? " *" : ""}` })),
        ]}
      />
      <Button type="text"
        className="scene-save"
        title={dirty ? t("home.dirty") + " · " + t("scene.save") : t("scene.save")}
        aria-label={t("scene.save")}
        disabled={locked || busy}
        onClick={() => {
          setName(selected);
          setDialog("save");
        }}
      >
        <Icon name="save" /><span>{t("scene.save")}</span>
      </Button>
      <Button type="text"
        className="icon-button"
        title={t("scene.manage")}
        aria-label={t("scene.manage")}
        disabled={locked || busy}
        onClick={() =>
          void perform(async () => {
            await refresh();
            setDialog("manage");
          })
        }
      >
        <Icon name="more" />
      </Button>
      {dialog && (
        <Modal title={titles[dialog]} onClose={close}>
          <div ref={dialogBody}>
            {operationError && (
              <div className="dialog-error inline-error" role="alert">
                <ErrorMessage error={operationError} messageKey="errors.scene" />
              </div>
            )}
            {(dialog === "save" || dialog === "rename") && (
              <form
                onSubmit={(event) => {
                  event.preventDefault();
                  void perform(dialog === "save" ? () => save() : rename);
                }}
              >
                <div className="dialog-body">
                  <ClearableTextInput
                    autoFocus
                    value={name}
                    onValueChange={setName}
                    aria-label={t("scene.name")}
                    placeholder={t("scene.name")}
                    disabled={busy}
                    required
                  />
                </div>
                <footer className="dialog-actions">
                  <Button type="default"
                    htmlType="button"
                    className="button"
                    onClick={close}
                    disabled={busy}
                  >
                    {t("app.cancel")}
                  </Button>
                  <Button type="primary" htmlType="submit"
                    className="button button-primary"
                    disabled={busy || !name.trim()}
                  >
                    {t(dialog === "save" ? "scene.save" : "app.confirm")}
                  </Button>
                </footer>
              </form>
            )}
            {dialog === "manage" && (
              <>
                <div className="scene-list dialog-body">
                  <div className="scene-row">
                    <Button type="text"
                      className={`scene-name${selected === "" ? " is-current" : ""}`}
                      disabled={running || locked || busy}
                      onClick={() => requestLoad("")}
                    >
                      {t("scene.default")}
                    </Button>
                  </div>
                  {scenes.map((scene) => (
                    <div className="scene-row" key={scene}>
                      <Button type="text"
                        className={`scene-name${scene === selected ? " is-current" : ""}`}
                        disabled={running || locked || busy}
                        onClick={() => requestLoad(scene)}
                      >
                        {scene}
                      </Button>
                      <Button type="text"
                        className="button button-quiet"
                        disabled={running || locked || busy}
                        onClick={() => {
                          setSubject(scene);
                          setName(scene);
                          setDialog("rename");
                        }}
                      >
                        {t("scene.rename")}
                      </Button>
                      <Button type="text"
                        className="icon-button"
                        disabled={busy}
                        title={t("scene.export")}
                        aria-label={`${t("scene.export")} ${scene}`}
                        onClick={() =>
                          void perform(async () => {
                            await ExportScene(scene);
                          })
                        }
                      >
                        <Icon name="download" />
                      </Button>
                      <Button type="text" danger
                        className="icon-button danger"
                        disabled={running || locked || busy}
                        title={t("scene.delete")}
                        aria-label={`${t("scene.delete")} ${scene}`}
                        onClick={() => {
                          setSubject(scene);
                          setDialog("delete");
                        }}
                      >
                        <Icon name="trash" />
                      </Button>
                    </div>
                  ))}
                </div>
                <footer className="dialog-actions">
                  <Button type="default"
                    className="button"
                    disabled={running || locked || busy}
                    onClick={() => void perform(importScene)}
                  >
                    {t("scene.import")}
                  </Button>
                  <Button type="default" className="button" onClick={close} disabled={busy}>
                    {t("app.close")}
                  </Button>
                </footer>
              </>
            )}
            {(dialog === "delete" || dialog === "switch" || dialog === "replace") && (
              <>
                <div className="dialog-body">
                  <p>
                    {dialog === "delete"
                      ? t("scene.confirmDelete", { name: subject })
                      : dialog === "replace" ? t("scene.confirmReplace", { name: name.trim() }) : t("scene.confirmSwitch")}
                  </p>
                </div>
                <footer className="dialog-actions">
                  <Button type="default" className="button" onClick={() => dialog === "replace" ? setDialog("save") : close()} disabled={busy}>
                    {t("app.cancel")}
                  </Button>
                  <Button type="primary" danger={dialog === "delete"}
                    className={`button ${dialog === "delete" ? "button-danger" : "button-primary"}`}
                    disabled={busy || locked || (running && dialog !== "replace")}
                    onClick={() =>
                      void perform(
                        dialog === "delete" ? remove : dialog === "replace" ? () => save(true) : () => load(subject),
                      )
                    }
                  >
                    {t(dialog === "delete" ? "scene.delete" : dialog === "replace" ? "scene.replace" : "scene.switch")}
                  </Button>
                </footer>
              </>
            )}
          </div>
        </Modal>
      )}
    </div>
  );
}
