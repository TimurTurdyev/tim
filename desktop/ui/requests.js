// Раздел "Запросы". Черновик, секреты и ответ живут здесь до ухода из раздела; уходит запрос только по кнопке.
import { h, render } from "./vendor/preact/index.js";
import { asDraft, bare, cleaned, example, full, print, typed } from "./requestdraft.js";
import { find } from "./seek.js";
import { screen } from "./requestview.js";

/** @import { Answer, Arrived, Book, Difference, Env, Fault, Mark, Plan, SavedRequest } from "./types.js" */
/** @import { Draft } from "./requestdraft.js" */
/** Что разделу нужно от окна. @typedef {{ ask: (title: string, text: string, yes: string, cls: string, run: () => void) => void, toast: (text: string) => void }} Host */
/** Закрепленный ответ: сам он в Go, здесь только чем его узнать. @typedef {{ id: string, status: number, at: string, env: string }} Pinned */
/** Правка окружения до сохранения. @typedef {{ env: Env, was: string }} EnvEdit */
/** Сохранение запроса: куда, под каким именем и что останется на диске. @typedef {{ name: string, collection: string, fresh: string, busy: boolean, from: SavedRequest | null, print: string, kept?: { template: import("./types.js").Template, lost: string[], doubts: string[], fault?: Fault | null } }} Saving */

const blankPlan = () => /** @type {Plan} */ ({ look: { method: "", origin: "", path: "", headers: [], changes: false, secret: false }, missing: [] });
const start = () => ({
  draft: asDraft(), clean: print(asDraft()), from: /** @type {SavedRequest | null} */ (null), env: "", values: /** @type {Record<string, string>} */ ({}), bound: "", seconds: 30,
  plan: blankPlan(), fault: /** @type {Fault | null} */ (null), tab: "body", side: "body", pretty: true, seen: /** @type {Set<string>} */ (new Set()),
  sent: /** @type {{ what: string, as: string } | null} */ (null),
  phase: /** @type {"idle" | "check" | "wait"} */ ("idle"), since: 0,
  got: /** @type {{ id: string, answer: Answer, env: string } | null} */ (null), failed: /** @type {Arrived["failure"] | null} */ (null), pinned: /** @type {Pinned | null} */ (null), diff: /** @type {Difference | null} */ (null),
  panel: /** @type {"" | "book" | "history" | "env" | "save"} */ (""), filter: "", editing: /** @type {EnvEdit | null} */ (null), saving: /** @type {Saving | null} */ (null), adding: "", query: "", said: "",
});
/** @typedef {ReturnType<typeof start>} State */

/** @type {Host} */
let host;
/** @type {HTMLElement | null} */
let root = null;
let back = "", s = start(), book = /** @type {Book} */ ({ collections: [], requests: [], environments: [] });
/** Растет при каждой смене запроса, окружения и уходе: ответ на прежнее уже не нужен. */
let turn = 0, asked = 0, timer = 0, told = false;
/** Номера просьб к Go только растут, и после перезагрузки страницы тоже: по ним видно опоздавшую. */
let seq = Date.now() * 1000;

/** @template T @param {string} name @param {object} [body] @returns {Promise<T>} */
const post = async (name, body = {}) => (await fetch(`/api/request/${name}`, { method: "POST", body: JSON.stringify(body), cache: "no-store" })).json();
/** Чтения и правки сохраненного идут строго по очереди: старый ответ не ляжет поверх нового. @type {Promise<unknown>} */
let line = Promise.resolve();
/** @param {object} [q] @returns {Promise<Book>} */
const shelf = (q) => { const next = line.then(() => /** @type {Promise<Book>} */ (post("book", q))); line = next.catch(() => 0); return next; };
const $ = (/** @type {string} */ q) => /** @type {HTMLElement | null} */ (root?.querySelector(q) ?? null);

function draw() {
  if (!root) return;
  render(h(screen, { s, book, back, does }), root);
  const now = dirty();
  if (now !== told) { told = now; post("draft", { dirty: now, seq: ++seq }); }
}

const secret = () => typed(s.draft) || Object.values(s.values).some(Boolean);
export const dirty = () => !!root && (print(s.draft) !== s.clean || envChanged());
const envChanged = () => !!s.editing && JSON.stringify(s.editing.env) !== s.editing.was;
const env = () => book.environments.find((e) => e.id === s.env);
/** По этому видно, что ответ пришел не на то, что сейчас на экране. */
const face = () => `${print(s.draft)} ${s.env}`;
/** @param {Mark | undefined | null} x */
const mark = (x) => x ? { id: x.id, rev: x.rev } : undefined;

