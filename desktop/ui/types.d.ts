// Данные от Go: поля те же, что в desk.go, ports.go, servers.go и mods.go.
export type Level = "skip" | "info" | "ok" | "warn" | "bad";

export interface Port {
  id: string; ports: number[]; project: string; kind: string; group: number; why?: string;
  agent?: string; agentTitle?: string; network: boolean; uptime: number; memory: number;
  pid: string; command: string; dir?: string; container?: string; image?: string; engine: boolean;
}
export interface Finding { area?: string; level?: Level; text: string; why?: string; fix?: string }
export interface Server {
  name: string; group: number; busy: boolean; at: number; error?: string; os: string; uptime: number;
  disk: number; memory: number; load: number; loads: number[]; memUsed: number; memTotal: number;
  disks: { mount: string; used: number; size: number }[] | null; findings: Finding[] | null;
}
export type Cell = string | number | null | { text: string; level?: Level };
export interface Column { title: string; kind?: "text" | "number" | "bytes" | "duration"; style?: "plain" | "key" | "muted" }
export interface Block {
  heading?: string; note?: string; facts?: { key: string; value: string; level?: Level }[];
  table?: { columns: Column[]; rows: Cell[][] | null }; findings?: Finding[]; next?: { text?: string; command: string }[];
}
export interface Report { title?: string; verdict?: { level?: Level; text?: string }; blocks?: Block[] }
export interface Mod { name: string; title: string; icon: string; path: string; report?: Report; error?: string; at: number }
export interface View {
  mac: boolean; ports: Port[] | null; portsAt: number; portsError: string;
  servers: Server[] | null; serversKnown: boolean; mods: Mod[] | null;
}

declare global {
  interface Window {
    tim?: {
      pull(): Promise<void>; find(): void; go(section: string, id?: string): void;
      toast(text: string): void; result(title: string, text: string): void;
    };
  }
}
