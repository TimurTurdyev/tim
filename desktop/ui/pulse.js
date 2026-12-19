// Наблюдение за сервером в его карточке. Опрашивает Go, здесь только показ и кнопки. Рисует Preact: пока приходят
// ответы, фокус, выделение и прокрутка остаются.
import { h, render } from "./vendor/preact/index.js";
import { ago, count, icon, span } from "./html.js";

/** @import { Login, Pulse, PulseGauge, View } from "./types.js" */
/** @typedef {(what: string, ...args: string[]) => unknown} Act */

const paces = [30, 60, 300], shortTape = 5;
const high = 40, pad = 3;
let every = 30, wide = false;
/** Номер последней команды: по нему Go отличает опоздавшую. */
let turn = 0;
/** За кем просили следить с этой страницы: уйти могут раньше, чем придет первый ответ. */
let mine = "";
/** Какой запуск какого сервера уже просили остановить уходом. */
let left = "";
/** Замер под указателем, время. */
let near = 0;
/** @type {() => void} */
let again = () => {};

/** @param {View["pulseGate"]} g */
const stamp = (g) => [String(g.era), String(turn = Math.max(turn, g.turn) + 1)];
/** Запись входа, как она на экране: другую Go по этому нажатию не возьмет. @param {Login | undefined} l */
const entryOf = (l) => l ? [l.user ?? "", l.host ?? "", l.port ?? ""].join("\n") : "";
/** @param {number} at */
const clock = (at) => new Date(at).toLocaleTimeString("ru");
/** @param {string} name */
const glyph = (name) => h("span", { class: "glyph", dangerouslySetInnerHTML: { __html: icon(name) } });
/** @param {number} s */
const pace = (s) => s < 60 ? `${s} с` : `${s / 60} мин`;
/** @param {number} ms */
const took = (ms) => ms < 1000 ? `${ms} мс` : `${(ms / 1000).toFixed(1)} с`;
/** @param {number} v @param {PulseGauge} g */
const num = (v, g) => g.unit ? `${Math.round(v)}%` : v.toFixed(2);

/** Ушли с карточки - опрос кончается. @param {string | undefined} here за кем смотрит страница @param {boolean} seen его строка не убрана фильтром @param {View} v @param {Act} act */
export function guard(here, seen, v, act) {
  const p = v.pulse;
  if (p?.on && (p.alias !== here || !seen) && `${p.alias} ${p.run}` !== left) { left = `${p.alias} ${p.run}`; mine = p.alias; }
  if (!mine || (mine === here && seen)) return;
  act("pulse-leave", ...stamp(v.pulseGate), mine === here ? "filter" : "");
  mine = "";
  near = 0;
}

/** Точки графика слева направо; где замера не было, линия рвется. @param {PulseGauge} g @param {Pulse} p */
function shape(g, p) {
  const all = p.beats?.map((b, i) => ({ at: b.at, lost: !b.linked, v: g.values?.[i] ?? null })).reverse() ?? [], known = all.flatMap((x) => x.v ?? []);
  let lo = known.length ? Math.min(...known) : 0, hi = known.length ? Math.max(...known) : 0;
  const range = known.length > 1 ? num(lo, g) === num(hi, g) ? `ровно ${num(lo, g)}` : `от ${num(lo, g)} до ${num(hi, g)}` : "";
  if (hi - lo < g.least) { lo = Math.max(0, lo - (g.least - hi + lo) / 2); hi = lo + g.least; }
  const from = all[0]?.at ?? 0, wide = Math.max((all.at(-1)?.at ?? 0) - from, 1);
  const list = all.map((x) => ({ ...x, x: (x.at - from) / wide * 100, y: x.v === null ? 0 : pad + (hi - x.v) / (hi - lo) * (high - 2 * pad) }));
  /** @type {(typeof list)[]} */
  const runs = [];
  list.forEach((x, i) => { if (x.v !== null) { if (i && list[i - 1]?.v !== null) runs.at(-1)?.push(x); else runs.push([x]); } });
  const d = known.length > 1 ? (known.at(-1) ?? 0) - (known[0] ?? 0) : 0, moved = d.toFixed(g.unit ? 1 : 2);
  return { list, runs, range, moved: known.length < 2 ? "" : Number(moved) === 0 ? "ровно" : `${d > 0 ? "+" : ""}${moved}${g.unit ?? ""}` };
}