/** Секреты вводились для другой цели, окружения или шаблона. @param {string} [why] */
function forget(why) {
  if (secret() && why) host.toast(why);
  s.values = {};
  s.draft = cleaned(s.draft);
  s.bound = "";
  s.seen.clear();
}

/** Раскрытое помнится по месту в списке: список сменился - все снова прикрыто. @param {string} list */
const cover = (list) => s.seen.forEach((id) => { if (id.startsWith(list)) s.seen.delete(id); });

/** Набранное больше не про прежний запрос: идущий останавливается, поздний ответ не покажется. */
function turnOver() {
  turn++;
  if (s.phase !== "idle") { post("stop", { seq: ++seq }); s.phase = "idle"; }
  s.got = s.failed = s.diff = null;
  cover("head");
  if (s.side === "diff") s.side = "body";
}

/** Пересчитать цель чуть погодя. @param {number} [after] */
function look(after = 200) {
  clearTimeout(timer);
  timer = setTimeout(async () => {
    const n = ++asked, t = bare(s.draft);
    /** @type {Plan} */
    const plan = await post("look", { template: t, env: mark(env()), vars: Object.entries(s.values).filter(([, v]) => v).map(([name]) => ({ name })) });
    if (n !== asked || !root) return;
    s.plan = plan;
    if (plan.stale) return reload("Окружение изменили в другом месте, показано новое. Секреты стерты");
    settle();
    draw();
  }, after);
}

/** Пока адрес набирают, цель меняется с каждой буквой: секреты сверяются с ней, когда из поля вышли. */
function settle() {
  const origin = s.plan.look.origin;
  if (!origin || !secret() || document.activeElement?.id === "q-url") return;
  if (!s.bound) s.bound = origin;
  else if (s.bound !== origin) { forget("Цель сменилась, секреты для прежней стерты"); look(0); }
}

/** @param {string} [why] */
async function reload(why) {
  const at = s, b = await shelf();
  if (!root || s !== at) return;
  take(b);
  if (why) { forget(); host.toast(why); }
  look(0);
  draw();
}

/** Выбранное окружение могли изменить из терминала: цель пересчитывается, секреты для прежней стираются. @param {Book} b */
function take(b) {
  const was = env();
  book = b;
  if (was && env()?.rev !== was.rev) {
    forget("Окружение изменилось, секреты для прежнего стерты");
    if (s.phase !== "wait") { turn++; s.phase = "idle"; post("stop", { seq: ++seq }); }
    if (!env()) s.env = "";
    s.plan = blankPlan();
    look(0);
  }
  const e = s.editing?.env;
  if (e?.id && !envChanged()) {
    const fresh = b.environments.find((x) => x.id === e.id) ?? b.environments[0];
    if (fresh?.id !== e.id || fresh.rev !== e.rev) does.editEnv(fresh);
  }
  const now = s.from && b.requests.find((r) => r.id === s.from?.id);
  if (s.from && !now) { s.from = null; s.clean = print(asDraft()); }
}

/** @param {object} q @returns {Promise<Book | null>} */
async function change(q) {
  const at = s, b = await shelf(q);
  if (!root || s !== at) return null;
  take(b);
  if (b.error) host.toast(b.error.charAt(0).toUpperCase() + b.error.slice(1));
  draw();
  return b.error ? null : b;
}

/** @param {Fault} f */
function blame(f) {
  s.fault = f;
  const tab = { url: "", query: "query", headers: "headers", auth: "auth", body: "body", vars: "values" }[f.part] ?? "";
  if (tab) s.tab = tab;
  draw();
  const el = f.part === "url" ? $("#q-url") : f.part === "body" ? $("#q-body") : $("#q-left :is(input, select)");
  el?.focus();
  if (el instanceof HTMLTextAreaElement && f.offset >= 0) el.setSelectionRange(f.offset, f.offset + 1);
}

