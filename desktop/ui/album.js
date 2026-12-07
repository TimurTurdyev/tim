// Очередь картинок внутри "Сжать картинку": список файлов, ход и итог. Сами файлы читает и пишет программа.
import { bytes, count, esc, icon, put } from "./html.js";

/** @import { Album, AlbumPicture } from "./types.js" */
/** Чего очередь хочет от инструмента. @typedef {{ cap: () => Element | null, out: () => Element | null, opts: () => Record<string, string>, toast: (text: string) => void, changed: () => void, ask: (title: string, text: string, yes: string, run: () => void) => void }} Host */

const every = 350;
/** @type {Host} */
let host;
/** @type {Album | null} */
let now = null;
let timer = 0, shown = false;
/** Настройки поменяли после того, как очередь закончилась. */
let stale = false;
/** Уборка прежней очереди: новое чтение ждет ее. @type {Promise<unknown>} */
let cleaned = Promise.resolve();

/** @param {string} name @param {object} [arg] @returns {Promise<Partial<Album>>} */
const post = async (name, arg = {}) => (await fetch(`/api/pics/${name}`, { method: "POST", body: JSON.stringify(arg), cache: "no-store" })).json();

export const on = () => !!now?.known;
export const busy = () => !!now?.busy;

/** Инструмент открыт: если очередь уже идет, она сразу видна. @param {Host} by */
export async function enter(by) {
  host = by;
  shown = true;
  await cleaned;
  await read();
}

/** Уход: законченная очередь забывается, а идущая работает дальше. */
export function leave() {
  clearTimeout(timer);
  shown = false;
  if (now && !now.busy) forget();
}

function forget() {
  now = null;
  stale = false;
  cleaned = post("clear");
  return cleaned;
}

/** Программа сообщила о перемене; text - итог для тех, кто смотрит не сюда. @param {string} [text] */
export async function told(text) {
  if (shown) return read();
  return text;
}

export async function read() {
  clearTimeout(timer);
  const fresh = await (await fetch("/api/pics", { cache: "no-store" })).json();
  if (!shown) return;
  take(fresh);
}

/** @param {Album} fresh */
function take(fresh) {
  const was = on(), scan = now?.scan;
  now = fresh;
  if (fresh.known && !fresh.busy && !fresh.ended && !was) rename();
  if (was !== on() || on() || !!scan !== fresh.scan) host.changed();
  if (fresh.busy || fresh.scan) timer = setTimeout(read, every);
}

/** @param {string} name @param {object} [arg] */
async function go(name, arg = {}) {
  // Большая папка читается долго: пока ответа нет, об этом расскажет обычное чтение.
  timer = setTimeout(read, every);
  const answer = await post(name, { opt: host.opts(), ...arg });
  if (!shown) return;
  if (answer.known === undefined) { host.toast(answer.error ?? "Не вышло"); return read(); }
  stale = false;
  clearTimeout(timer);
  take(/** @type {Album} */ (answer));
}

const rename = () => go("names");
/** Поменяли настройку: имена зависят от формата, а готовую очередь можно сжать заново. */
export function tuned() {
  if (!now || now.busy) return;
  if (now.ended) { stale = true; draw(); } else rename();
}

/** @type {Record<string, () => unknown>} */
export const does = {
  "q-files": () => go("pick", { folder: false }),
  "q-folder": () => go("pick", { folder: true }),
  "q-out": () => go("out"),
  "q-start": () => go("start"),
  "q-again": async () => { await go("again"); if (on() && !now?.ended) await go("start"); },
  "q-stop": () => go("stop"),
  "q-open": () => go("open"),
  "q-new": async () => { await forget(); await read(); host.changed(); },
};

/** Убрать очередь, а идущую сначала остановить с согласия человека. @param {() => void} then */
export function drop(then) {
  const run = async () => { await forget(); then(); };
  if (busy()) host.ask("Остановить очередь?", "Готовые картинки останутся в папке, остальные сжаты не будут.", "Остановить", run);
  else run();
}

/** @param {number} a @param {number} b */
function gain(a, b) {
  const diff = a ? Math.round((b / a - 1) * 100) : 0;
  return `<span class="${diff > 0 ? "warn" : diff < 0 ? "ok" : "dim"}">${diff > 0 ? "+" : ""}${diff}%</span>`;
}

