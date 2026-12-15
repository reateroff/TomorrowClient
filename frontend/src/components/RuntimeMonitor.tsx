import { useEffect, useState } from "react";
import { RefreshCw, Download, Cpu } from "lucide-react";
import {
  GetConnections,
  GetRuntimeStats,
  GetGoroutineDump,
  CollectGarbage,
  ExportHeapProfile,
} from "../backend";
import type { Connections, RuntimeStats } from "../backend";
import { formatBytes, formatUptime } from "../format";
import { push } from "./Toasts";
const button =
  "no-drag flex items-center gap-1.5 rounded-lg border border-border bg-surface px-3 py-1.5 text-xs text-text-muted hover:text-text hover:bg-surface-2 disabled:opacity-40";
export function ConnectionsPanel({ hide = false }: { hide?: boolean }) {
  const [data, setData] = useState<Connections | null>(null),
    [error, setError] = useState("");
  useEffect(() => {
    if (hide) return;
    let alive = true;
    let timer: number;
    const run = async () => {
      try {
        const d = await GetConnections();
        if (alive) {
          setData(d);
          setError("");
        }
      } catch (e) {
        if (alive) setError(String(e));
      }
      if (alive) timer = window.setTimeout(run, 1000);
    };
    run();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [hide]);
  if (hide)
    return (
      <div className="flex flex-1 items-center justify-center p-5 text-xs text-text-faint">
        Соединения скрыты в демо-режиме
      </div>
    );
  return (
    <section className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3 p-5 text-center text-xs text-text-muted">
      <div className="font-mono text-text">↓ {formatBytes(data?.downloadTotal ?? 0)} · ↑ {formatBytes(data?.uploadTotal ?? 0)}</div>
      <p>Общий трафик туннеля. Для нативного TUN Xray детализация по приложениям пока недоступна.</p>
      {error && <p className="text-danger">{error}</p>}
    </section>
  );
}
export function DeveloperMonitor({ hide = false }: { hide?: boolean }) {
  const [stats, setStats] = useState<RuntimeStats | null>(null),
    [dump, setDump] = useState(""),
    [error, setError] = useState("");
  useEffect(() => {
    let alive = true;
    let timer: number;
    const run = async () => {
      try {
        const s = await GetRuntimeStats();
        if (alive) {
          setStats(s);
          setError("");
        }
      } catch (e) {
        if (alive) setError(String(e));
      }
      if (alive) timer = window.setTimeout(run, 2000);
    };
    run();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, []);
  const act = async (fn: () => Promise<unknown>, label: string) => {
    try {
      const r = await fn();
      push(label, "ok", { description: typeof r === "string" ? r : undefined });
    } catch (e) {
      push(String(e), "error");
    }
  };
  return (
    <section className="flex flex-col gap-3">
      <h3 className="flex items-center gap-2 text-sm">
        <Cpu size={16} />
        Runtime и профилирование
      </h3>
      {error && <p className="text-xs text-danger">{error}</p>}
      <div className="grid grid-cols-3 gap-2">
        {[
          ["Heap", formatBytes(stats?.heapBytes ?? 0)],
          ["Память Go", formatBytes(stats?.systemBytes ?? 0)],
          ["Goroutines", stats?.goroutines ?? 0],
          ["Heap objects", stats?.heapObjects ?? 0],
          ["GC cycles", stats?.gcCount ?? 0],
          ["GC pause", `${(stats?.gcPauseMs ?? 0).toFixed(1)} ms`],
        ].map(([k, v]) => (
          <div
            key={k}
            className="rounded-lg border border-border bg-surface p-3"
          >
            <div className="text-[11px] text-text-faint">{k}</div>
            <div className="font-mono text-sm">{v}</div>
          </div>
        ))}
      </div>
      <p className="text-xs text-text-muted">
        {stats?.goVersion} · PID {stats?.pid} · {stats?.cpus} CPU ·{" "}
        {formatUptime(
          Date.now() - (stats?.uptimeSeconds ?? 0) * 1000,
          Date.now(),
        )}
      </p>
      <div className="flex flex-wrap gap-2">
        <button
          className={button}
          onClick={() => act(CollectGarbage, "GC выполнен")}
        >
          <RefreshCw size={13} />
          Принудительный GC
        </button>
        <button
          className={button}
          onClick={() => act(ExportHeapProfile, "Heap profile сохранён")}
        >
          <Download size={13} />
          Heap pprof
        </button>
        <button
          className={button}
          disabled={hide}
          onClick={async () => {
            try {
              setDump(await GetGoroutineDump());
            } catch (e) {
              push(String(e), "error");
            }
          }}
        >
          Goroutine dump
        </button>
      </div>
      {dump && !hide && (
        <>
          <button
            className={button}
            onClick={() =>
              act(() => navigator.clipboard.writeText(dump), "Dump скопирован")
            }
          >
            Копировать dump
          </button>
          <pre className="max-h-72 overflow-auto rounded-lg border border-border bg-bg p-3 text-[10px]">
            {dump}
          </pre>
        </>
      )}
    </section>
  );
}