async function send() {
  if (s.phase !== "idle" || s.panel) return;
  s.phase = "check";
  s.fault = null;
  const mine = ++turn, as = face();
  draw();
  /** @type {Plan} */
  const plan = await post("prepare", { seq: ++seq, template: full(s.draft), from: mark(s.from), env: mark(env()), bound: s.bound || (secret() ? s.plan.look.origin : ""), seconds: s.seconds,
    vars: Object.entries(s.values).filter(([, v]) => v).map(([name, value]) => ({ name, value, secret: true })) });
  if (mine !== turn || !root) return;
  s.phase = "idle";
  if (plan.gone) return draw();
  if (plan.stale) return reload("Окружение изменили в другом месте, показано новое. Секреты стерты: проверь цель");
  if (plan.look?.origin) s.plan = { ...s.plan, look: plan.look };
  if (plan.fault) {
    if (plan.look?.secret && s.bound && s.bound !== plan.look.origin) forget();
    return blame(plan.fault);
  }
  const { method, origin, path, changes, proxy, notes = [] } = plan.look, sent = { what: `${method} ${origin}${path}`, as };
  if (!changes) return fly(plan.ticket ?? "", mine, sent);
  draw();
  host.ask(`Отправить ${method}?`, [`На ${origin}`, path, ...(proxy ? [`Через прокси ${proxy}`] : []), ...notes, "Запрос может что-то изменить на сервере."].join("\n"), `Отправить ${method}`, method === "DELETE" ? "danger" : "main", () => fly(plan.ticket ?? "", mine, sent));
}

/** @param {string} ticket @param {number} mine @param {NonNullable<State["sent"]>} sent */
async function fly(ticket, mine, sent) {
  if (mine !== turn || s.phase !== "idle" || !root) return;
  Object.assign(s, { sent, phase: "wait", since: Date.now(), failed: null, got: null, diff: null, said: "", side: "body" });
  cover("head");
  const name = env()?.name ?? "";
  draw();
  /** @type {Arrived} */
  const r = await post("send", { ticket });
  if (mine !== turn || r.gone || !root) return;
  s.phase = "idle";
  if (r.stale) return reload("Окружение изменили, запрос не ушел. Проверь цель и отправь снова");
  if (r.error) host.toast(r.error);
  s.failed = r.failure ?? null;
  if (r.answer && r.id) s.got = { id: r.id, answer: r.answer, env: name };
  if (s.got && s.pinned) await compare("diff");
  draw();
}

/** @param {string} side */
async function compare(side) {
  const mine = turn;
  /** @type {Difference} */
  const d = await post("compare", { pretty: s.pretty });
  if (mine !== turn) return;
  s.diff = d;
  s.side = side;
}

/** Открыть шаблон: ничего не отправляется. @param {SavedRequest} r */
function openSaved(r) {
  forget();
  turnOver();
  s.from = r;
  s.draft = asDraft(r.template);
  s.clean = print(s.draft);
  s.fault = null;
  s.panel = "";
  s.tab = r.template.body_kind ? "body" : r.template.auth?.kind ? "auth" : r.template.query?.length ? "query" : "body";
  look(0);
  draw();
  $("#q-url")?.focus();
}

/** @param {string} title @param {() => void} run */
const unlessLost = (title, run) => print(s.draft) === s.clean ? run() : host.ask(title, "Несохраненные правки запроса пропадут.", "Продолжить", "danger", run);

