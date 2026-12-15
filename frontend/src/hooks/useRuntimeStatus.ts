import { useCallback, useEffect, useRef, useState } from "react";
import { GetStatus } from "../../bindings/virtual-device-ui/app";
import type { engine } from "../models";

// A monitor window observes the same sessions without touching editor drafts.
export function useRuntimeStatus() {
  const [status, setStatus] = useState<engine.Status | null>(null);
  const [pollError, setPollError] = useState<{ cause: unknown; messageKey: string } | null>(null);
  const request = useRef(0);

  const refreshStatus = useCallback(async () => {
    const id = ++request.current;
    try {
      const value = await GetStatus();
      if (id === request.current) {
        setStatus(value);
        setPollError(null);
      }
    } catch (cause) {
      if (id === request.current) setPollError({ cause, messageKey: "errors.status" });
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    let timer: number;
    const poll = async () => {
      await refreshStatus();
      if (!cancelled) timer = window.setTimeout(poll, document.hidden ? 3500 : 900);
    };
    const visible = () => { if (!document.hidden) void refreshStatus(); };
    document.addEventListener("visibilitychange", visible);
    void poll();
    return () => {
      cancelled = true;
      request.current++;
      document.removeEventListener("visibilitychange", visible);
      window.clearTimeout(timer);
    };
  }, [refreshStatus]);
  return { status, refreshStatus, pollError, clearPollError: () => setPollError(null) };
}
