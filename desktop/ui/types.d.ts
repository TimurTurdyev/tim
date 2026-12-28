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
/** Наблюдение за сервером: beats и values идут от новых к старым, null - замера не было. */
export interface Pulse {
  alias: string; entry: string; login?: string; every: number; run: number; on: boolean; started: number; ended?: number; cut?: string;
  asking?: number; limit: number; next?: number; count: number; fails: number; head: string; fresh: boolean;
  verdict: { level: Level; said: string; why?: string; more?: string; since?: number };
  beats: { at: number; took: number; text?: string; linked: boolean }[] | null; gauges: PulseGauge[] | null;
}
export interface PulseGauge { name: string; num?: string; note?: string; unit?: string; high?: string; level: Level; at?: number; least: number; values: (number | null)[] | null }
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
export interface Site { name: string; mail: string; group: number; busy: boolean; at: number; checks: Check[] | null; open?: { level: Level; text: string; brief?: string; tls?: boolean; at: number; from: "check" | "steps" | "watch" }; steps?: Steps; follow?: Follow }
export interface Follow { every: number; started: number; asked?: number; text?: string; state?: "up" | "down"; held?: number; count: number; hidden?: boolean }
export interface SitePlan { file: string; diff: { line: number; sign: string; text: string }[]; code: string; notes?: string[]; host?: string }
export interface SiteAnswer { plan?: SitePlan; done?: { backup: string; restore: string }; note?: string; error?: string; changed?: boolean }
export interface Daily { on: boolean; stale?: boolean; odd?: number; exists: boolean; loaded: boolean; at?: string; program?: string; sites: number; names: string[] | null; file: string; config: string; code: string; other?: string; foreign?: string; conflict?: string; error?: string; files: string[] }
export interface SiteEvent { kind: "check" | "steps" | "watch"; from: "app" | "cli" | "daily"; asked: string; at: string; items: { name: string; level: Level; text: string }[]; changes?: string[] }
export interface Trouble {
  id: string; group: number; level: Level; from: "mac" | "ports" | "sites" | "domain" | "servers" | "mod"; ref?: string;
  title: string; text: string; why?: string; fix?: string; command?: string;
  /** Окна tim на этом Mac, когда их больше одного. */
  copies?: { path: string; show: string; version: string; place: string; note?: string }[];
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
export interface Result { report?: Report; text?: string; at?: number; files?: string[]; overview?: Overview }
/** Часть обзора сайта из одного отчета; поля те же, что в sites.Overview. */
export interface Tile { id: string; title: string; level: Level; value: string; note?: string }
export interface ServerRow {
  ip: string; ptr?: string; role: string; owner?: string; asn?: string; prefix?: string; country?: string; city?: string; cdn?: boolean;
  hosts?: number; ports?: number[]; blank?: string; runs?: string[]; cve?: number; level: Level; note?: string;
}
export interface OverviewEvent { after: string; at: string; what: string; was?: string[]; now?: string[] }
export interface Overview {
  tiles: Tile[] | null; fixes?: Finding[]; servers?: ServerRow[]; events?: OverviewEvent[]; since?: string; scheme?: object; notes?: string[]; owns?: string[]; marks?: { name: string; state: "ok" | "none" | "fail"; about: string }[];
  moved?: { ip: string; names: string[] | null; owner?: string; country?: string; ptr?: string }[];
}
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
/** Разовая проверка: поля те же, что в oneoff. */
export interface LookValue { text: string; note?: string; ttl?: number }
export interface LookRow { id: string; name: string; state: "ask" | "ok" | "none" | "fail" | "skip"; level: Level; text?: string; note?: string; fix?: string; values?: LookValue[]; ms?: number }
export interface LookTab { id: string; title: string; level: Level; rows: LookRow[] | null; notes?: string[] }
export interface Brief { host: string; show: string; busy?: boolean; level: Level; text?: string; at?: string; since?: string; changes?: number; unsure?: boolean }
export interface LookRecord { type: string; state: "ask" | "ok" | "none" | "fail"; values?: LookValue[]; why?: string; via?: string }
export interface LookPart { id: "site" | "mail" | "dns"; level: Level; title: string; lines?: string[]; note?: string }
export interface SiteLook {
  host: string; show: string; started: string; ended?: string; records: LookRecord[]; zone?: string; steps: SiteStep[]; tunnel?: boolean;
  cert?: { till: string; from: string; issuer?: string; names?: string[]; good: boolean };
  ask?: { as?: string; own?: string[] };
  verdict: { key: string; level: Level; text: string; why?: string; fix?: string; go?: string; sure: boolean }; notes?: Finding[]; parts: LookPart[]; tabs: LookTab[];
}
export interface LookDiff { since: string; changes?: { name: string; was?: string[]; now?: string[]; tone: Level; note?: string }[]; unsure?: string[]; ways?: string }
/** Сайт глазами посетителя, с двух экранов. */
export interface VisitSide { side: "desk" | "phone"; busy: boolean; codes?: number[]; moves?: number; level: Level; text: string; rows?: LookRow[]; shot?: string }
export interface Visit { host: string; busy: boolean; ended?: number; error?: string; sides?: VisitSide[] }
export interface Once { visit?: Visit; host: string; show: string; busy: boolean; halted?: boolean; live?: SiteLook; done?: SiteLook; diff?: LookDiff; letter?: string; page?: string; known?: LookTab[]; differs?: string; file?: string; domain: string; scans?: boolean; audit: string; tiles?: Tile[] }
export interface View {
  mac: boolean; ports: Port[] | null; portsAt: number; portsError: string;
  servers: Server[] | null; serversKnown: boolean; pulse?: Pulse; pulseGate: { era: number; turn: number }; once?: Once; onceGate: { era: number; turn: number }; recent?: Brief[] | null; stars?: string[] | null; logins: Login[] | null; loginsKnown: boolean; loginsError: string; mods: Mod[] | null;
  sites: Site[] | null; sitesKnown: boolean; sitesError: string; sitesOdd?: { item: string; host: string; why: string }[]; sitesLog: number; daily?: Daily; troubles: Trouble[] | null; summary: Summary;
  runs: Run[] | null; commands: Command[] | null;
  disk: Disk;
  machine: { at: number; disk: number; diskFree: number; memFree: number };
  update: Update;
  /** Нет - как в системе. */
  theme?: "light" | "dark";
}

/** latest - вышла новее этой, own - окно умеет поставить ее само. */
export interface Update { version: string; latest?: string; own: boolean; state?: "look" | "load" | "done"; share: number }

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

/** Раздел "Запросы": поля те же, что в httpreq, reqbook и requests.go. */
export interface Pair { name: string; value?: string; bare?: boolean; off?: boolean; secret?: boolean }
export interface Auth { kind?: string; header?: string; user?: string; value?: string }
export interface Template { method: string; url: string; query?: Pair[]; headers?: Pair[]; auth?: Auth; body_kind?: string; body?: string }
export interface Var { name: string; value?: string; secret?: boolean }
export interface Mark { id: string; rev: string }
export interface Collection extends Mark { name: string }
export interface SavedRequest extends Mark { collection: string; name: string; template: Template }
export interface Env extends Mark { name: string; vars: Var[] }
export interface Link { id: string; name?: string; state: "same" | "changed" | "gone" }
export interface Past { at: string; method: string; outcome: string; status?: number; took_ms: number; from: string; template?: Link; env?: Link }
export interface Book { collections: Collection[]; requests: SavedRequest[]; environments: Env[]; error?: string; stale?: boolean; saved?: Mark; runs?: Past[] }
export interface Field { name: string; value: string; secret?: boolean }
export interface SiteLook { method: string; origin: string; path: string; headers: Field[]; proxy?: string; notes?: string[]; changes: boolean; secret: boolean }
export interface Fault { part: string; text: string; missing?: string[]; offset: number }
export interface Plan { look: Look; fault?: Fault; missing: string[]; stale?: boolean; ticket?: string; gone?: boolean }
export interface Answer {
  method: string; at: string; status: number; reason: string; headers: Field[]; took_ms: number; wire_bytes: number; broken?: string; cut?: boolean; packed?: string;
  kind: "none" | "empty" | "text" | "binary"; json: boolean; size: number; whole: boolean; text: string; pretty?: string; clipped?: boolean; charset?: string;
}
export interface Failure { kind: string; text: string; sent: boolean; took_ms: number }
export interface Arrived { id?: string; failure?: Failure; gone?: boolean; stale?: boolean; error?: string; answer?: Answer }
export interface Difference {
  same: boolean; was_status: number; now_status: number; headers: { name: string; was?: string[]; now?: string[]; secret?: boolean }[];
  body: "same" | "diff" | "none" | "unread"; rows?: ToolRow[]; notes?: string[]; error?: string;
}

declare global {
  interface Window {
    tim?: {
      pull(): Promise<void>; open(section: string): Promise<void>; askRun(line: string): void; find(): void; go(section: string, id?: string): void;
      toast(text: string): void; wipe(): void; pictures(text?: string): void; dropped(name: string): void; askStop(how: string): void; result(title: string, text: string): void;
    };
  }
}
