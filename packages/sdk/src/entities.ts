import { createStore, type StoreApi } from "zustand/vanilla";
import { EntityKind, type EntityUpserted, type Event } from "./gen/hangar/v1/event_pb";
import type { EngineClient } from "./index";

export type Entity = NonNullable<EntityUpserted["entity"]["value"]>;
export type EntityCase = NonNullable<EntityUpserted["entity"]["case"]>;
export type EntityOf<K extends EntityCase> = Extract<EntityUpserted["entity"], { case: K }>["value"];

export interface EntityState {
  cursor: bigint;
  headSeq: bigint;
  synced: boolean;
  entities: Record<string, Record<string, Entity>>;
}

export const initialState: EntityState = { cursor: 0n, headSeq: 0n, synced: false, entities: {} };

export function kindKey(name: string): string {
  return name.replaceAll("_", "").toLowerCase();
}

const noEntities: Record<string, Entity> = Object.freeze({});

export function selectEntities<K extends EntityCase>(state: EntityState, kind: K): Record<string, EntityOf<K>> {
  return (state.entities[kindKey(kind)] ?? noEntities) as Record<string, EntityOf<K>>;
}

export function reduce(state: EntityState, event: Event): EntityState {
  const { payload } = event;
  switch (payload.case) {
    case "hello":
      return { ...state, headSeq: payload.value.headSeq, synced: state.cursor >= payload.value.headSeq };
    case "resync":
      return initialState;
    case "upserted": {
      const { entity } = payload.value;
      const next = entity.case ? put(state, kindKey(entity.case), entity.value) : state;

      return advance(next, event.seq);
    }
    case "removed": {
      const { kind, id } = payload.value;
      return advance(drop(state, kindKey(EntityKind[kind] ?? ""), id), event.seq);
    }
    default:
      return state;
  }
}

function advance(state: EntityState, seq: bigint): EntityState {
  return { ...state, cursor: seq, synced: state.synced || seq >= state.headSeq };
}

function put(state: EntityState, kind: string, entity: Entity): EntityState {
  return { ...state, entities: { ...state.entities, [kind]: { ...state.entities[kind], [entity.id]: entity } } };
}

function drop(state: EntityState, kind: string, id: string): EntityState {
  const { [id]: _removed, ...rest } = state.entities[kind] ?? {};
  return { ...state, entities: { ...state.entities, [kind]: rest } };
}

export function createEntityStore(): StoreApi<EntityState> {
  return createStore<EntityState>(() => initialState);
}

export async function syncEvents(
  client: EngineClient,
  store: StoreApi<EntityState>,
  signal: AbortSignal,
): Promise<void> {
  let attempt = 0;
  while (!signal.aborted) {
    try {
      for await (const { event } of client.events.subscribe({ cursor: store.getState().cursor }, { signal })) {
        attempt = 0;
        if (event) store.setState((state) => reduce(state, event), true);
      }
    } catch (err) {
      if (signal.aborted) return;
      console.warn("event stream failed", err);
    }

    await sleep(backoff(attempt++), signal);
  }
}

function backoff(attempt: number): number {
  return Math.min(30_000, 250 * 2 ** attempt) * (0.5 + Math.random() / 2);
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, ms);
    signal.addEventListener(
      "abort",
      () => {
        clearTimeout(timer);
        resolve();
      },
      { once: true },
    );
  });
}
