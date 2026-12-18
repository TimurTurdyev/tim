// Экран запроса: слева что уйдет, справа что пришло. Чужой ответ попадает сюда только текстом.
import { h } from "./vendor/preact/index.js";
import { bytes, icon, span } from "./html.js";
import { panel } from "./requestbook.js";
import { auths, bodies, hidden, methods } from "./requestdraft.js";
import { changes, code } from "./toolview.js";

/** @import { Answer, Book, Pair } from "./types.js" */
/** @import { Does, State } from "./requests.js" */
/** @typedef {{ s: State, book: Book, back: string, does: Does }} View */
/** @typedef {import("./vendor/preact/index.js").ComponentChildren} Kids */

/** @param {string} name */
export const glyph = (name) => h("span", { class: "glyph", dangerouslySetInnerHTML: { __html: icon(name) } });
/** Кнопка со значком; без подписи она остается в подсказке. @param {string} label @param {string} ic @param {() => unknown} run @param {{ cls?: string, bare?: boolean, off?: boolean, on?: boolean, title?: string, panel?: string }} [o] */
export const button = (label, ic, run, o = {}) => h("button", { class: `${o.cls ?? ""} ${o.bare ? "only" : ""}`, title: o.title ?? (o.bare || o.panel ? label : undefined), "aria-label": o.bare || o.panel ? label : undefined, disabled: o.off, "aria-pressed": o.on, "data-panel": o.panel, onClick: () => { run(); } },
  ic && glyph(ic), !o.bare && h("span", { class: ic ? "lbl" : "" }, label));
/** @param {string} label @param {string} value @param {[string, string][]} list @param {(v: string) => void} set @param {object} [more] */
export const select = (label, value, list, set, more = {}) => h("select", { "aria-label": label, title: label, value, onChange: (/** @type {Event} */ e) => set(/** @type {HTMLSelectElement} */ (e.currentTarget).value), ...more }, list.map(([v, t]) => h("option", { key: v, value: v, selected: v === value }, t)));
/** @param {string} label @param {string} value @param {(v: string) => void} set @param {object} [more] */
export const input = (label, value, set, more = {}) => h("input", { type: "text", "aria-label": label, placeholder: label, value, spellcheck: false, autocomplete: "off", autocapitalize: "off", onInput: (/** @type {Event} */ e) => set(/** @type {HTMLInputElement} */ (e.currentTarget).value), ...more });

/** Секретное поле прикрыто точками, а не type=password: так не приходит автозаполнение. @param {View} v @param {string} id @param {string} label @param {string} value @param {(v: string) => void} set */
function veiled({ s, does }, id, label, value, set) {
  const open = s.seen.has(id);
  return [input(label, value, set, { key: id, class: open ? "mono" : "mono veiled" }), button(open ? "Скрыть" : "Показать", "eye", () => { if (open) s.seen.delete(id); else s.seen.add(id); does.draw(); }, { bare: true, cls: "quiet peek", on: open })];
}

/** Строки параметров или заголовков; последняя пустая всегда под рукой. @param {View} v @param {"query" | "headers"} kind */
function pairs(v, kind) {
  const list = v.s.draft[kind], header = kind === "headers", name = header ? "Заголовок" : "Параметр";
  /** @param {number} i @param {Partial<Pair> | null} part */
  const put = (i, part) => {
    const next = [...list];
    if (!part) { next.splice(i, 1); v.does.cover(kind); } else next[i] = { ...(next[i] ?? { name: "" }), ...part };
    v.does.edit({ [kind]: next });
  };
  return h("div", { class: "q-rows" }, [...list, /** @type {Pair} */ ({ name: "" })].map((p, i) => {
    const last = i === list.length, secret = hidden(p, header), id = `${kind}${i}`;
    return h("div", { key: i, class: `q-pair ${p.off ? "off" : ""}` },
      h("input", { type: "checkbox", checked: !p.off, disabled: last, "aria-label": `${name} ${i + 1} отправлять`, title: "Отправлять", onChange: () => put(i, { off: !p.off }) }),
      input(name, p.name, (x) => put(i, { name: x }), { class: "mono" }),
      secret ? veiled(v, id, "Секрет, не сохраняется", p.value ?? "", (x) => put(i, { value: x, bare: false })) : input("Значение", p.value ?? "", (x) => put(i, { value: x, bare: false }), { class: "mono" }),
      !last && [!secret || p.secret ? button("Секрет: не хранить значение", "lock", () => put(i, { secret: !p.secret }), { bare: true, cls: "quiet peek", on: !!p.secret }) : h("span", { class: "q-lock", title: "По имени это секрет, значение не сохраняется" }, glyph("lock")),
        button("Убрать", "close", () => put(i, null), { bare: true, cls: "quiet" })]);
  }), header && h("p", { class: "dim small" }, "Host, Content-Length и другие служебные заголовки tim ставит сам"));
}