const does = {
  draw, look, send, change, cover,
  edited: () => print(s.draft) !== s.clean,
  /** На какой запрос ответ, если на экране уже другой. */
  other: () => s.sent && s.sent.as !== face() ? s.sent.what : "",
  /** Правка черновика. @param {Partial<Draft>} part */
  edit(part) {
    Object.assign(s.draft, part);
    s.fault = null;
    if (typed(s.draft) && !s.bound) s.bound = s.plan.look.origin;
    look();
    draw();
  },
  /** @param {Partial<State>} part */
  set(part) { Object.assign(s, part); draw(); },
  /** @param {string} name @param {string} value */
  value(name, value) {
    s.values[name] = value;
    s.fault = null;
    s.bound ||= s.plan.look.origin;
    look();
    draw();
  },
  settled: () => look(0),
  stop: () => post("stop", { seq: ++seq }),
  /** @param {string} id */
  pickEnv(id) {
    if (id === s.env) return;
    forget("Окружение другое, секреты для прежнего стерты");
    turnOver();
    s.env = id;
    s.plan = blankPlan();
    look(0);
    draw();
  },
  fresh: () => unlessLost("Начать новый запрос?", () => { forget(); turnOver(); Object.assign(s, { draft: asDraft(), clean: print(asDraft()), from: null, fault: null, panel: "", tab: "body" }); look(0); draw(); $("#q-url")?.focus(); }),
  example: () => unlessLost("Заменить примером?", () => { forget(); turnOver(); s.draft = example(); s.clean = print(s.draft); s.from = null; s.tab = "body"; look(0); draw(); }),
  /** @param {SavedRequest} r */
  open: (r) => unlessLost(`Открыть ${r.name}?`, () => openSaved(r)),
  /** Из истории: шаблон открывается нынешний, это сказано. @param {import("./types.js").Past} p */
  again(p) {
    const r = book.requests.find((x) => x.id === p.template?.id);
    if (r) unlessLost(`Открыть ${r.name}?`, () => { openSaved(r); if (p.template?.state === "changed") host.toast("Шаблон с того запуска изменен, открыт нынешний"); });
  },
  async format() {
    const text = s.draft.body;
    /** @type {{ text: string, fault?: Fault | null }} */
    const r = await post("format", { text });
    if (s.draft.body !== text) return;
    if (r.fault) return blame(r.fault);
    does.edit({ body: r.text });
  },
  async pin() {
    const at = s, got = s.got, id = got && s.pinned?.id !== got.id ? got.id : "";
    /** @type {{ error?: string }} */
    const r = await post("pin", { id });
    if (s !== at) return;
    if (r.error) return host.toast(r.error);
    s.pinned = id && got ? { id, status: got.answer.status, at: got.answer.at, env: got.env } : null;
    s.diff = null;
    if (s.side === "diff") s.side = "body";
    draw();
  },
  async unpin() { await post("pin", { id: "" }); s.pinned = s.diff = null; if (s.side === "diff") s.side = "body"; draw(); },
  async pretty() {
    s.pretty = !s.pretty;
    if (s.diff) await compare(s.side);
    draw();
  },
  /** Скрытое и неполное наружу - только после вопроса. Номер ответа берется до него: уйдет тот, о котором спросили. @param {string} what @param {boolean} file */
  take(what, file) {
    const got = s.got;
    if (!got) return;
    const { whole, headers } = got.answer, go = () => { does.export(got.id, whole, what, file); };
    const names = [...new Set(headers.filter((f) => f.secret).map((f) => f.name))].join(", "), part = whole || what === "headers" ? "" : "Это только часть ответа: целиком он не пришел.";
    if (what === "snapshot") return host.ask(whole ? "Сохранить снимок ответа?" : "Сохранить снимок части ответа?", [`В файл попадут тело и все заголовки${names ? `, со скрытыми значениями: ${names}` : ""}.`, part].filter(Boolean).join("\n"), "Сохранить снимок", "main", go);
    if (what === "headers" && names) return host.ask("Скопировать со скрытыми значениями?", `В буфер попадут и они: ${names}.`, "Скопировать все", "main", go);
    if (file && part) return host.ask("Сохранить только часть?", part, "Сохранить часть", "main", go);
    go();
  },
  /** @param {string} id @param {boolean} whole @param {string} what @param {boolean} file */
  async export(id, whole, what, file) {
    /** @type {{ path?: string, error?: string }} */
    const r = await post("take", { id, what, file });
    if (r.error) host.toast(r.error);
    else if (r.path) host.toast(`Сохранено: ${r.path.split("/").at(-1)}${whole ? "" : ", это только часть ответа"}`);
    else if (!file) host.toast(whole || what === "headers" ? "Скопировано" : "Скопирована только пришедшая часть");
  },
  /** @param {number} by */
  seek(by) { s.said = find($("#q-out .res, #q-out .diff"), s.query, by); draw(); },
  /** @param {State["panel"]} panel */
  async panel(panel) {
    if (envChanged() && s.panel === "env") return host.ask("Закрыть без сохранения?", "Правки окружения пропадут.", "Закрыть", "danger", () => { s.editing = null; does.panel(panel); });
    s.panel = s.panel === panel ? "" : panel;
    Object.assign(s, { filter: "", adding: "", editing: null, saving: null });
    if (s.panel === "env") does.editEnv(env() ?? book.environments[0]);
    if (s.panel === "save") s.saving = { name: s.from?.name ?? "", collection: s.from?.collection ?? book.collections[0]?.id ?? "", fresh: "", busy: false, from: s.from, print: print(s.draft) };
    draw();
    $("#q-panel :is(input, select, button)")?.focus();
    if (s.panel === "save") {
      const mine = s.saving, kept = await /** @type {Promise<NonNullable<Saving["kept"]>>} */ (post("keep", full(s.draft)));
      if (!mine || s.saving !== mine) return;
      mine.kept = kept;
      draw();
    } else if (s.panel === "history") await change({ do: "history" });
    else if (s.panel) await reload();
  },
  /** На диск идет ровно то, что показано в предпросмотре. @param {boolean} copy */
  async save(copy) {
    const v = s.saving;
    if (!v?.kept || v.busy) return;
    v.busy = true;
    draw();
    try {
      let where = v.collection;
      if (v.fresh.trim()) {
        where = (await change({ do: "save-collection", collection: { id: "", rev: "", name: v.fresh.trim() } }))?.saved?.id ?? "";
        if (!where) return;
        Object.assign(v, { collection: where, fresh: "" });
      }
      const b = await change({ do: "save-request", request: { ...(copy ? undefined : mark(v.from)) ?? { id: "", rev: "" }, collection: where, name: v.name.trim(), template: v.kept.template } });
      if (!b) return;
      host.toast("Сохранено");
      const now = b.requests.find((r) => r.id === b.saved?.id);
      // Пока писалось, могли открыть другое: его не трогаем.
      if (now && s.from?.id === v.from?.id && print(s.draft) === v.print) {
        s.from = now;
        s.clean = print(asDraft(now.template));
      }
      if (s.saving === v) Object.assign(s, { panel: "", saving: null });
    } finally {
      v.busy = false;
      draw();
    }
  },
  /** @param {Env | undefined} e */
  editEnv(e) {
    const one = structuredClone(e ?? { id: "", rev: "", name: "", vars: [] });
    s.editing = { env: { id: one.id, rev: one.rev, name: one.name, vars: one.vars }, was: "" };
    s.editing.was = JSON.stringify(s.editing.env);
    draw();
  },
  /** @param {Env | undefined} e */
  otherEnv: (e) => envChanged() ? host.ask("Бросить правки окружения?", "Они не сохранены.", "Бросить", "danger", () => does.editEnv(e)) : does.editEnv(e),
  async saveEnv() {
    const e = s.editing;
    if (!e) return;
    const b = await change({ do: "save-env", env: { ...e.env, vars: e.env.vars.filter((v) => v.name || v.value) } });
    if (!b) return;
    const now = b.environments.find((x) => x.id === b.saved?.id);
    if (now && !s.env) does.pickEnv(now.id);
    if (s.editing === e) does.editEnv(now);
    host.toast("Окружение сохранено");
  },
  /** @param {string} title @param {string} text @param {object} q @param {string} done */
  drop: (title, text, q, done) => host.ask(title, text, "Удалить", "danger", async () => {
    if (!await change(q)) return;
    host.toast(done);
    if (s.panel === "env") does.editEnv(book.environments[0]);
    look(0);
  }),
};
/** @typedef {typeof does} Does */

