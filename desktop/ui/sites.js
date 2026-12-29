// Раздел "Сайты": список и карточка живут, пока приходят ответы. Экран описан один раз от данных, что поменять в нем,
// решает Preact, поэтому фокус, выделение и прокрутка остаются. Внешнее попадает сюда только текстом.
import { h, render } from "./vendor/preact/index.js";
import { ago, icon, span } from "./html.js";
import { commandIn, lineIcon } from "./views.js";

/** @import { Check, Level, Site, SiteEvent, SiteStep, Steps, View } from "./types.js" */
/** @import { Note } from "./told.js" */
/** @typedef {import("./vendor/preact/index.js").ComponentChildren} Kids */

export const groups = ["Ошибки", "Есть замечания", "В порядке", "Не хватает данных"];
const lamps = ["bad", "warn", "ok", "skip"];
const stepLamps = { wait: "skip", ask: "info", done: "ok", fail: "bad", late: "bad", skip: "skip" };
const cols = ["сайт", "сертификат", "почта", "домен"];
const severity = ["bad", "warn", "info", "ok", "skip"];
const day = 864e5, shortLog = 5;

/** Журнал открытого сайта: берется отдельно, когда он на экране. @type {Record<string, { at: number, list: SiteEvent[], error?: string }>} */
const logs = {};
/** У каких сайтов журнал раскрыт целиком. @type {Set<string>} */
const wide = new Set();

/** @param {string} name */
const glyph = (name) => h("span", { class: "glyph", dangerouslySetInnerHTML: { __html: icon(name) } });
/** @param {string} label @param {string} ic @param {string} what @param {string[]} args @param {string} [cls] @param {boolean} [off] */
const button = (label, ic, what, args, cls = "", off = false) => h("button", { key: `${what} ${args.join(" ")}`, class: cls, "data-act": what, "data-args": JSON.stringify(args), disabled: off }, glyph(ic), label);
/** @param {string} label @param {string} line @param {string} [cls] */
const run = (label, line, cls = "") => h("button", { key: `run ${line}`, class: cls, "data-run": line, title: `tim ${line}` }, glyph(lineIcon(line)), label);
/** Кнопка, которая открывает окошко: list, follow или daily. @param {string} label @param {string} ic @param {string} kind @param {string} name @param {boolean} [bare] */
const dialog = (label, ic, kind, name, bare = false) => h("button", { key: `site ${kind}`, "data-site": kind, "data-id": name, title: label, "aria-label": label }, glyph(ic), bare ? null : label);
/** @param {Level | undefined} l */
const ill = (l) => l === "bad" || l === "warn";
/** @param {Site} s @param {string} name */
const check = (s, name) => s.checks?.find((c) => c.name === name);

/** Что с сайтом происходит и насколько свеж ответ. @param {Site} s */
function pulse(s) {
  if (s.steps?.busy) return `по шагам: ${s.steps.list.find((x) => x.state === "ask" && x.id !== "route")?.name ?? "начинаю"}...`;
  if (s.busy) return s.at ? `проверяю, прежний ответ ${ago(s.at)}` : "проверяю...";
  if (!s.open) return "еще не проверяли";
  return `${s.follow ? "слежу, " : s.open.from === "steps" ? "по шагам " : ""}${ago(s.open.at)}`;
}

/** Ответ старше того, что стоит рядом: без давности он читался бы как свежий. @param {Site} s @param {Check | undefined} c */
const before = (s, c) => !!c && c.level !== "skip" && !!s.open && (c.at || s.at) < s.open.at - 60_000 ? c.at || s.at : 0;

