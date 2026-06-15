import { useEffect, useRef, useState } from "react";

export interface StreamStatus {
  connected: boolean;
  error?: string;
  done?: boolean;
}

/**
 * Subscribes to a server-sent-events endpoint, invoking onItem for each named
 * event payload. Reconnects are left to the caller (deps change restarts it).
 */
export function useSSE<T>(
  url: string | null,
  eventName: string,
  onItem: (item: T) => void,
  deps: unknown[] = [],
): StreamStatus {
  const [status, setStatus] = useState<StreamStatus>({ connected: false });
  const handler = useRef(onItem);
  handler.current = onItem;

  useEffect(() => {
    if (!url) return;
    setStatus({ connected: false });
    const es = new EventSource(url);
    es.onopen = () => setStatus({ connected: true });
    es.addEventListener(eventName, (ev) => {
      try {
        handler.current(JSON.parse((ev as MessageEvent).data) as T);
      } catch {
        // ignore malformed frames
      }
    });
    es.addEventListener("error", (ev) => {
      // server-side error frame (has data) vs transport error
      const me = ev as MessageEvent;
      if (typeof me.data === "string") {
        try {
          const e = JSON.parse(me.data) as { message?: string };
          setStatus({ connected: false, error: e.message ?? "stream error" });
          es.close();
          return;
        } catch {
          // fall through
        }
      }
      setStatus((s) => ({ ...s, connected: false }));
    });
    es.addEventListener("end", () => {
      setStatus({ connected: false, done: true });
      es.close();
    });
    return () => {
      es.close();
      setStatus({ connected: false });
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url, eventName, ...deps]);

  return status;
}
