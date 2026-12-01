import { createEngineClient, type EngineClient, type Event, type GetInfoResponse } from "@openhangar/sdk";
import { type FormEvent, type ReactNode, useEffect, useState } from "react";
import { engineConnection } from "./host";

const maxEvents = 50;

export function App() {
  const [client, setClient] = useState<EngineClient>();
  const [error, setError] = useState<string>();

  useEffect(() => {
    engineConnection()
      .then((conn) => setClient(createEngineClient(conn)))
      .catch((err: unknown) => setError(String(err)));
  }, []);

  return (
    <main className="mx-auto grid max-w-3xl gap-6 p-6 font-sans text-sm text-zinc-900">
      <h1 className="font-semibold text-xl">Hangar</h1>
      {error && (
        <p role="alert" className="rounded border border-red-300 bg-red-50 p-3 text-red-800">
          Engine unavailable: {error}
        </p>
      )}
      {!client && !error && <p>Connecting to engine…</p>}
      {client && (
        <>
          <EngineInfo client={client} />
          <EventLog client={client} />
          <Echo client={client} />
        </>
      )}
    </main>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="grid gap-2">
      <h2 className="font-medium text-zinc-500 uppercase tracking-wide">{title}</h2>
      {children}
    </section>
  );
}

function EngineInfo({ client }: { client: EngineClient }) {
  const [info, setInfo] = useState<GetInfoResponse>();

  useEffect(() => {
    client.engine.getInfo({}).then(setInfo, console.error);
  }, [client]);

  const rows: [string, string | number | undefined][] = [
    ["Version", info?.version],
    ["API version", info?.apiVersion],
    ["PID", info?.pid],
    ["Platform", info && `${info.os}/${info.arch}`],
    ["Started", info?.startedAt && new Date(Number(info.startedAt.seconds) * 1000).toLocaleString()],
  ];
  return (
    <Section title="Engine">
      <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1">
        {rows.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="text-zinc-500">{label}</dt>
            <dd>{value ?? "…"}</dd>
          </div>
        ))}
      </dl>
    </Section>
  );
}

function EventLog({ client }: { client: EngineClient }) {
  const [events, setEvents] = useState<Event[]>([]);

  useEffect(() => {
    const abort = new AbortController();
    (async () => {
      for await (const { event } of client.events.subscribe({}, { signal: abort.signal })) {
        if (event) setEvents((prev) => [event, ...prev].slice(0, maxEvents));
      }
    })().catch((err: unknown) => {
      if (!abort.signal.aborted) console.error(err);
    });
    return () => abort.abort();
  }, [client]);

  return (
    <Section title="Events">
      <ol aria-label="Event log" className="grid gap-1 font-mono text-xs">
        {events.map((e) => (
          <li key={`${e.at?.seconds}.${e.at?.nanos}`}>
            {e.at && new Date(Number(e.at.seconds) * 1000).toLocaleTimeString()} {e.payload.case}
            {e.payload.case === "hello" && ` ${e.payload.value.subscriptionId}`}
          </li>
        ))}
      </ol>
    </Section>
  );
}

function Echo({ client }: { client: EngineClient }) {
  const [socket, setSocket] = useState<WebSocket>();
  const [replies, setReplies] = useState<string[]>([]);
  const [draft, setDraft] = useState("");

  useEffect(() => {
    let ws: WebSocket | undefined;
    let closed = false;
    client.openTerminal().then((s) => {
      ws = s;
      if (closed) return s.close();
      s.onopen = () => setSocket(s);
      s.onmessage = (m) => setReplies((prev) => [...prev, String(m.data)]);
    }, console.error);
    return () => {
      closed = true;
      ws?.close();
    };
  }, [client]);

  function send(e: FormEvent) {
    e.preventDefault();
    socket?.send(draft);
    setDraft("");
  }

  return (
    <Section title="Echo">
      <form onSubmit={send} className="flex gap-2">
        <input
          aria-label="Message"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          className="flex-1 rounded border border-zinc-300 px-2 py-1"
        />
        <button
          type="submit"
          disabled={!socket || !draft}
          className="rounded bg-zinc-900 px-3 py-1 text-white disabled:opacity-40"
        >
          Send
        </button>
      </form>
      <ol aria-label="Echo replies" className="grid gap-1 font-mono text-xs">
        {replies.map((r, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: replies are append-only
          <li key={i}>{r}</li>
        ))}
      </ol>
    </Section>
  );
}
