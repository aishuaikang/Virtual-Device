import { useCallback, useEffect, useRef, useState } from "react";
import { App as api, type EditorState } from "../../bindings/virtual-device-ui";
import type { config } from "../models";
import { useRuntimeStatus } from "./useRuntimeStatus";
import { draftQueue } from "./draftQueue";

type Issue = { cause: unknown; messageKey: string };
type Action = "starting" | "stopping";

export function useSimulator() {
  const [initial, setInitial] = useState<EditorState | null>(null);
  const [cfg, setCfg] = useState<config.Config | null>(null);
  const { status, refreshStatus, pollError, clearPollError } = useRuntimeStatus();
  const [action, setAction] = useState<Action | null>(null);
  const [issue, setIssue] = useState<Issue | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [sceneRevision, setSceneRevision] = useState(0);
  const [queue] = useState(() => draftQueue<config.Config>(api.SyncCurrentConfig));
  const latest = useRef<config.Config | null>(null);
  const executing = useRef(false);

  const showError = useCallback((cause: unknown, messageKey = "errors.syncConfig") => {
    setIssue({ cause, messageKey });
  }, []);

  useEffect(() => {
    let cancelled = false;
    setIssue(null);
    api.GetEditorState().then((editor) => {
      if (cancelled) return;
      latest.current = editor.config;
      setInitial(editor);
      setCfg(editor.config);
    }).catch((cause) => {
      if (!cancelled) showError(cause, "errors.loadConfig");
    });
    return () => { cancelled = true; };
  }, [attempt, showError]);

  const applyConfig = useCallback((next: config.Config) => {
    latest.current = next;
    setCfg(next);
    setIssue(null);
    void queue.enqueue(next).catch((cause) => {
      if (latest.current === next) showError(cause);
    });
  }, [queue, showError]);

  const currentConfig = useCallback(async () => {
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    await Promise.resolve();
    try {
      await queue.flush();
    } catch (error) {
      // Retry only the most recent draft after a failed write.
      if (!latest.current) throw error;
      await queue.enqueue(latest.current);
      await queue.flush();
      setIssue((issue) => issue?.messageKey === "errors.syncConfig" ? null : issue);
    }
    return latest.current;
  }, [queue]);

  const loadConfig = (next: config.Config) => {
    // LoadScene has already replaced the backend draft.
    queue.reset();
    latest.current = next;
    setCfg(next);
    setIssue(null);
    setSceneRevision((value) => value + 1);
  };

  const run = async (start: boolean, scope: "scene" | "fpv" | "dhyp" = "scene") => {
    if (executing.current || !latest.current) return false;
    executing.current = true;
    setAction(start ? "starting" : "stopping");
    setIssue(null);
    try {
      if (start) {
        const current = await currentConfig();
        if (!current) return false;
        if (scope !== "scene") await api.StartModule(scope, current);
        else await api.StartEngine(current);
      } else if (scope !== "scene") {
        await api.StopModule(scope);
      } else {
        await api.StopEngine();
      }
      return true;
    } catch (cause) {
      const message = scope === "fpv" ? (start ? "fpv.startFailed" : "fpv.stopFailed")
        : (start ? "errors.start" : "errors.stop");
      showError(cause, message);
      return false;
    } finally {
      await refreshStatus();
      executing.current = false;
      setAction(null);
    }
  };

  return {
    initial, cfg, status, action, sceneRevision, issue: issue ?? pollError,
    run, refreshStatus, showError, applyConfig, loadConfig, currentConfig,
    discardDraft: () => queue.flush(true),
    retry: () => setAttempt((n) => n + 1),
    dismissIssue: () => { setIssue(null); clearPollError(); },
  };
}
