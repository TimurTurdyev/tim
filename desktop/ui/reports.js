import { esc, icon } from "./html.js";

/** @import { Block, Finding, Report } from "./types.js" */

/** @param {string} line */
export const similar = (line) => line.startsWith("domain ") && line.split(" ").includes("--twins");

/** @param {string} line */
const server = (line) => /^server [^-]\S*$/.test(line);

/** @param {string} line @param {boolean} [short] */
export function title(line, short = false) {
  if (similar(line)) {
    const name = line.split(" ").slice(1).find((s) => !s.startsWith("-"));
    return short && name ? `Похожие: ${name}` : "Похожие домены";
  }
  if (server(line)) return `Сервер ${line.slice(7)}`;
  return line.replace(short ? / --(fast|gentle)/ : / --fast/, "");
}

/** Общие начало и конец оставляем без подсветки. @param {string} domain @param {string} name @param {string} how */
function difference(domain, name, how) {
  const a = [...domain.toLowerCase()], b = [...name];
  let left = 0, right = 0;
  const limit = Math.min(a.length, b.length);
  if (how === "другая зона") {
    left = a.indexOf(".");
  } else {
    while (left < limit && a[left] === b[left]) left++;
    while (right < limit - left && a.at(-1 - right) === b.at(-1 - right)) right++;
  }
  const old = a.slice(left, a.length - right).join(""), next = b.slice(left, b.length - right).join("");
  const kind = how === "похожие буквы" ? "Похожие символы" : how.charAt(0).toUpperCase() + how.slice(1);
  const reason = !next ? old === "-" ? "Пропущен дефис" : `Пропущено "${old}"`
    : !old ? next === "-" ? "Добавлен дефис" : `Добавлено "${next}"`
    : `${kind}: ${next} вместо ${old}`;
  const changed = next ? `<mark>${esc(next)}</mark>` : '<i aria-hidden="true"></i>';
  const shown = esc(b.slice(0, left).join("")) + changed + esc(b.slice(b.length - right).join(""));
  return `<bdi class="twin-name">${shown}</bdi><div class="dim">${esc(reason)}</div>`;
}

/** @param {string} domain @param {Block[]} blocks */
function twins(domain, blocks) {
  const rows = blocks.find((b) => b.table)?.table?.rows ?? [];
  const matches = rows.map(([name, how, mx, ips]) => ({ name: String(name), how: String(how), mx: !!mx, ips }));
  const withMail = matches.filter((t) => t.mx).length;
  const summary = `<div class="run-lead sel"><strong>${esc(domain)}</strong><span class="dim">${esc(blocks.find((b) => b.note)?.note)}</span></div>`;
  if (!matches.length) return summary + '<div>У похожих имен не найдено записей NS. По этому ответу нельзя судить, свободны ли домены.</div>';
  const rowsHTML = matches.sort((a, b) => Number(b.mx) - Number(a.mx)).map(({ name, how, mx, ips }) =>
    `<tr><td>${difference(domain, name, how)}</td><td>${mx ? `<span class="mx info">${icon("mail")}Есть MX</span>` : '<span class="dim">MX не найдена</span>'}</td>` +
    `<td class="twin-ips">${esc(ips || "Нет данных")}</td><td><button class="copy" title="Скопировать домен" aria-label="Скопировать ${esc(name)}" data-act="copy" data-args="${esc(JSON.stringify([name]))}">${icon("copy")}</button></td></tr>`).join("");
  const hint = withMail ? `С почтовыми записями (MX) ${withMail} из ${matches.length}. Сверь домен после @, чтобы письмо не ушло другому получателю.`
    : "Почтовых записей MX не найдено. Сверь написание домена в ссылках.";
  return summary + `<div class="run-hint">${hint}</div><table class="twins sel"><thead><tr><th>Домен и отличие</th><th>Почта</th><th>IP-адреса</th><th></th></tr></thead><tbody>${rowsHTML}</tbody></table>` +
    '<p class="dim small">В списке только домены, для которых DNS вернул записи NS. tim не проверял доставку писем и владельцев доменов.</p>';
}

const groups = [
  ["bad", "В первую очередь"], ["warn", "Стоит проверить"], ["skip", "Не удалось проверить"], ["info", "К сведению"], ["ok", "В порядке"],
];

/** Подсказка бывает и командой, ее регистр не трогаем. @param {string} s */
const upper = (s) => /^[а-я]/.test(s) ? s.charAt(0).toUpperCase() + s.slice(1) : s;

/** @param {Finding} f */
function issue(f) {
  const area = f.area ?? "";
  const label = area === "sshd" ? "SSH" : upper(area);
  return `<div class="run-issue"><div><b>${esc(label)}${label ? ": " : ""}${esc(f.text)}</b>${
    f.why && f.why !== f.text ? `<p>${esc(upper(f.why))}</p>` : ""}</div>${
    f.fix ? `<div><span class="dim small">Что сделать</span><p>${esc(upper(f.fix))}</p></div>` : ""}</div>`;
}

/** @param {Block[]} blocks */
function machine(blocks) {
  const facts = blocks.flatMap((b) => b.facts ?? []);
  const checks = blocks.flatMap((b) => b.findings ?? []);
  const metrics = facts.length ? `<div class="run-metrics sel">${facts.map((f) =>
    `<div><span class="dim small">${esc(f.key)}</span><b>${esc(f.value)}</b></div>`).join("")}</div>` : "";
  const notes = blocks.map((b) => b.heading ? `<h2>${esc(b.heading)}</h2>` : b.note ? `<p>${esc(b.note)}</p>` : "").join("");
  const sections = groups.map(([level, label]) => {
    const list = checks.filter((c) => (c.level ?? "info") === level);
    return list.length ? `<div class="run-group sel"><h2><i class="dot ${level}"></i>${label} <span class="dim">${list.length}</span></h2>${list.map(issue).join("")}</div>` : "";
  }).join("");
  return metrics + (notes && `<div class="run-notes sel wrap">${notes}</div>`) + sections;
}

/** @param {string} line @param {Report} report */
export function detail(line, report) {
  const blocks = report.blocks ?? [];
  if (similar(line) && report.title) return twins(report.title, blocks);
  if (server(line)) return machine(blocks);
  return "";
}
