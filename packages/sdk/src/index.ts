import { createClient, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { EngineService } from "./gen/hangar/v1/engine_pb";
import { EventService } from "./gen/hangar/v1/event_pb";
import { ProjectService } from "./gen/hangar/v1/project_pb";
import { TerminalService } from "./gen/hangar/v1/terminal_pb";

export * from "./entities";
export * from "./gen/hangar/v1/engine_pb";
export * from "./gen/hangar/v1/event_pb";
export * from "./gen/hangar/v1/project_pb";
export * from "./gen/hangar/v1/terminal_pb";

export interface EngineConnection {
  url: string;
  token: string;
}

export type EngineClient = ReturnType<typeof createEngineClient>;

export function createEngineClient({ url, token }: EngineConnection) {
  const auth: Interceptor = (next) => (req) => {
    req.header.set("Authorization", `Bearer ${token}`);
    return next(req);
  };

  const transport = createConnectTransport({ baseUrl: url, useBinaryFormat: true, interceptors: [auth] });
  const terminals = createClient(TerminalService, transport);

  return {
    engine: createClient(EngineService, transport),
    events: createClient(EventService, transport),
    projects: createClient(ProjectService, transport),
    terminals,
    async openTerminal(): Promise<WebSocket> {
      const { path, ticket } = await terminals.open({});
      const socket = new URL(path, url);

      socket.protocol = socket.protocol === "https:" ? "wss:" : "ws:";
      socket.searchParams.set("ticket", ticket);

      return new WebSocket(socket);
    },
  };
}
