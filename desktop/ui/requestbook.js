// Полки раздела "Запросы": шаблоны, окружения, история и сохранение. Отсюда ничего не отправляется.
import { h } from "./vendor/preact/index.js";
import { bytes, count } from "./html.js";
import { button, glyph, input, select } from "./requestview.js";

/** @import { Past, SavedRequest, Template, Var } from "./types.js" */
/** @import { View } from "./requestview.js" */

/** @type {Record<string, string>} */
const outcomes = { answer: "ответ", broken: "ответ не целиком", stopped: "остановлен", timeout: "время вышло", dns: "имя не нашлось", refused: "отказ в соединении", network: "нет связи", tls: "сертификат или TLS", proxy: "прокси не ответил", closed: "соединение закрыто", protocol: "не HTTP" };

/** @param {View} v */
export function panel(v) {
  const { s } = v;
  return s.panel === "book" ? shelf(v) : s.panel === "env" ? envs(v) : s.panel === "history" ? past(v) : saving(v);
}

/** @param {View} v @param {string} title @param {...unknown} more */
const cap = ({ s, does }, title, ...more) => h("div", { class: "cap" }, h("h2", null, title), h("span", { class: "grow" }), /** @type {any} */ (more), button("Закрыть", "close", () => does.panel(s.panel), { bare: true, cls: "quiet" }));

/** @param {View} v */
function shelf(v) {
  const { s, book, does } = v, words = s.filter.toLowerCase().split(/\s+/).filter(Boolean), add = () => { if (s.adding.trim()) does.change({ do: "save-collection", collection: { id: "", rev: "", name: s.adding.trim() } }).then((ok) => ok && does.set({ adding: "" })); };
  /** @param {SavedRequest} r @param {string} group */
  const fits = (r, group) => words.every((w) => `${group}/${r.name} ${r.template.url} ${r.template.method}`.toLowerCase().includes(w));
  /** @param {SavedRequest} r */
  const row = (r) => h("div", { key: r.id, class: `q-item ${r.id === s.from?.id ? "on" : ""}` }, h("button", { class: "quiet", title: "Открыть, ничего не отправляя", onClick: () => does.open(r) }, h("b", { class: "q-m" }, r.template.method), h("span", { class: "cut" }, r.name), h("span", { class: "dim cut mono" }, r.template.url)),
    button(`Удалить ${r.name}`, "close", () => does.drop(`Удалить ${r.name}?`, "Шаблон сотрется с диска. В истории останется отметка, что он удален.", { do: "drop-request", request: r }, "Шаблон удален"), { bare: true, cls: "quiet" }));
  return [cap(v, "Шаблоны", input("Найти", s.filter, (filter) => does.set({ filter }))), h("div", { class: "scroll" },
    book.error && h("div", { class: "fault" }, book.error),
    !book.collections.length && !book.error && h("div", { class: "empty" }, "Коллекций пока нет. Первая появится при сохранении запроса или здесь:"),
    book.collections.map((c) => {
      const all = book.requests.filter((r) => r.collection === c.id), list = all.filter((r) => fits(r, c.name));
      return (list.length > 0 || !words.length) && h("div", { key: c.id, class: "q-shelf" }, h("div", { class: "q-group" }, input("Имя коллекции", c.name, () => 0, { key: c.rev, onBlur: (/** @type {FocusEvent} */ e) => {
        const el = /** @type {HTMLInputElement} */ (e.currentTarget), name = el.value.trim();
        if (name && name !== c.name) does.change({ do: "save-collection", collection: { ...c, name } }).then((ok) => { if (!ok) el.value = c.name; });
        else el.value = c.name;
      } }), h("i", { class: "dim" }, all.length), h("span", { class: "grow" }), button(`Удалить коллекцию ${c.name}`, "close", () => does.drop(`Удалить коллекцию ${c.name}?`, all.length ? `Вместе с ней сотрется ${count(all.length, "запрос", "запроса", "запросов")}.` : "Она пустая.", { do: "drop-collection", collection: c, seen: all.map((r) => ({ id: r.id, rev: r.rev })) }, "Коллекция удалена"), { bare: true, cls: "quiet" })),
      list.map(row), !all.length && h("p", { class: "dim" }, "Пусто"));
    }),
    h("div", { class: "q-add" }, input("Новая коллекция", s.adding, (adding) => does.set({ adding }), { onKeyDown: (/** @type {KeyboardEvent} */ e) => { if (e.code === "Enter") add(); } }), button("Добавить", "plus", add, { off: !s.adding.trim() })))];
}