/** @param {PulseGauge} g @param {Pulse} p */
function chart(g, p) {
  const s = shape(g, p), old = !p.fresh || g.at !== p.beats?.[0]?.at, under = s.list.find((x) => x.at === near), last = s.runs.at(-1)?.at(-1);
  /** @param {PointerEvent} e */
  const aim = (e) => {
    if (!(e.currentTarget instanceof Element)) return;
    const box = e.currentTarget.getBoundingClientRect(), x = (e.clientX - box.left) / box.width * 100;
    const best = s.list.reduce((a, b) => Math.abs(b.x - x) < Math.abs(a.x - x) ? b : a, s.list[0] ?? { at: 0, x: 0 });
    if (best.at !== near) { near = best.at; again(); }
  };
  return [
    h("div", { key: "plot", class: "plot", role: "img", "aria-label": `${g.name} за сеанс: ${s.range || (s.runs.length ? "один замер" : "среди последних замеров его нет")}`, onPointerMove: aim, onPointerLeave: () => { near = 0; again(); } },
      h("svg", { viewBox: `0 0 100 ${high}`, preserveAspectRatio: "none", "aria-hidden": true },
        s.runs.map((r) => h("polyline", { key: r[0]?.at, points: r.map((x) => `${x.x.toFixed(2)},${x.y.toFixed(2)}`).join(" ") }))),
      s.list.filter((x) => x.v === null).map((x) => h("i", { key: `gap ${x.at}`, class: `gap ${x.lost ? "" : "part"}`, style: { left: `${x.x}%` } })),
      s.runs.filter((r) => r.length === 1).map((r) => h("i", { key: `one ${r[0]?.at}`, class: "one", style: { left: `${r[0]?.x}%`, top: `${r[0]?.y}px` } })),
      last && h("i", { key: "last", class: `last-one ${old ? "old" : ""}`, style: { left: `${last.x}%`, top: `${last.y}px` } }),
      under && h("i", { key: "aim", class: "aim", style: { left: `${under.x}%` } })),
    h("div", { key: "legend", class: "legend dim small" }, under ? h("span", null, `${clock(under.at)}: ${under.v === null ? under.lost ? "связи не было" : "сервер не сообщил" : num(under.v, g)}`) : [h("span", { key: "range" }, s.runs.length ? s.range : "среди последних замеров его нет"), h("span", { key: "moved" }, s.moved)]),
  ];
}

/** @param {PulseGauge} g @param {Pulse} p */
function gauge(g, p) {
  const old = !!g.at && g.at !== p.beats?.[0]?.at, tone = old || !p.fresh ? "dim" : g.high ? g.level : "";
  return h("div", { key: g.name, class: "gauge" },
    h("div", { class: "reading" }, h("span", { class: "dim" }, g.name), g.at ? [h("b", { key: "num", class: tone }, g.num), h("span", { key: "note", class: "dim small cut" }, g.note)] : h("span", { class: "dim" }, "сервер не сообщил")),
    g.high && h("div", { class: `small ${tone}` }, g.high),
    old && h("div", { class: "small dim" }, `Последнее известное, ${clock(g.at ?? 0)}, ${ago(g.at ?? 0)}`),
    (p.beats?.length ?? 0) > 1 && g.at ? chart(g, p) : null);
}

/** @param {Pulse} p */
function ahead(p) {
  if (p.asking) return `жду ответа ${span(Math.max(0, Date.now() - p.asking) / 1000)}, не дольше ${p.limit} с`;
  return p.next ? `через ${span(Math.max(0, Math.ceil((p.next - Date.now()) / 1000)))}` : "начинаю";
}

/** @param {Pulse} p @param {boolean} same вход записан так же, как при запуске */
function facts(p, same) {
  const b = p.beats?.[0], end = p.on ? Date.now() : p.ended ?? 0;
  /** @type {[string, string][]} */
  const list = [];
  if (p.on) list.push(["следующий", ahead(p)]);
  if (b) list.push(["ответ", b.linked ? `${ago(b.at)}, за ${took(b.took)}` : `нет, спросили ${ago(b.at)}`]);
  if (p.login && same) list.push(["вход", p.login]);
  list.push(["сеанс", `${p.on ? "идет" : "шел"} ${span(Math.max(0, end - p.started) / 1000)}${p.count ? `, ${count(p.count, "заход", "захода", "заходов")}` : ""}${p.fails ? `, без связи ${p.fails}` : ""}`]);
  return h("dl", { key: "facts", class: "sel" }, list.flatMap(([k, v]) => [h("dt", { key: k }, k), h("dd", { key: `${k}=` }, v)]));
}