/** @param {Site} s @param {boolean} on @param {boolean} stop */
const row = (s, on, stop) => h("div", { key: s.name, class: `row site ${on ? "on" : ""} ${s.group === 3 ? "down" : ""}`, "data-row": s.name, role: "button", tabIndex: stop ? 0 : -1 },
  h("i", { class: `dot ${s.open ? s.open.level : lamps[s.group]} ${s.busy || s.steps?.busy ? "pulse" : ""}` }),
  h("span", { class: "who" }, h("span", { class: "cut", title: s.name }, s.name), h("small", { class: `cut ${s.open && Date.now() - s.open.at > day ? "warn" : "dim"}` }, pulse(s))),
  h("span", { class: `cut ${ill(s.open?.level) && !s.open?.tls ? s.open?.level : "dim"}`, title: s.open?.text }, s.open?.tls ? "-" : s.open?.brief || s.open?.text || "-"),
  cols.slice(1).map((name) => {
    const c = check(s, name), was = before(s, c), text = !c || c.level === "skip" ? "-" : c.text + (c.part ? "?" : "");
    if (name === cols[1] && s.open?.tls) return h("span", { key: name, class: "who", title: s.open.text }, h("span", { class: "cut bad" }, s.open.brief || s.open.text), h("small", { class: "cut dim" }, was ? `${text}, ${ago(was)}` : text));
    return h("span", { key: name, class: was ? "who" : `cut ${ill(c?.level) ? c?.level : "dim"}`, title: was ? `Прежний ответ, ${ago(was)}` : c?.part ? "Прочитано не все" : undefined },
      was ? [h("span", { class: `cut ${ill(c?.level) ? c?.level : "dim"}` }, text), h("small", { class: "cut dim" }, ago(was))] : text);
  }));

/** @param {HTMLElement} box @param {{ title: string, items: Site[] }[]} list @param {string | undefined} on @param {string} empty @param {boolean} first список пуст, а не отфильтрован @param {NonNullable<View["sitesOdd"]>} odd */
export function drawRows(box, list, on, empty, first, odd) {
  const all = list.flatMap((g) => g.items), stop = all.some((s) => s.name === on) ? on : all[0]?.name;
  const rest = odd.length ? [h("div", { key: "odd", class: "head" }, "Не проверяются", h("i", null, odd.length)), ...odd.map((o) => h("div", { key: `odd ${o.item}`, class: "odd" },
    h("div", { class: "grow" }, h("div", { class: "cut" }, o.host), h("small", { class: "warn wrap" }, o.why)), dialog("Исправить", "edit", "edit", o.item)))] : [];
  const held = document.activeElement instanceof HTMLElement && box.contains(document.activeElement) ? document.activeElement : null;
  render(all.length || rest.length ? [...list.flatMap((g) => [h("div", { key: g.title, class: "head" }, g.title, h("i", null, g.items.length)), ...g.items.map((s) => row(s, s.name === on, s.name === stop))]), ...rest]
    : h("div", { key: "empty", class: "empty" }, empty, first && h("p", { class: "side" }, dialog("Добавить сайт", "plus", "add", ""))), box);
  // Строка, переехавшая в другую группу, в WebKit теряет фокус.
  if (held?.isConnected && document.activeElement !== held) held.focus({ preventScroll: true });
}

/** @param {SiteStep} s */
const step = (s) => h("li", { key: s.id, class: `hop is-${s.state}`, "data-step-id": s.id },
  h("i", { class: `dot ${s.state === "done" && ill(s.level) ? s.level : stepLamps[s.state]}` }), h("b", null, s.name),
  h("div", null,
    h("div", { class: s.state === "fail" || s.state === "late" ? "bad" : s.state === "done" ? (ill(s.level) ? s.level : "") : "dim" },
      s.state === "ask" ? "Жду ответа..." : s.state === "wait" ? "В очереди" : s.text),
    s.rule && h("div", { class: "dim small" }, s.rule),
    s.note && h("div", { class: "dim small" }, s.note),
    s.was && h("div", { class: "dim small" }, `Прошлый ответ: ${s.was.text}, ${ago(s.was.at)}`)));

/** @param {Site} s @param {Steps} p */
const ladder = (s, p) => h("div", { key: "steps", class: "hops", role: "group", "aria-label": "Проверка по шагам" },
  h("div", { role: "status", class: "hop-result wrap" },
    h("div", { class: "dim small" }, p.busy ? "Проверяю по шагам" : `Проверка по шагам${p.ended ? " " + new Date(p.ended).toLocaleString("ru-RU") : ""}`),
    h("h2", { class: p.busy ? "info" : p.level }, !p.busy && s.open && s.open.from !== "steps" ? h("span", { class: "dim" }, "Ранее. ") : "",
      p.busy ? `Жду ответа: ${p.list.find((x) => x.state === "ask" && x.id !== "route")?.name ?? "начинаю"}...` : p.stop ? `Остановилось на шаге ${p.stop}` : p.text),
    h("div", { class: "dim small" }, p.busy ? "Прошлые ответы видны до получения новых" : 'Для проверки почты и срока регистрации домена нажми "Обновить мониторинг".')),
  (p.caveats ?? []).map((t) => h("p", { key: t, class: "caveat wrap" }, t)),
  h("ol", { class: "sel" }, p.list.map(step)),
  !p.busy && p.fix && h("p", { class: "info wrap" }, p.fix),
  h("p", { class: "dim small" }, p.busy || p.proxy || p.caveats?.length ? "" : `Это один запрос с этой машины${p.tunnel ? " через VPN" : ""}: как сайт открывается у других, по нему не узнать.`));