/** @param {View} v */
function envs(v) {
  const { s, book, does } = v, e = s.editing?.env, dirty = !!s.editing && JSON.stringify(e) !== s.editing.was;
  /** @param {number} i @param {Partial<Var> | null} part */
  const put = (i, part) => {
    if (!e) return;
    if (!part) e.vars.splice(i, 1); else e.vars[i] = { ...(e.vars[i] ?? { name: "", value: "" }), ...part };
    does.draw();
  };
  return [cap(v, "Окружения"), h("div", { class: "q-envs" },
    h("div", { class: "scroll" }, book.environments.map((x) => h("button", { key: x.id, class: `quiet ${x.id === e?.id ? "on" : ""}`, "aria-pressed": x.id === e?.id, onClick: () => { does.otherEnv(x); } }, h("span", { class: "cut" }, x.name), x.id === s.env && h("small", { class: "dim" }, "выбрано"))), button("Новое", "plus", () => does.otherEnv(undefined), { cls: "quiet" })),
    e && h("div", { class: "scroll" }, h("div", { class: "q-form" }, h("label", null, "Имя"), input("dev, test, stage", e.name, (name) => { e.name = name; does.draw(); })),
      h("div", { class: "q-rows" }, [...e.vars, /** @type {Var} */ ({ name: "" })].map((x, i) => h("div", { key: i, class: "q-pair q-var" }, input("Переменная", x.name, (name) => put(i, { name }), { class: "mono" }),
        x.secret ? h("span", { class: "dim" }, "спросит перед отправкой, на диске только имя") : input("Значение", x.value ?? "", (value) => put(i, { value }), { class: "mono" }),
        i < e.vars.length && [button("Секрет: хранить только имя", "lock", () => put(i, { secret: !x.secret, value: "" }), { bare: true, cls: "quiet peek", on: !!x.secret }), button("Убрать", "close", () => put(i, null), { bare: true, cls: "quiet" })]))),
      h("p", { class: "dim small" }, "Обычные значения лежат на диске открытым текстом. Для токенов и паролей нажми замок."),
      h("div", { class: "q-end" }, e.id && button("Удалить", "", () => does.drop(`Удалить окружение ${e.name}?`, `В нем ${count(e.vars.length, "переменная", "переменные", "переменных")}.`, { do: "drop-env", env: e }, "Окружение удалено"), { cls: "danger" }), h("span", { class: "grow" }), h("button", { class: "main", disabled: !dirty || !e.name.trim(), onClick: () => { does.saveEnv(); } }, "Сохранить"))))];
}

