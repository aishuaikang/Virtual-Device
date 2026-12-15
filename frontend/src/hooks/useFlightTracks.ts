import { useEffect, useRef, useState } from "react";
import { GetFlightTracks } from "../../bindings/virtual-device-ui/app";
import { flightCursors, mergeFlights, type History } from "../flightTracks";

export function useFlightTracks(ids: string[], speed: number) {
  const [history, setHistory] = useState<History>({});
  const [error, setError] = useState(false);
  const [loading, setLoading] = useState(true);
  const cache = useRef<History>({});
  const key = JSON.stringify(ids);
  const interval = Math.max(125, Math.floor(550 / speed));

  useEffect(() => {
    const visible: string[] = JSON.parse(key);
    let timer: number;
    let cancelled = false;
    const update = (points: History) => {
      cache.current = mergeFlights(visible, cache.current, points, Date.now());
      setHistory(cache.current);
    };
    setLoading(visible.length > 0);
    setError(false);
    update({});
    const poll = async () => {
      timer = 0;
      try {
        const result = await GetFlightTracks(flightCursors(visible, cache.current));
        if (cancelled) return;
        if (Object.keys(result).length) update(result);
        setError(false);
      } catch {
        if (cancelled) return;
        update({});
        setError(true);
      }
      setLoading(false);
      timer = window.setTimeout(poll, document.hidden ? 4000 : interval);
    };
    const resume = () => {
      if (!document.hidden && timer && visible.length) {
        window.clearTimeout(timer);
        timer = 0;
        void poll();
      }
    };
    document.addEventListener("visibilitychange", resume);
    if (visible.length) void poll();
    return () => {
      cancelled = true;
      document.removeEventListener("visibilitychange", resume);
      window.clearTimeout(timer);
    };
  }, [key, interval]);

  return { history, loading, error };
}
