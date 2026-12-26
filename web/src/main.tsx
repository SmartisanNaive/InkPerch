import React, { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
type Row = {
  i: string;
  p: string;
  s: string;
  t: string;
  b?: string;
  m?: string;
};
type State = {
  ok: boolean;
  rows: Row[];
  pending: number;
  bluetooth: {
    state: string;
    name: string;
    error: string;
    synced?: string;
    saved?: string;
  };
  devices: { ID: string; Name: string }[];
  message: string;
  hooks: boolean;
  projects: Record<string, string>;
};
declare const mygo: {
  call<T>(method: string, ...args: unknown[]): Promise<T>;
  on(event: string, fn: (v: State) => void): () => void;
};
const labels: Record<string, string> = {
  run: "运行中",
  auth: "待授权",
  reply: "待回复",
  done: "本轮结束",
  fail: "失败",
  unknown: "未知",
};
const initial: State = {
  ok: false,
  rows: [],
  pending: 0,
  bluetooth: { state: "off", name: "", error: "", synced: "" },
  devices: [],
  message: "",
  hooks: false,
  projects: {},
};
function App() {
  const [s, setS] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [settings, setSettings] = useState(false);
  const [error, setError] = useState("");
  const [alias, setAlias] = useState<Record<string, string>>({});
  useEffect(() => {
    const update = () =>
      mygo
        .call<State>("App.View")
        .then((v) => {
          setS(v);
          if (v.message !== "正在读取 Magpie…")
            document.body.dataset.ready = "true";
        })
        .catch((e) => setError(String(e)));
    update();
    const id = setInterval(update, 1000);
    return () => clearInterval(id);
  }, []);
  async function act<T>(method: string, ...args: unknown[]) {
    setBusy(true);
    setError("");
    try {
      const result = await mygo.call<T>("App." + method, ...args);
      setS(await mygo.call<State>("App.View"));
      return result;
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }
  const connected = s.bluetooth.state === "connected";
  const date = s.bluetooth.synced
    ? new Date(s.bluetooth.synced).toLocaleTimeString("zh-CN", {
        hour: "2-digit",
        minute: "2-digit",
      })
    : "尚未同步";
  return (
    <main>
      <header>
        <div className="brand">
          <span className="mark">Ink</span>
          <h1>InkPerch</h1>
          <span className="caption">会话看板</span>
        </div>
        <button
          className="quiet"
          title="设备与集成设置"
          aria-label="设置"
          onClick={() => setSettings(!settings)}
        >
          •••
        </button>
      </header>
      <section className="device">
        <div className="device-title">
          <span className={`dot ${connected ? "online" : ""}`}></span>
          <strong>{s.bluetooth.name || "X4 Classic"}</strong>
          <span className={connected ? "connected" : "disconnected"}>
            {connected
              ? "已连接"
              : s.bluetooth.state === "scanning"
                ? "扫描中…"
                : s.bluetooth.state === "connecting"
                  ? "连接中…"
                  : "墨水屏已断开"}
          </span>
        </div>
        <div className="sync">最近同步 {date}</div>
        {s.bluetooth.error && <p className="error">{s.bluetooth.error}</p>}
        <div className="device-actions">
          <button disabled={busy || connected} onClick={() => act("Scan")}>
            扫描设备
          </button>
          {connected ? (
            <button disabled={busy} onClick={() => act("Disconnect")}>
              断开
            </button>
          ) : (
            <button
              disabled={busy || !s.bluetooth.saved}
              onClick={() => act("Connect", s.bluetooth.saved)}
            >
              重新连接
            </button>
          )}
        </div>
        {!connected &&
          s.devices.map((d) => (
            <button
              className="found"
              key={d.ID}
              onClick={() => act("Connect", d.ID)}
            >
              {d.Name || "InkPerch"} <span>{d.ID.slice(-6)} · 连接 →</span>
            </button>
          ))}
      </section>
      {settings && (
        <section className="settings">
          <h2>设置</h2>
          <div className="setting">
            <div>
              <strong>Claude Code Hooks</strong>
              <small>
                {s.hooks
                  ? "已启用 · 仅在本机采集"
                  : "未启用 · 会话将显示为未知"}
              </small>
            </div>
            <button onClick={() => act("Hooks", !s.hooks)}>
              {s.hooks ? "移除" : "一键启用"}
            </button>
          </div>
          <label>项目别名</label>
          {Object.entries(s.projects).map(([id, name]) => (
            <div className="alias" key={id}>
              <span>{name}</span>
              <input
                aria-label={`${name} 别名`}
                value={alias[id] ?? name}
                onChange={(e) => setAlias({ ...alias, [id]: e.target.value })}
              />
              <button onClick={() => act("Alias", id, alias[id] ?? name)}>
                保存
              </button>
            </div>
          ))}
          <button className="quiet danger" onClick={() => act("Forget")}>
            忘记设备
          </button>
        </section>
      )}
      <section className="sessions" aria-label="会话列表">
        <div className="summary">
          <h2>会话</h2>
          <span>
            {!s.ok
              ? s.rows.length > 0
                ? "上次读取的会话"
                : ""
              : s.pending > 0
                ? `${s.pending} 项待处理`
                : "暂无待处理"}
          </span>
          <button
            className="refresh"
            aria-label="刷新"
            disabled={busy}
            onClick={() => act("Refresh")}
          >
            ↻
          </button>
        </div>
        {s.message && (
          <div className="empty">
            <p>{s.message}</p>
          </div>
        )}
        {s.ok && !s.rows.length && (
          <div className="empty">
            <strong>暂无会话</strong>
            <p>检查 Magpie 是否允许读取 Claude Code 会话，再提交一轮任务。</p>
          </div>
        )}
        {s.rows.map((r) => (
          <article
            className={
              r.s === "auth" || r.s === "reply" ? "row pending" : "row"
            }
            key={r.i}
          >
            <div className="row-main">
              <span className="project">{r.p || ""}</span>
              <code>#{r.i}</code>
              <span className={`status ${r.s}`}>{labels[r.s]}</span>
            </div>
            <div className="row-meta">
              <span>{[r.m, r.b].filter(Boolean).join(" · ")}</span>
              <time>{r.t || ""}</time>
            </div>
          </article>
        ))}
      </section>
      <footer>状态留在电脑，处理回到 Claude Code。</footer>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </main>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
