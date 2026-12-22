// Вкладка "Домен": имена, адреса и сети домена целиком. Разбор идет отдельной командой tim и сам не начинается.
import { h } from "./vendor/preact/index.js";
import { glyph, stamp } from "./ask.js";
import { span } from "./html.js";
import * as runs from "./runs.js";
import * as views from "./views.js";

/** @import { Host } from "./ask.js" */
/** @import { Once, Run, View } from "./types.js" */

const modes = [
  { id: "full", title: "Полный", done: "Полный разбор", flag: "", about: "Все свои способы и сторонние сервисы: crt.sh, CertSpotter, THC и другие узнают имя домена. Около минуты, у крупных доменов дольше" },
  { id: "own", title: "Только свои силы", done: "Разбор своими силами", flag: " --own", about: "Сторонним сервисам домен не уходит: только DNS, реестр зоны, сам сайт и журналы сертификатов. Минута-две" },
  { id: "fast", title: "Быстрый", done: "Быстрый разбор", flag: " --fast", about: "Только свое и коротко: частые имена, архив и сам сайт. Обычно до 20 секунд, находит меньше" },
];
/** Что выбрали для домена; пока не выбирали, показан последний разбор. @type {Record<string, string>} */
const chosen = {};

/** @param {string} domain @param {string} id */
const lineOf = (domain, id) => `domain ${domain}${modes.find((m) => m.id === id)?.flag ?? ""}`;

/** Что сейчас на вкладке. Пока разбор идет, выбран он: два разом мешали бы друг другу. @param {string} domain @param {Run[]} list */
function now(domain, list) {
  const mine = modes.map((m) => ({ id: m.id, run: list.find((r) => r.line === lineOf(domain, m.id)) }));
  const busy = mine.find((m) => m.run?.busy);
  // Разборы идут от свежих к старым.
  const last = mine.filter((m) => m.run).sort((a, b) => list.indexOf(/** @type {Run} */ (a.run)) - list.indexOf(/** @type {Run} */ (b.run)))[0];
  const id = busy?.id ?? chosen[domain] ?? last?.id ?? "full";
  return { id, line: lineOf(domain, id), run: mine.find((m) => m.id === id)?.run, other: mine.find((m) => m.id !== id && m.run?.at) };
}

/** Cmd+R повторяет только то, что уже разбирали. @param {Once} o @param {View} v @param {Host} host */
export function again(o, v, host) {
  const at = now(o.domain, v.runs ?? []);
  if (at.run && !at.run.busy) host.act("run-here", at.line);
}

/** Идет разбор домена этой карточки: секунды на экране должны идти. @param {View} v */
export const busy = (v) => !!v.once && !!now(v.once.domain, v.runs ?? []).run?.busy;

/** @param {Once} o @param {View} v @param {Host} host */
export function draw(o, v, host) {
  const domain = o.domain, name = domain === o.host ? o.show : domain, { id, line, run, other } = now(domain, v.runs ?? []);
  const result = runs.result(line, run, host.redraw), verdict = result?.report?.verdict, title = modes.find((m) => m.id === id)?.done ?? "";
  return [
    h("div", { key: "ask", class: "o-block" },
      h("div", { class: `d-modes ${run ? "short" : ""}`, role: "radiogroup", "aria-label": "Как разбирать домен" }, modes.map((m) => h("label", { key: m.id, class: m.id === id ? "on" : "" },
        h("input", { type: "radio", name: "domain-mode", value: m.id, checked: m.id === id, disabled: !!run?.busy, onChange: () => { chosen[domain] = m.id; host.redraw(); } }), h("b", null, m.title), !run && h("span", { class: "small dim" }, m.about)))),
      run && h("div", { class: "small dim" }, `${modes.find((m) => m.id === id)?.about}.`),
      o.scans && id !== "fast" && h("div", { class: "small dim" }, "Сайт этого домена есть в твоем списке, поэтому tim сам проверит порты его серверов: полсотни частых, без входа и подбора."),
      h("div", { class: "o-cap" }, run?.busy
        ? [h("div", { key: "busy", class: "o-wait info", role: "status" }, h("i", { class: "dot pulse" }), `Разбираю ${name}, ${span((Date.now() - run.started) / 1000)}. Карточку можно закрыть, разбор продолжится${run.at ? ". Ниже прежний итог" : ""}`), h("button", { key: "stop", id: "domain-stop", onClick: () => host.act("halt", line) }, glyph("stop"), "Остановить")]
        : [h("button", { key: "go", id: "domain-go", class: "main", onClick: () => host.act("run-here", line) }, glyph(run ? "refresh" : "search"), h("span", { class: "cut" }, `${run ? "Повторить разбор" : "Разобрать"} ${name}`)), !run && other?.run && h("span", { key: "other", class: "small dim" }, `Уже есть: ${modes.find((m) => m.id === other.id)?.done.toLowerCase()}, ${stamp(other.run.at)}`)])),
    !run ? h("div", { key: "none", class: "dim" }, "Разбор покажет поддомены, адреса и чьи они, порты, соседей по адресу и висячие записи, которые можно захватить. Само ничего не начинается.")
      : h("div", { key: line, class: `o-block d-out ${run.busy && result ? "o-old" : ""}` },
        run.at > 0 && h("div", { class: "o-cap" }, h("div", null, h("h2", { class: verdict?.level ?? "" }, verdict?.text || "Замечаний не нашлось"), h("div", { class: "small dim" }, `${title}, ${stamp(result?.at ?? run.at)}`)), h("div", { class: "d-files", dangerouslySetInnerHTML: { __html: views.fileButtons(line, result) } })),
        (result || run.error) && h("div", { dangerouslySetInnerHTML: { __html: views.runPage(run, result, false) } })),
  ];
}