/** Беда и что с ней делать. Сказанное первой фразой карточки не повторяется. @param {Check} c @param {string} said */
const cause = (c, said) => h("div", { key: c.name, class: "finding" }, h("i", { class: `dot ${c.level}` }),
  h("div", null, h("b", null, `${c.name}: ${c.text}`), c.why && c.why !== c.text && c.why.toLowerCase() !== said.toLowerCase() && h("p", null, c.why), c.fix && h("p", { class: "info" }, c.fix)));

/** Все проверки с их временем; у почты - каждая запись отдельно. @param {Site} s */
const facts = (s) => h("dl", { key: "facts", class: "sel" }, (s.checks ?? []).filter((c) => c.level !== "skip" || c.name !== "домен").flatMap((c) => [
  h("dt", { key: c.name }, c.name),
  h("dd", { key: `${c.name}=`, class: ill(c.level) ? c.level : "" }, c.level === "skip" ? "не проверено" : c.text, c.part && c.level !== "skip" ? ", прочитано не все" : "", c.at ? h("small", { class: "dim" }, ` ${ago(c.at)}`) : ""),
  ...(c.parts ?? []).flatMap((p) => [h("dt", { key: p.name, class: "sub" }, p.name),
    h("dd", { key: `${p.name}=`, class: ill(p.level) ? p.level : p.level === "skip" ? "dim" : "" }, p.level === "skip" ? "DNS не ответил" : p.level === "ok" ? "в порядке" : p.why || "есть замечание",
      p.old && h("small", { class: "dim" }, ` прежний ответ, ${ago(p.at ?? 0)}`))]),
]));

/** Наблюдение: как часто, сколько уже и что ответили последний раз. @param {Site} s @param {NonNullable<Site["follow"]>} f */
const watching = (s, f) => h("div", { key: "follow", class: "log" },
  h("h2", null, `Слежу раз в ${span(f.every)}`),
  h("div", { class: f.state === "down" && !f.hidden ? "bad" : "" }, f.hidden ? "Сайта не видно, вместо него отвечает защита" : f.state === "down" ? `Лежит ${span((Date.now() - (f.held ?? 0)) / 1000)}` : f.state === "up" ? `Работает${f.count > 1 ? ` ${span((Date.now() - (f.held ?? 0)) / 1000)}` : ""}` : f.count ? "Ответа нет, проверяю еще раз" : "Жду первого ответа"),
  f.count > 0 && h("div", { class: "dim small" }, `Последний ответ ${f.text}, ${ago(f.asked ?? 0)}`, h("br", null), `Всего ответов: ${f.count}, наблюдение начато ${ago(f.started)}`),
  h("div", { class: "dim small" }, "Пока tim запущен, даже с закрытым окном"),
  h("div", { class: "side" }, button("Остановить", "stop", "follow-stop", [s.name]), dialog("Интервал", "clock", "follow", s.name)));

const kinds = { check: "проверка", steps: "по шагам", watch: "наблюдение" }, froms = { app: "", cli: ", в терминале", daily: ", по расписанию" };
/** @param {SiteEvent} e */
const happened = (e) => {
  const worst = [...e.items].sort((a, b) => severity.indexOf(a.level) - severity.indexOf(b.level))[0], what = e.kind === "check" ? e.items.find((i) => i.name === "сайт") : e.items[0];
  const main = what && what.level !== "skip" ? what : worst;
  return h("li", { key: `${e.kind} ${e.asked}` }, h("i", { class: `dot ${main?.level ?? "skip"}` }),
    h("div", null, h("div", null, main?.level === "skip" ? "ответа нет" : main?.text), e.changes?.map((c) => h("div", { key: c, class: "small" }, c)), h("div", { class: "dim small", title: new Date(e.asked).toLocaleString("ru") }, `${ago(Date.parse(e.asked))}, ${kinds[e.kind]}${froms[e.from]}`)));
};

