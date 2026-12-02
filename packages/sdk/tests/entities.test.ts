import { create } from "@bufbuild/protobuf";
import { describe, expect, test } from "vitest";
import { initialState, reduce } from "../src/entities";
import { EntityKind, EventSchema } from "../src/gen/hangar/v1/event_pb";

const hello = (headSeq: bigint) => create(EventSchema, { payload: { case: "hello", value: { headSeq } } });

const upserted = (seq: bigint, id: string, name: string) =>
  create(EventSchema, {
    seq,
    payload: { case: "upserted", value: { entity: { case: "project", value: { id, name } } } },
  });

const removed = (seq: bigint, id: string) =>
  create(EventSchema, { seq, payload: { case: "removed", value: { kind: EntityKind.PROJECT, id } } });

const resync = () => create(EventSchema, { payload: { case: "resync", value: {} } });

describe("reduce", () => {
  test("hello sets headSeq and synced", () => {
    expect(reduce(initialState, hello(0n))).toMatchObject({ headSeq: 0n, synced: true });
    expect(reduce(initialState, hello(2n))).toMatchObject({ headSeq: 2n, synced: false });
  });

  test("upsert then remove", () => {
    let state = reduce(initialState, hello(1n));
    state = reduce(state, upserted(1n, "a", "x"));
    expect(state.entities.project?.a).toMatchObject({ id: "a", name: "x" });
    expect(state).toMatchObject({ cursor: 1n, synced: true });

    state = reduce(state, removed(2n, "a"));
    expect(state.entities.project?.a).toBeUndefined();
    expect(state.cursor).toBe(2n);
  });

  test("upsert replaces", () => {
    let state = reduce(initialState, upserted(1n, "a", "x"));
    state = reduce(state, upserted(2n, "a", "y"));
    expect(state.entities.project?.a).toMatchObject({ name: "y" });
  });

  test("resync clears", () => {
    let state = reduce(initialState, upserted(5n, "a", "x"));
    expect(state).toMatchObject({ cursor: 5n, synced: true });

    state = reduce(state, resync());
    expect(state).toMatchObject({ entities: {}, cursor: 0n, synced: false });
  });

  test("ignores unknown payloads", () => {
    const state = reduce(initialState, upserted(1n, "a", "x"));
    expect(reduce(state, create(EventSchema))).toBe(state);
  });
});