/** @param {View} v */
function body({ s, does }) {
  const d = s.draft, crlf = d.body.includes("\r");
  return [h("div", { key: "tools", class: "q-tools" }, select("Вид тела", d.body_kind, bodies, (x) => does.edit({ body_kind: x })), h("span", { class: "grow dim small cut" }, crlf ? "Переводы строк Windows сохранятся, пока не правишь" : ""),
    d.body_kind === "json" && button("Отступы", "indent", does.format, { cls: "quiet", off: !d.body, title: "Расставить отступы, данные не меняются" })),
  d.body_kind ? h("textarea", { key: "body", id: "q-body", class: "mono", "aria-label": "Тело запроса", placeholder: d.body_kind === "json" ? '{ "name": "{{name}}" }' : "Текст, {{переменные}} подставятся", spellcheck: false, autocomplete: "off", autocapitalize: "off",
    value: crlf ? d.body.replace(/\r\n?/g, "\n") : d.body, onInput: (/** @type {Event} */ e) => does.edit({ body: /** @type {HTMLTextAreaElement} */ (e.currentTarget).value }) })
    : h("div", { key: "none", class: "empty" }, "Запрос уйдет без тела")];
}

/** @param {View} v */
function auth(v) {
  const a = v.s.draft.auth, put = (/** @type {Partial<typeof a>} */ part) => v.does.edit({ auth: { ...a, ...part } });
  return h("div", { class: "q-form" }, h("label", null, "Вид"), select("Авторизация", a.kind, auths, (kind) => put({ kind })),
    a.kind === "key" && [h("label", null, "Заголовок"), input("X-API-Key", a.header, (header) => put({ header }), { class: "mono" })],
    a.kind === "basic" && [h("label", null, "Имя"), input("Имя", a.user, (user) => put({ user }), { class: "mono" })],
    a.kind && [h("label", null, a.kind === "basic" ? "Пароль" : a.kind === "key" ? "Ключ" : "Токен"), h("div", { class: "q-veil" }, veiled(v, "auth", "Значение или {{переменная}}", a.value, (value) => put({ value }))),
      h("p", { class: "dim small" }, `${a.kind === "basic" ? "Имя и пароль живут" : "Значение живет"} до ухода из раздела или смены цели и на диск не ${a.kind === "basic" ? "пишутся" : "пишется"}`)]);
}

/** Переменные, которых нет в окружении или которые в нем секретные. @param {View} v */
const wanted = ({ s }) => [...new Set([...Object.keys(s.values), ...s.plan.missing])];
/** @param {View} v */
function values(v) {
  const names = wanted(v);
  return names.length ? h("div", { class: "q-form" }, names.map((n) => [h("label", { key: n, class: "cut", title: n }, n), h("div", { key: `${n} `, class: "q-veil" }, veiled(v, `var ${n}`, "Значение на этот запуск", v.s.values[n] ?? "", (x) => v.does.value(n, x)))]),
    h("p", { class: "dim small" }, "На диск не пишутся. Обычные значения удобнее держать в окружении")) : h("div", { class: "empty" }, "Все переменные запроса известны");
}

/** @param {View} v */
function left(v) {
  const { s, does } = v, d = s.draft, lack = s.plan.missing.length, count = (/** @type {Pair[]} */ list) => list.filter((p) => !p.off && (p.name || p.value)).length;
  /** @type {[string, string, number | string][]} */
  const tabs = [["body", "Тело", ""], ["query", "Параметры", count(d.query) || ""], ["headers", "Заголовки", count(d.headers) || ""], ["auth", "Доступ", d.auth.kind ? "\u2022" : ""]];
  if (wanted(v).length || s.tab === "values") tabs.push(["values", "Значения", lack || ""]);
  return h("div", { class: "pane", id: "q-left" }, tablist(tabs, s.tab, (tab) => does.set({ tab }), lack ? "values" : ""),
    h("div", { class: "q-body" }, s.tab === "query" ? pairs(v, "query") : s.tab === "headers" ? pairs(v, "headers") : s.tab === "auth" ? auth(v) : s.tab === "values" ? values(v) : body(v)));
}

