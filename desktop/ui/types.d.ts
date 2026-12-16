// Данные от Go: поля те же, что в desk.go и файлах разделов.
export type Level = "skip" | "info" | "ok" | "warn" | "bad";

export interface Port {
  id: string; ports: number[]; project: string; kind: string; group: number; why?: string;
  agent?: string; agentTitle?: string; network: boolean; uptime: number; memory: number;
  pid: string; command: string; dir?: string; container?: string; image?: string; neighbour?: string; engine: boolean;
}
export interface Finding { area?: string; level?: Level; text: string; why?: string; fix?: string }
export interface Server {
  name: string; group: number; busy: boolean; at: number; error?: string; tried?: number; os: string; uptime: number;
  disk: number; memory: number; load: number; loads: number[]; memUsed: number; memTotal: number;
  disks: { mount: string; used: number; size: number }[] | null; findings: Finding[] | null; news: string[] | null;
}
/** Запись ~/.ssh/config. hand и handDrop - почему ее правят и убирают руками. */
export interface Login {
  alias: string; line: number; host?: string; user?: string; port?: string; unsure?: boolean; own?: Record<string, string>;
  hand?: string; handDrop?: string; notes?: string[]; off: boolean; git: boolean; polled: boolean;
}
export interface LoginPlan { diff: { line: number; sign: string; text: string }[]; code: string; notes?: string[] }
export interface LoginAnswer { plan?: LoginPlan; done?: { backup: string; restore: string }; note?: string; error?: string; changed?: boolean }
export interface Check { name: string; level: Level; text: string; why?: string; fix?: string; at?: number; retry?: { unread: string; since: number }; part?: boolean; unread?: string; parts?: { name: string; level: Level; why?: string; at?: number; old?: boolean }[] }
/** was - прошлый удачный ответ, rule - что настроено, а не что было. */
export interface SiteStep { id: string; name: string; state: "wait" | "ask" | "done" | "fail" | "late" | "skip"; level: Level; text?: string; note?: string; rule?: string; at?: number; was?: { text: string; at: number } }
export interface Steps { busy: boolean; started: number; ended?: number; list: SiteStep[]; stop?: string; level: Level; text?: string; fix?: string; tunnel?: boolean; redirect?: string; proxy?: boolean; caveats?: string[] }
export interface Site { name: string; mail: string; group: number; busy: boolean; at: number; checks: Check[] | null; open?: { level: Level; text: string; brief?: string; at: number; from: "check" | "steps" | "watch" }; steps?: Steps; follow?: Follow }
export interface Follow { every: number; started: number; asked?: number; text?: string; state?: "up" | "down"; held?: number; count: number }
export interface SitePlan { file: string; diff: { line: number; sign: string; text: string }[]; code: string; notes?: string[]; host?: string }
export interface SiteAnswer { plan?: SitePlan; done?: { backup: string; restore: string }; note?: string; error?: string; changed?: boolean }
export interface Daily { on: boolean; stale?: boolean; odd?: number; exists: boolean; loaded: boolean; at?: string; program?: string; sites: number; names: string[] | null; file: string; config: string; code: string; other?: string; foreign?: string; conflict?: string; error?: string; files: string[] }
export interface SiteEvent { kind: "check" | "steps" | "watch"; from: "app" | "cli" | "daily"; asked: string; at: string; items: { name: string; level: Level; text: string }[]; changes?: string[] }
export interface Trouble {
  id: string; group: number; level: Level; from: "mac" | "ports" | "sites" | "domain" | "servers" | "mod"; ref?: string;
  title: string; text: string; why?: string; fix?: string; command?: string;
}
export type Cell = string | number | null | { text: string; level?: Level };
export interface Column { title: string; kind?: "text" | "number" | "bytes" | "duration"; style?: "plain" | "key" | "muted" }
export interface Block {
  heading?: string; note?: string; facts?: { key: string; value: string; level?: Level }[];
  table?: { columns: Column[]; rows: Cell[][] | null }; findings?: Finding[]; next?: { text?: string; command: string }[];
}
export interface Report { title?: string; verdict?: { level?: Level; text?: string }; blocks?: Block[] }
export interface Mod { name: string; title: string; icon: string; path: string; report?: Report; error?: string; at: number }
export interface Run { line: string; busy: boolean; started: number; at: number; ended: number; error?: string; told: Told[] | null }
/** Что запуск сказал об одном объекте; check пуст - обо всем сразу. */
export interface Told { from: "sites" | "servers"; ref: string; check?: string; state: "asking" | "taken" | "newer" | "partial" | "unknown" | "failed" | "stopped"; level: Level; text?: string; at?: number }
export interface Result { report?: Report; text?: string }
export interface Command { name: string; hint: string; arg?: string }
export interface Place {
  id: string; group: number; name: string; show?: string; size: number; hint?: string; warn?: string; command?: string;
  touched?: number; items?: { name: string; note?: string; size: number }[];
}
export interface Disk {
  known: boolean; at: number; took: number; size: number; free: number; system: number;
  groups: { title: string; total: number }[] | null; places: Place[] | null; notes: string[] | null; without: string[] | null;
  busy: boolean; started: number; step: { where: string; done: number; total: number }; error?: string;
}
/** Итог словами и контур Слэша: те же, что у значка. */
export interface Summary { mood: "asleep" | "upset" | "worried" | "blank" | "calm" | "happy"; text: string; note: string; slash: string; blink: string }
export interface View {
  mac: boolean; ports: Port[] | null; portsAt: number; portsError: string;
  servers: Server[] | null; serversKnown: boolean; logins: Login[] | null; loginsKnown: boolean; loginsError: string; mods: Mod[] | null;
  sites: Site[] | null; sitesKnown: boolean; sitesError: string; sitesOdd?: { item: string; host: string; why: string }[]; sitesLog: number; daily?: Daily; troubles: Trouble[] | null; summary: Summary;
  runs: Run[] | null; commands: Command[] | null;
  disk: Disk;
  machine: { at: number; disk: number; diskFree: number; memFree: number };
}

/** Ответ инструмента, как его собирает kit. */
export interface ToolSpan { t: string; on?: boolean }
export interface ToolRow { k: string; a?: number; b?: number; l?: ToolSpan[]; r?: ToolSpan[]; skip?: number }
export interface ToolResult {
  text?: string; facts?: { key: string; value: string; level?: Level; group?: string }[]; table?: { head: string[]; rows: string[][]; all: number };
  diff?: ToolRow[]; marks?: ToolSpan[]; page?: string; shots?: { title: string; width: number; height: number; size?: number; png: string }[];
  notes?: { level: Level; text: string }[]; file?: { name: string; data?: string }; partial?: boolean; fault?: { text: string; line?: number; col?: number; offset: number; more?: boolean; large?: boolean };
}

export interface AlbumPicture { show: string; name: string; before: number; after?: number; width?: number; height?: number; state: "wait" | "work" | "done" | "failed"; error?: string; notes?: string[] }
export interface Album {
  known: boolean; scan: boolean; busy: boolean; stopped: boolean; ended: boolean; error?: string; out: string; folder: string; links: number; closed: number; old: string[] | null;
  pictures: AlbumPicture[] | null; total: { done: number; failed: number; left: number; before: number; after: number };
}

declare global {
  interface Window {
    tim?: {
      pull(): Promise<void>; open(section: string): Promise<void>; askRun(line: string): void; find(): void; go(section: string, id?: string): void;
      toast(text: string): void; wipe(): void; pictures(text?: string): void; dropped(name: string): void; askStop(how: string): void; result(title: string, text: string): void;
    };
  }
}
