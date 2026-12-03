import {
  Code,
  ConnectError,
  createEngineClient,
  createEntityStore,
  type EngineClient,
  type EntityState,
  type GetInfoResponse,
  type Project,
  selectEntities,
  syncEvents,
  type Workspace,
  WorkspaceStatus,
} from "@openhangar/sdk";
import { type FormEvent, type ReactNode, useEffect, useMemo, useState } from "react";
import { type StoreApi, useStore } from "zustand";
import { engineConnection } from "./host";

export function App() {
  const [client, setClient] = useState<EngineClient>();
  const [error, setError] = useState<string>();

  const [store] = useState(createEntityStore);

  useEffect(() => {
    if (!client) return;

    const abort = new AbortController();
    void syncEvents(client, store, abort.signal);

    return () => abort.abort();
  }, [client, store]);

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
          <Projects client={client} store={store} />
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

function Projects({ client, store }: { client: EngineClient; store: StoreApi<EntityState> }) {
  const synced = useStore(store, (s) => s.synced);
  const entities = useStore(store, (s) => selectEntities(s, "project"));
  const projects = useMemo(() => Object.values(entities).sort(byId), [entities]);
  const [path, setPath] = useState("");
  const [error, setError] = useState<string>();

  async function add(e: FormEvent) {
    e.preventDefault();
    setError(undefined);
    try {
      await client.projects.addProject({ path });
      setPath("");
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  function remove(id: string) {
    setError(undefined);
    client.projects.removeProject({ id }).catch((err: unknown) => setError(errorMessage(err)));
  }

  return (
    <Section title="Projects">
      <form onSubmit={add} className="flex gap-2">
        <input
          aria-label="Repository path"
          value={path}
          onChange={(e) => setPath(e.target.value)}
          className="flex-1 rounded border border-zinc-300 px-2 py-1"
        />
        <button type="submit" disabled={!path} className="rounded bg-zinc-900 px-3 py-1 text-white disabled:opacity-40">
          Add
        </button>
      </form>
      {error && (
        <p role="alert" className="rounded border border-red-300 bg-red-50 p-2 text-red-800">
          {error}
        </p>
      )}
      {synced ? (
        <ul aria-label="Projects" className="grid gap-1">
          {projects.map((p) => (
            <li key={p.id} aria-label={p.name} className="grid gap-1">
              <div className="flex items-center justify-between gap-2">
                <span>
                  <span className="font-medium">{p.name}</span>{" "}
                  <span className="font-mono text-xs text-zinc-500">{p.path}</span>
                </span>
                <button
                  type="button"
                  aria-label={`Remove ${p.name}`}
                  onClick={() => remove(p.id)}
                  className="rounded border border-zinc-300 px-2 py-0.5"
                >
                  Remove
                </button>
              </div>
              <Workspaces client={client} store={store} project={p} />
            </li>
          ))}
        </ul>
      ) : (
        <p>Loading projects…</p>
      )}
    </Section>
  );
}

function Workspaces({
  client,
  store,
  project,
}: {
  client: EngineClient;
  store: StoreApi<EntityState>;
  project: Project;
}) {
  const entities = useStore(store, (s) => selectEntities(s, "workspace"));
  const workspaces = useMemo(
    () =>
      Object.values(entities)
        .filter((w) => w.projectId === project.id)
        .sort(byId),
    [entities, project.id],
  );
  const [error, setError] = useState<string>();

  function create() {
    setError(undefined);
    client.workspaces.createWorkspace({ projectId: project.id }).catch((err: unknown) => setError(errorMessage(err)));
  }

  async function archive(ws: Workspace) {
    setError(undefined);
    try {
      await client.workspaces.archiveWorkspace({ id: ws.id });
    } catch (err) {
      if (ConnectError.from(err).code !== Code.FailedPrecondition) return setError(errorMessage(err));
      if (!window.confirm(`Discard uncommitted changes in ${ws.name}?`)) return;
      await client.workspaces
        .archiveWorkspace({ id: ws.id, force: true })
        .catch((err: unknown) => setError(errorMessage(err)));
    }
  }

  return (
    <div className="grid gap-1 pl-4">
      <ul aria-label={`Workspaces of ${project.name}`} className="grid gap-1">
        {workspaces.map((w) => (
          <li key={w.id} aria-label={w.name} className="flex items-center justify-between gap-2">
            <span>
              <span className="font-medium">{w.name}</span>{" "}
              <span className="text-zinc-500">{WorkspaceStatus[w.status]?.toLowerCase()}</span>{" "}
              <code className="text-xs text-zinc-500">{w.path}</code>
              {w.error && <span className="block text-red-800 text-xs">{w.error}</span>}
            </span>
            <button
              type="button"
              aria-label={`Archive ${w.name}`}
              disabled={w.status === WorkspaceStatus.CREATING}
              onClick={() => void archive(w)}
              className="rounded border border-zinc-300 px-2 py-0.5 disabled:opacity-40"
            >
              Archive
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        aria-label={`New workspace in ${project.name}`}
        onClick={create}
        className="justify-self-start rounded border border-zinc-300 px-2 py-0.5"
      >
        New workspace
      </button>
      {error && (
        <p role="alert" className="rounded border border-red-300 bg-red-50 p-2 text-red-800">
          {error}
        </p>
      )}
    </div>
  );
}

function byId(a: { id: string }, b: { id: string }): number {
  return a.id.localeCompare(b.id);
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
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