/** @param {[string, string, number | string][]} list @param {string} on @param {(id: string) => void} pick @param {string} [warn] @param {Kids} [more] */
const tablist = (list, on, pick, warn, more) => h("div", { class: "q-tabs" }, h("div", { role: "tablist" }, list.map(([id, t, n]) => h("button", { key: id, role: "tab", "aria-selected": id === on, class: "quiet", onClick: () => pick(id) }, t, n !== "" && h("i", { class: id === warn ? "warn" : "" }, n)))), more);

/** Куда уйдет запрос - до отправки. @param {View} v */
function target({ s, does }) {
  const { look, fault, missing } = s.plan, bad = s.fault ?? (s.draft.url && fault && !missing.length ? fault : null);
  return h("div", { class: "q-target", role: "status" },
    bad ? h("span", { class: "bad grow", title: bad.text }, `Не уйдет: ${bad.text}`)
      : !look.origin ? h("span", { class: "dim grow cut" }, missing.length ? `Нужны значения: ${missing.join(", ")}` : "Адрес начинается с http:// или https://, {{имя}} - переменная")
        : h("span", { class: "grow cut", title: look.origin + look.path }, h("span", { class: "dim" }, "Уйдет на "), h("b", null, look.origin), look.path, missing.length > 0 && h("span", { class: "warn" }, `  нужны: ${missing.join(", ")}`)),
    look.proxy && h("span", { class: "warn cut", title: `Через прокси ${look.proxy}` }, "через прокси"),
    select("Сколько ждать ответ", String(s.seconds), [["5", "ждать 5 с"], ["30", "ждать 30 с"], ["120", "ждать 2 мин"], ["600", "ждать 10 мин"]], (x) => does.set({ seconds: Number(x) }), { class: "small" }));
}

/** Готовый узел: большой текст собирается один раз, а не при каждой перерисовке. @type {WeakMap<object, Record<string, Node>>} */
const made = new WeakMap();
/** @param {object} of @param {string} name @param {() => Node} make */
function raw(of, name, make) {
  const have = made.get(of) ?? {};
  made.set(of, have);
  const node = have[name] ??= make();
  return h("div", { key: name, class: "q-raw", ref: (/** @type {HTMLElement | null} */ box) => { if (box && box.firstChild !== node) box.replaceChildren(node); } });
}

/** @param {Answer} a @param {State} s @returns {Kids} */
function content(a, s) {
  const say = (/** @type {string} */ level, /** @type {string} */ text) => h("div", { key: text, class: `say ${level}` }, h("i", { class: "dot" }), h("span", null, text));
  const size = bytes(a.size);
  return [a.cut && say("warn", "Ответ больше 16 МБ: пришло и сохранится только начало"), a.broken && say("bad", `${a.broken}. Здесь только часть ответа`), a.packed && say("info", `Сжатие ${a.packed} tim не снимает: это байты как пришли`),
    a.clipped && say("info", a.whole ? "На экране начало, копируется и сохраняется целиком" : "На экране начало пришедшей части"),
    a.charset && say("info", `Показано из ${a.charset}, в файл пойдут исходные байты`),
    a.kind === "none" ? h("div", { class: "empty" }, "У такого ответа не бывает тела") : a.kind === "empty" ? h("div", { class: "empty" }, "Тело пустое")
      : a.kind === "binary" ? [say("info", `Это байты, ${size}. Ниже начало, целиком - сохранить файлом`), raw(a, "bytes", () => code(a.text))]
        : s.pretty && a.pretty !== undefined ? raw(a, "pretty", () => code(a.pretty ?? "", "json")) : raw(a, "text", () => code(a.text, a.json ? "json" : ""))];
}

/** @param {View} v @param {Answer} a */
const heads = ({ s, does }, a) => h("dl", { class: "q-heads sel mono" }, a.headers.map((f, i) => [h("dt", { key: `${i}k` }, f.name), h("dd", { key: `${i}v` }, f.secret && !s.seen.has(`head${i}`) ? h("button", { class: "quiet", onClick: () => { s.seen.add(`head${i}`); does.draw(); } }, "Показать") : f.value)]));