/** @param {AlbumPicture} p */
function row(p) {
  const mark = { wait: "skip", work: "info pulse", done: "ok", failed: "bad" }[p.state];
  const size = p.after ? `<span class="right">${bytes(p.after)}</span><span class="right">${gain(p.before, p.after)}</span>` : "<span></span><span></span>";
  const to = p.state === "failed" ? `<span class="cut bad" title="${esc(p.error)}">${esc(p.error)}</span>` : `<span class="cut ${p.state === "done" ? "" : "dim"}" title="${esc(p.name)}">${esc(p.name)}</span>`;
  return `<div class="row pic ${p.state}"><i class="dot ${mark}"></i><span class="cut" title="${esc(p.show)}">${esc(p.show)}</span>${to}<span class="right dim">${bytes(p.before)}</span>${size}</div>`;
}

/** @param {string} level @param {string} text */
const say = (level, text) => `<div class="say ${level}"><i class="dot"></i><span>${esc(text)}</span></div>`;

/** Одинаковые оговорки складываются в одну строку. @param {Album} a */
function notes(a) {
  /** @type {Map<string, number>} */
  const all = new Map();
  for (const p of a.pictures ?? []) for (const n of p.notes ?? []) all.set(n, (all.get(n) ?? 0) + 1);
  const pictures = (/** @type {number} */ n) => count(n, "картинка", "картинки", "картинок");
  return (a.error ? say("bad", a.error) : "") + (a.stopped ? say("warn", `Остановлено. Готовые остались, не дошла очередь до ${a.total.left}`) : "")
    + (a.links ? say("info", `Ссылки пропущены: ${a.links}`) : "") + (a.closed ? say("warn", `Папки не прочитались: ${a.closed}`) : "")
    + (a.old?.length ? say("info", `Прежние результаты пропущены: ${a.old.join(", ")}`) : "") + [...all].map(([text, n]) => say("warn", `${text} - ${pictures(n)}`)).join("");
}

const button = (/** @type {string} */ does, /** @type {string} */ text, cls = "") => `<button class="${cls}" data-t="${does}">${text}</button>`;

/** @param {Album} a */
function cap(a) {
  const all = a.pictures?.length ?? 0, t = a.total, ready = t.done + t.failed, folder = `<span class="dim cut" title="${esc(a.out)}">в папку ${esc(a.folder)}</span>`;
  if (a.busy) return `<h2>${ready} из ${all}</h2><div class="meter wide"><u><i style="width: ${Math.round(ready / all * 100)}%"></i></u></div>${folder}<span class="grow"></span>${button("q-stop", "Остановить", "danger")}`;
  if (a.ended) {
    return `<h2>Готово ${t.done} из ${all}</h2>${t.done ? `<span class="dim sum-up">${bytes(t.before)} -> ${bytes(t.after)}</span><b>${gain(t.before, t.after)}</b>` : ""}${folder}<span class="grow"></span>${button("q-new", "Новая очередь")}`
      + (t.left ? button("q-start", "Продолжить", "main") : stale ? button("q-again", "Сжать заново", "main") : "") + (t.done ? button("q-open", "Открыть папку", t.left || stale ? "" : "main") : "");
  }
  return `<h2>${count(all, "картинка", "картинки", "картинок")}</h2>${folder}${button("q-out", "Другая папка", "quiet")}<span class="grow"></span>${button("q-new", "Убрать")}${t.left ? button("q-start", `Сжать ${t.left}`, "main") : ""}`;
}

/** Рисует очередь на месте результата. */
export function draw() {
  if (!now || !shown) return;
  put(host.cap(), cap(now));
  put(host.out(), `<div class="album" tabindex="0"><div class="cols pic"><span></span><span>Файл</span><span>Результат</span><span class="right">Было</span><span class="right">Стало</span><span></span></div>${notes(now)}${(now.pictures ?? []).map(row).join("")}</div>`);
}

/** Начало инструмента: одна картинка или сразу много. */
/** @param {boolean} one в быстром окне - только одна картинка */
export const invite = (one) => `<div class="invite"><div class="steps"><button class="main" data-t="pick">Выбрать картинку</button>${one ? "" : button("q-files", "Несколько") + button("q-folder", `${icon("folder")}Папка`)}</div><span class="dim">или перетащи сюда. Исходные файлы не изменятся</span><span class="small dim">JPEG до 64 мегапикселей и 32 МБ, PNG, WebP, GIF, BMP, TIFF до 20 мегапикселей и 16 МБ.${one ? " Много картинок сразу - в основном окне" : " В очереди до 500 картинок"}</span></div>`;
export const scanning = () => now?.scan ? `<div class="invite"><span class="dim pulse">Смотрю, что в папке</span>${button("q-stop", "Остановить")}</div>` : "";