/** Те же замеры числами: график без них не прочесть ни вслух, ни с клавиатуры. @param {Pulse} p */
function tape(p) {
  const list = p.beats ?? [], shown = wide ? list : list.slice(0, shortTape);
  if (!list.length) return null;
  return h("div", { key: "tape", class: "tape" }, h("h2", null, "Замеры сеанса"),
    h("table", { class: "sel small" },
      h("thead", null, h("tr", null, ["когда", ...(p.gauges ?? []).map((g) => g.name), "ответ"].map((t) => h("th", { key: t, scope: "col" }, t)))),
      h("tbody", null, shown.map((b, i) => h("tr", { key: b.at, class: b.at === near ? "near" : "" }, h("td", null, clock(b.at)),
        b.text ? h("td", { colSpan: 4, class: b.linked ? "warn" : "bad" }, b.text) : [...(p.gauges ?? []).map((g) => { const v = g.values?.[i] ?? null; return h("td", { key: g.name }, v === null ? "-" : num(v, g)); }), h("td", { key: "took", class: "dim" }, took(b.took))])))),
    list.length > shortTape && h("button", { class: "quiet", "aria-expanded": wide, onClick: () => { wide = !wide; again(); } }, wide ? "Свернуть" : `Показать все ${list.length}`),
    p.count > list.length && h("div", { class: "dim small" }, `В памяти последние ${list.length} из ${p.count}`));
}

/** Куда ведет вход, насколько это видно до запуска. @param {Login | undefined} l */
const leads = (l) => !l?.user || !l.host ? "" : `${l.user}@${l.host}${l.port && l.port !== "22" ? `:${l.port}` : ""}${l.unsure ? ", точно ssh скажет при запуске" : ""}`;

/** @param {HTMLElement} box @param {string} alias @param {Pulse | undefined} p наблюдение за этим сервером @param {View["pulseGate"]} gate @param {Login | undefined} login @param {string} block почему начать нельзя @param {Act} act @param {() => void} redraw */
export function draw(box, alias, p, gate, login, block, act, redraw) {
  again = redraw;
  const on = !!p?.on, v = p?.verdict, entry = entryOf(login), same = !!p && (on || p.entry === entry);
  const start = () => { mine = alias; near = 0; wide = false; act("pulse", ...stamp(gate), alias, String(every), entry, (same && p?.login) || ""); };
  // Одна кнопка на оба случая: фокус остается на ней, а удержанная клавиша не включит и не выключит по кругу.
  const go = h("button", { key: "go", id: "pulse-go", class: on ? "" : "watch", disabled: !on && (!!block || !login), onKeyDown: (/** @type {KeyboardEvent} */ e) => { if (e.repeat) e.preventDefault(); },
    onClick: () => { if (on) act("pulse-stop", ...stamp(gate)); else start(); } }, glyph(on ? "stop" : "eye"), on ? "Остановить" : p ? "Следить снова" : "Следить");
  const pick = !on && h("div", { key: "pick", class: "pick", role: "group", "aria-label": "Как часто заходить" }, paces.map((s) => h("button", { key: s, "aria-pressed": s === every, onClick: () => { every = s; redraw(); } }, pace(s))));
  render(h("div", { key: alias, class: `live ${p ? "open" : ""}` },
    h("div", { key: "top", class: "live-top" }, h("h2", null, on ? `Слежу раз в ${pace(p?.every ?? every)}` : p ? "Остановлено" : "Наблюдение"), go),
    p && v && h("div", { key: "said", class: "said", role: "status" }, h("i", { class: `dot ${v.level} ${p.asking ? "pulse" : ""}` }),
      h("div", null, h("div", { class: `sel ${v.level === "ok" || v.level === "skip" ? "" : v.level}` }, `${v.said.charAt(0).toUpperCase()}${v.said.slice(1)}${v.since ? ` ${span(Math.max(0, (p.on ? Date.now() : p.ended ?? 0) - v.since) / 1000)}` : ""}${v.why ? `: ${v.why}` : ""}`), v.more && h("div", { class: "dim small sel" }, v.more))),
    p?.cut && h("div", { key: "cut", class: "warn sel wrap" }, `Причина: ${p.cut}`),
    p && p.count > 0 && h("div", { key: "gauges", class: "gauges" }, h("h2", { class: p.fresh ? "" : "dim" }, p.head), (p.gauges ?? []).some((g) => g.at) ? (p.gauges ?? []).map((g) => gauge(g, p)) : h("div", { class: "dim" }, "Ни одного замера еще не было")),
    p && facts(p, same),
    !on && block ? h("div", { key: "block", class: "warn wrap" }, block) : pick,
    !on && !block && h("div", { key: "what", class: "dim small" }, `Нагрузка, память и диск / по SSH, пока открыта эта карточка.${!same && leads(login) ? ` Вход: ${leads(login)}.` : ""}`),
    p && tape(p)), box);
}

/** @param {HTMLElement | null} box */
export const leave = (box) => { if (box) render(null, box); };