/** @param {State} s @returns {Kids} */
function difference({ diff: d, pinned, got }) {
  const apart = pinned?.env !== got?.env, of = (/** @type {string | undefined} */ env) => apart ? `, ${env || "без окружения"}` : "";
  if (!d) return h("div", { class: "empty" }, "Закрепи ответ и отправь запрос еще раз");
  if (d.error) return h("div", { class: "empty" }, d.error);
  const body = { same: "то же", diff: "отличается", none: "пустое у обоих", unread: "отличается" }[d.body];
  return [h("div", { key: "code", class: "q-code" }, h("span", null, "Код ", d.was_status === d.now_status ? `${d.now_status}, тот же` : h("b", { class: "warn" }, `${d.was_status} -> ${d.now_status}`)),
    h("span", null, `Тело ${body}`), h("span", null, d.headers.length ? `Заголовки отличаются: ${d.headers.length}` : "Заголовки те же")),
  (d.notes ?? []).map((t) => h("div", { key: t, class: "say info" }, h("i", { class: "dot" }), h("span", null, t))),
  d.rows && [h("div", { key: "legend", class: "q-legend small dim" }, h("span", { class: "cut" }, `закрепленный${of(pinned?.env)}`), h("span", { class: "cut" }, `новый${of(got?.env)}`)), raw(d, "rows", () => changes(d.rows ?? []))],
  d.headers.length > 0 && h("div", { key: "heads", class: "q-changed sel mono" }, d.headers.map((x) => h("div", { key: x.name }, h("b", null, x.name), x.secret ? h("span", { class: "dim" }, "отличается, значение скрыто") : [h("span", { class: "minus" }, x.was?.join("\n") || "не было"), h("span", { class: "plus" }, x.now?.join("\n") || "пропал")])))];
}

/** @param {number} ms */
const spent = (ms) => ms < 10_000 ? `${ms} мс` : span(ms / 1000);
/** @param {string} at */
const clock = (at) => new Date(at).toLocaleTimeString("ru", { hour: "2-digit", minute: "2-digit", second: "2-digit" });

/** @param {View} v */
function right(v) {
  const { s, does } = v, a = s.got?.answer, other = s.phase === "wait" || a || s.failed ? does.other() : "", pin = s.pinned, mine = !!pin && pin.id === s.got?.id;
  const pinned = pin && h("div", { class: "q-pin small" }, glyph("pin"), h("span", { class: "cut" }, mine ? "Закреплен этот ответ. Отправь еще раз, чтобы сравнить" : `Закреплен прежний: ${pin.status}, ${clock(pin.at)}${pin.env ? `, ${pin.env}` : ""}`), button("Снять", "", does.unpin, { cls: "quiet" }));
  const about = other && h("div", { class: "say warn", id: "q-other" }, h("i", { class: "dot" }), h("span", null, `Это про прежний запрос: ${other}`));
  if (!a) {
    const f = s.failed;
    return h("div", { class: "pane out", id: "q-right" }, pinned, about, h("div", { class: "invite" },
      s.phase === "wait" ? [h("b", null, `Жду ответ, ${span((Date.now() - s.since) / 1000)}`), h("span", { class: "dim" }, "Остановка не отменит то, что сервер уже начал")]
        : f ? [h("b", { class: f.kind === "stopped" ? "" : "bad" }, f.text), h("span", { class: "dim" }, f.sent ? "Запрос успел уйти: сервер мог его выполнить. Сам tim не повторяет" : "Запрос не дошел до сервера")]
          : [h("b", null, "Здесь появится ответ"), h("span", { class: "dim" }, s.draft.url ? "Отправить - \u2318Enter" : "Заполни адрес и нажми \"Отправить\""), !s.draft.url && button("Показать пример", "sheet", does.example)]));
  }
  /** @type {[string, string, number | string][]} */
  const tabs = [["body", "Тело", ""], ["headers", "Заголовки", a.headers.length], ...(pin && !mine ? /** @type {[string, string, string][]} */ ([["diff", "Сравнение", s.diff?.same ? "=" : ""]]) : [])];
  const what = s.side === "headers" ? "headers" : s.pretty && a.json ? "pretty" : "body";
  return h("div", { class: "pane out", id: "q-right" }, h("div", { class: "cap" },
    h("b", { class: `q-status ${a.status >= 400 ? "bad" : a.status >= 300 ? "warn" : "ok"} cut`, title: a.reason }, `${a.status} ${a.reason}`), h("span", { class: "dim q-spent" }, `${spent(a.took_ms)}, ${a.size < 1024 ? `${a.size} B` : bytes(a.size)}${a.wire_bytes !== a.size ? ` (по сети ${bytes(a.wire_bytes)})` : ""}`), h("span", { class: "grow" }),
    button(mine ? "Снять закрепление" : "Закрепить, чтобы сравнить со следующим", "pin", does.pin, { bare: true, on: mine }),
    button(a.whole ? "Сохранить тело в файл" : "Сохранить пришедшую часть", "save", () => does.take("body", true), { bare: true, off: !a.size }),
    button("Снимок ответа с заголовками, для tim request diff. В нем могут быть cookies", "report", () => does.take("snapshot", true), { bare: true }),
    button("Скопировать", "copy", () => does.take(what, false), { bare: true, off: s.side !== "headers" && a.kind !== "text" })), pinned, about,
  a.status >= 300 && a.status < 400 && a.headers.some((f) => f.name === "Location") && h("div", { class: "say info" }, h("i", { class: "dot" }), h("span", null, `Перехода не было. Сервер зовет на ${a.headers.find((f) => f.name === "Location")?.value}`)),
  tablist(tabs, s.side, (side) => { does.set({ side, said: "" }); if (s.query) does.seek(0); }, "", [h("span", { key: "grow", class: "grow" }), a.json && s.side !== "headers" && button(s.pretty ? "Показать как пришло" : "Показать с отступами", "indent", does.pretty, { bare: true, cls: "quiet", on: s.pretty }),
    s.side !== "headers" && input("Найти", s.query, (query) => { does.set({ query }); does.seek(0); }, { id: "q-find" }), s.side !== "headers" && s.query && h("span", { key: "said", class: "dim small" }, s.said)]),
  h("div", { class: "q-out", id: "q-out", key: `${s.got?.id} ${s.side}` }, s.side === "headers" ? heads(v, a) : s.side === "diff" ? difference(s) : content(a, s)));
}