/** @param {Site} s */
function past(s) {
  const log = logs[s.name], list = log?.list ?? [], all = wide.has(s.name);
  return h("div", { key: "log", class: "log" }, h("h2", null, "История"),
    log?.error ? h("div", { class: "warn" }, log.error) : !list.length ? h("div", { class: "dim" }, log ? "Пока пусто: сюда попадут новые проверки" : "Читаю...") : h("ol", { class: "sel" }, (all ? list : list.slice(0, shortLog)).map(happened)),
    list.length > shortLog && h("button", { class: "quiet", "data-log": s.name, "aria-expanded": all }, all ? "Свернуть" : `Показать все ${list.length}`));
}

/** @param {Note | null} n */
const told = (n) => n && h("div", { key: "told", class: `told ${n.tone}`, role: "status" }, h("div", { class: "dim small" }, `tim ${n.line}${n.busy ? "" : `, ${ago(n.at)}`}`),
  n.lines.map((l) => h("div", { key: l.text, class: `${l.tone} wrap` }, l.text)), n.left && h("div", { class: "dim" }, n.left));

/** Первая фраза карточки - только про то, открывается ли сайт. @param {Site} s @returns {[string, string]} */
function headline(s) {
  const o = s.open, at = s.steps?.busy ? s.steps.list.find((x) => x.state === "ask" && x.id !== "route")?.name : "";
  if (s.steps?.busy) return ["info", `Проверяю, открывается ли${at ? `: ${at}` : ""}...`];
  if (s.busy) return ["info", "Проверяю сайт, сертификат, почту и домен..."];
  if (!o) return ["dim", "Открывается ли, еще не проверяли"];
  return o.level === "bad" ? ["bad", `Не открывается. ${o.text}`] : o.level === "warn" ? ["warn", `Отвечает с замечанием. ${o.text}`] : ["ok", `Отвечает: ${o.text}`];
}

/** Все, что знает мониторинг, вместе с действиями. @param {Site} s @param {Note | null} n */
export function monitoring(s, n) {
  // Причина отказа сайта уже в первой фразе, если ее назвала более новая проверка по шагам.
  const list = [...s.checks ?? []].filter((c) => ill(c.level) && !(c.name === "сайт" && s.open?.from !== "check")).sort((a, b) => severity.indexOf(a.level) - severity.indexOf(b.level) || cols.indexOf(a.name) - cols.indexOf(b.name));
  const [tone, text] = headline(s), closed = s.open?.level === "bad", busy = !!s.steps?.busy, asking = busy || s.busy;
  /** @type {Record<string, [string, string]>} */
  const runs = { сертификат: ["Разобрать сертификат", `cert ${s.name}`], почта: [s.mail === s.name ? "Разобрать почту" : `Разобрать почту ${s.mail}`, `mail ${s.mail}`], домен: ["Разобрать домен", `domain ${s.name} --fast`] };
  const why = closed || !s.open ? "" : list.find((c) => runs[c.name])?.name ?? "", main = runs[why];
  const have = [...Object.values(runs).map((r) => r[1]), `why ${s.name}`, `domain ${s.name}`, `audit ${s.name}`, `site steps ${s.name}`];
  const other = [...new Set(list.map((c) => commandIn(c.fix)))].filter((c) => c && !have.includes(c));
  const missed = (s.checks ?? []).filter((c) => c.part || (c.level === "skip" && c.name !== "домен")).map((c) => c.name);
  const walk = busy ? button("Остановить", "stop", "steps-stop", [s.name]) : button(s.steps ? "Повторить по шагам" : "Проверить по шагам", "steps", "steps", [s.name]);
  /** @param {string} cls */
  const check = (cls) => button(s.busy ? "Проверяю..." : "Обновить мониторинг", "refresh", "sites", [s.name], cls, s.busy);
  return [
    h("div", { key: "title", class: "titled" }, h("div", { class: "named" }, h("div", { class: `${tone} sel` }, text), dialog("Изменить или убрать из списка", "edit", "edit", s.name, true)), h("div", { class: `small ${s.open && Date.now() - s.open.at > day ? "seen warn" : "dim"}` }, s.open ? `${asking ? `До этого: ${s.open.brief || s.open.text}` : "С этой машины"}, ${s.open.from === "steps" ? "проверка по шагам" : s.open.from === "watch" ? "наблюдение" : "обычная проверка"} ${ago(s.open.at)}` : "")),
    told(n),
    list.length > 0 && h("div", { key: "causes", class: "causes sel" }, list.map((c) => cause(c, s.open?.text ?? ""))),
    !asking && !list.length && s.at > 0 && !ill(s.open?.level) && h("div", { key: "calm", class: missed.length ? "dim" : "ok" }, missed.length ? `Замечаний нет, но проверено не все: ${missed.join(", ")}` : "Замечаний нет"),
    h("div", { key: "main", class: "side" }, closed ? run("Почему", `why ${s.name}`) : main ? run(...main) : check(""), s.follow ? null : dialog("Следить", "eye", "follow", s.name)),
    s.follow && watching(s, s.follow),
    h("div", { key: "walk", class: "side" }, walk),
    s.steps && ladder(s, s.steps),
    h("div", { key: "more", class: "more" }, closed || main ? check("") : null,
      Object.entries(runs).filter(([k]) => k !== why).map(([, r]) => run(...r)), run("Аудит снаружи", `audit ${s.name}`), other.map((c) => run(`tim ${c}`, c)),
      button("Открыть в браузере", "open", "site", [s.name])),
    s.checks?.length ? h("div", { key: "checks", class: "log" }, h("h2", null, "Последняя проверка"), s.at > 0 && h("div", { class: `small seen ${Date.now() - s.at > day ? "warn" : "dim"}` }, `Проверено ${ago(s.at)}`), facts(s),
      s.checks.filter((c) => c.retry || c.unread).map((c) => h("div", { key: c.name, class: "warn small" }, c.retry ? `${c.name}: DNS ответил не на все. Не прочитано: ${c.retry.unread}, взято из ответа ${ago(c.retry.since)}` : `${c.name}: DNS не ответил про ${c.unread}`))) : null,
    past(s),
  ];
}