/** @param {View} v */
function past(v) {
  const { book, does } = v, runs = book.runs;
  /** @param {Past["template"]} l */
  const link = (l) => !l ? "" : l.state === "gone" ? "шаблон удален" : `${l.name}${l.state === "changed" ? ", изменен" : ""}`;
  /** @param {Past} p @param {number} i */
  const row = (p, i) => h("button", { key: i, class: "quiet q-run", disabled: !p.template || p.template.state === "gone", title: p.template && p.template.state !== "gone" ? `Открыть ${p.template.name}, ничего не отправляя${p.template.state === "changed" ? ". С того запуска шаблон изменен" : ""}` : undefined, onClick: () => does.again(p) },
    h("span", { class: "dim" }, new Date(p.at).toLocaleString("ru", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit" })), h("b", { class: "q-m" }, p.method),
    h("span", { class: `cut ${!p.status || p.status >= 400 || p.outcome === "broken" ? "bad" : p.status >= 300 ? "warn" : "ok"}` }, p.status ? `${p.status}${p.outcome === "broken" ? ", не целиком" : ""}` : outcomes[p.outcome]), h("span", { class: "dim" }, `${p.took_ms} мс`),
    h("span", { class: "cut" }, link(p.template)), h("span", { class: "cut dim" }, p.env ? p.env.state === "gone" ? "окружение удалено" : `${p.env.name}${p.env.state === "changed" ? ", изменено" : ""}` : ""), h("span", { class: "dim" }, p.from === "cli" ? "терминал" : "окно"));
  return [cap(v, "История", button("Стереть историю", "", () => does.drop("Стереть историю запросов?", "Она общая с терминалом. Шаблоны и окружения останутся.", { do: "forget" }, "История стерта"), { cls: "quiet", off: !runs?.length })),
    h("div", { class: "scroll" }, runs?.length ? runs.map(row) : h("div", { class: "empty" }, runs ? "Запусков еще не было" : "Читаю..."), h("p", { class: "dim small q-note" }, "Последние 200 запусков из окна и терминала. Адресов, заголовков и тел здесь нет: они не записываются"))];
}

/** Что окажется на диске. @param {Template} t */
const kept = (t) => h("dl", { class: "q-heads sel mono" }, h("dt", null, t.method), h("dd", null, t.url),
  (t.query ?? []).map((p, i) => [h("dt", { key: `q${i}` }, "параметр"), h("dd", { key: `Q${i}` }, `${p.name}${p.bare ? "" : `=${p.value ?? ""}`}`, p.secret && !p.value && h("span", { class: "dim" }, "(без значения)"), p.off && h("span", { class: "dim" }, "  выключен"))]),
  (t.headers ?? []).map((p, i) => [h("dt", { key: `h${i}` }, "заголовок"), h("dd", { key: `H${i}` }, `${p.name}: ${p.value ?? ""}`, p.secret && !p.value && h("span", { class: "dim" }, "(без значения)"), p.off && h("span", { class: "dim" }, "  выключен"))]),
  t.auth?.kind && [h("dt", { key: "a" }, "доступ"), h("dd", { key: "A" }, [t.auth.kind, t.auth.header, t.auth.user, t.auth.value].filter(Boolean).join(" "), !t.auth.value && h("span", { class: "dim" }, " (без значения)"))],
  t.body_kind && [h("dt", { key: "b" }, "тело"), h("dd", { key: "B", class: "q-kept" }, (t.body ?? "").slice(0, 4000) || "пустое", (t.body ?? "").length > 4000 && h("span", { class: "dim" }, `\n... всего ${bytes(new Blob([t.body ?? ""]).size)}`))]);

/** @param {View} v */
function saving(v) {
  const { s, book, does } = v, w = s.saving, k = w?.kept;
  if (!w) return null;
  const off = !k || w.busy || !!k.fault || !w.name.trim() || !(w.fresh.trim() || w.collection);
  return [cap(v, "Сохранить запрос"), h("div", { class: "scroll" }, h("div", { class: "q-form" }, h("label", null, "Имя"), input("Например, заказ по номеру", w.name, (name) => { w.name = name; does.draw(); }),
    h("label", null, "Коллекция"), h("div", { class: "q-veil" }, book.collections.length > 0 && select("Коллекция", w.fresh ? "" : w.collection, [...(w.fresh ? /** @type {[string, string][]} */ ([["", "новая"]]) : []), ...book.collections.map((c) => /** @type {[string, string]} */ ([c.id, c.name]))], (collection) => { w.collection = collection; w.fresh = ""; does.draw(); }), input(book.collections.length ? "или новая" : "Новая коллекция", w.fresh, (fresh) => { w.fresh = fresh; does.draw(); }))),
  h("h2", { class: "q-sub" }, "Останется на диске"), k ? kept(k.template) : h("p", { class: "dim" }, "Смотрю..."),
  k?.fault && h("div", { class: "fault" }, k.fault.text),
  !!k?.lost.length && h("div", { class: "say ok" }, h("i", { class: "dot" }), h("span", null, `Не сохранится: ${k.lost.join(", ")}. Впишешь перед отправкой`)),
  !!k?.doubts.length && h("div", { class: "say warn" }, h("i", { class: "dot" }), h("span", null, `Похоже на секрет, но сохранится как есть: ${k.doubts.join(", ")}. Пометь замком или замени на {{имя}}`)),
  h("div", { class: "say info" }, glyph("lock"), h("span", null, "Адрес, параметры и тело пишутся на диск открытым текстом, как набраны"))),
  h("div", { class: "q-end" }, h("span", { class: "grow" }), s.from && button("Сохранить копией", "", () => does.save(true), { off }), h("button", { class: "main", disabled: off, onClick: () => { does.save(false); } }, s.from ? "Заменить" : "Сохранить"))];
}