/** @param {View} v */
export function screen(v) {
  const { s, book, back, does } = v, wait = s.phase === "wait", group = book.collections.find((c) => c.id === s.from?.collection)?.name, edited = does.edited();
  return [h("header", { key: "head" }, h("span", { id: "q-back", class: "glyph", dangerouslySetInnerHTML: { __html: back } }), h("h1", null, "Запросы"),
    h("span", { class: "grow dim cut", title: s.from ? `${group}/${s.from.name}` : undefined }, s.from ? `${group}/${s.from.name}${edited ? ", изменен" : ""}` : edited ? "не сохранен" : ""),
    select("Окружение", s.env, [["", "Без окружения"], ...book.environments.map((e) => /** @type {[string, string]} */ ([e.id, e.name]))], does.pickEnv, { id: "q-env" }),
    button("Правка окружений", "edit", () => does.panel("env"), { bare: true, on: s.panel === "env", panel: "env" }), button("Шаблоны", "book", () => does.panel("book"), { on: s.panel === "book", panel: "book" }), button("История", "clock", () => does.panel("history"), { on: s.panel === "history", panel: "history" }), button("Сохранить", "save", () => does.panel("save"), { on: s.panel === "save", off: !s.draft.url, panel: "save" }), button("Новый запрос", "plus", does.fresh, { bare: true })),
  s.panel ? h("div", { key: "panel", id: "q-panel" }, panel(v)) : [
    h("div", { key: "line", class: "q-line" }, select("Метод", s.draft.method, methods.map((m) => [m, m]), (method) => does.edit({ method }), { id: "q-method" }),
      input("http://localhost:8080/orders", s.draft.url, (url) => does.edit({ url }), { id: "q-url", class: "mono", "aria-label": "Адрес", onBlur: does.settled }),
      wait ? h("button", { key: "stop", id: "q-go", class: "danger", onClick: () => { does.stop(); } }, "Остановить") : h("button", { key: "go", id: "q-go", class: "main", disabled: !s.draft.url.trim() || s.phase === "check", title: "Cmd+Enter", onClick: () => { does.send(); } }, "Отправить")),
    h("div", { key: "where" }, target(v)),
    h("div", { key: "work", class: "work q-work" }, left(v), right(v))],
  h("footer", { key: "foot" }, h("span", { class: "cut" }, "Секреты и ответ сотрутся при уходе из раздела"))];
}