/** @param {HTMLElement} box @param {Site | undefined} s @param {boolean} star @param {Note | null} n @param {string} hint @param {number} changed @param {() => void} again */
export function drawCard(box, s, star, n, hint, changed, again) {
  render(s ? h("div", { key: s.name, class: "card" }, h("div", { key: "name", class: "named" }, h("h1", { class: "sel wrap" }, s.name),
    h("button", { "data-star": s.name, "aria-pressed": star, title: star ? "Убрать из избранного" : "В избранное, до закрытия окна", "aria-label": "Избранное" }, h("span", { class: `glyph ${star ? "w-star" : ""}` }, glyph("star")))),
    h("div", { key: "open", class: "side" }, h("button", { class: "main", "data-go": "once", "data-id": s.name, "data-tab": "" }, glyph("globe"), "Открыть карточку")), monitoring(s, n)) : h("div", { key: "empty", class: "empty" }, hint), box);
  if (s) ensure(s.name, changed, again);
}

/** Журнал сайта на экране. @param {string} name @param {number} changed когда менялся журнал @param {() => void} again */
export function ensure(name, changed, again) {
  if (logs[name]?.at !== changed) load(name, changed, again);
}

/** @param {string} name @param {number} at @param {() => void} again */
async function load(name, at, again) {
  logs[name] = { at, list: logs[name]?.list ?? [] };
  /** @type {{ list?: SiteEvent[], error?: string }} */
  let got;
  try {
    got = await (await fetch(`/api/site/log?${new URLSearchParams({ name })}`)).json();
  } catch {
    got = { error: "История не прочитана: tim не ответил" };
  }
  if (logs[name]?.at !== at) return;
  logs[name] = { at, list: got.list ?? [], error: got.error };
  again();
}

/** @param {string} name */
export const flip = (name) => { if (!wide.delete(name)) wide.add(name); };

/** Раздел ушел с экрана. @param {(HTMLElement | null)[]} boxes */
export const leave = (boxes) => { for (const b of boxes) if (b) render(null, b); };

/** @param {View} v @param {string} q */
export const found = (v, q) => {
  const list = (v.sites ?? []).filter((s) => s.name.toLowerCase().includes(q)), star = (/** @type {Site} */ s) => !!v.stars?.includes(s.name);
  return [{ title: "Избранное", items: list.filter(star) }, ...groups.map((title, i) => ({ title, items: list.filter((s) => s.group === i && !star(s)) }))].filter((g) => g.items.length);
};