/** @param {HTMLElement} main @param {string} link @param {Host} by */
export function show(main, link, by) {
  host = by;
  const fresh = root !== main;
  root = main;
  if (!fresh && back === link) return;
  back = link;
  draw();
  if (!fresh) return;
  reload();
  $("#q-url")?.focus();
}

/** Уход из раздела: идущее остановлено, секреты и ответы стерты. */
export function leave() {
  if (!root) return;
  render(null, root);
  root = null;
  turn++;
  asked++;
  clearTimeout(timer);
  s = start();
  told = false;
  // @ts-ignore: описания CSS.highlights нет в выбранной версии типов
  window.CSS?.highlights?.clear();
  post("clear", { seq: ++seq });
}

/** Окно закрыли: раздел остается на месте пустым. */
export function wipe() {
  const main = root, link = back;
  if (!main) return;
  leave();
  back = "";
  show(main, link, host);
}

/** Что пропадет при уходе, словами. */
export const losing = () => !root ? "" : s.phase === "wait" ? "Запрос еще идет. Он остановится, но сервер мог уже его выполнить." : dirty() ? "Запрос не сохранен и сотрется." : "";

/** Клавиши раздела. Вернет true, если общее действие окна не нужно. @param {KeyboardEvent} e @param {boolean} command */
export function key(e, command) {
  const el = e.target instanceof HTMLElement ? e.target : null;
  if (command) {
    /** @type {Record<string, () => unknown>} */
    const keys = { Enter: () => !e.repeat && send(), KeyS: () => !s.panel && does.panel("save"), KeyF: () => $("#q-find")?.focus(), KeyR: () => 0 };
    const run = keys[e.code];
    if (run) { e.preventDefault(); run(); }
    return !!run;
  }
  if (e.code === "Escape") {
    if (s.panel) { e.preventDefault(); const was = s.panel; does.panel(was); $(`[data-panel="${was}"]`)?.focus(); return true; }
    if (el?.matches("textarea, input, select")) { e.preventDefault(); el.blur(); return true; }
    return false;
  }
  if (e.code === "Enter" && el?.id === "q-find") { e.preventDefault(); does.seek(e.shiftKey ? -1 : 1); return true; }
  if (e.code === "Enter" && el?.id === "q-url") { e.preventDefault(); return true; }
  return e.code === "ArrowDown" || e.code === "ArrowUp";
}

setInterval(() => { if (s.phase === "wait") draw(); }, 1000);
