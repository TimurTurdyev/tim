// Как выглядит результат инструмента. Данные попадают на страницу только текстом: чужая разметка здесь не разбирается.
import { bytes, icon } from "./html.js";

/** @import { Tool } from "./toolspec.js" */
/** @import { ToolResult, ToolRow, ToolSpan } from "./types.js" */

/** @param {string} tag @param {string} [cls] @param {...(Node | string)} kids */
function el(tag, cls = "", ...kids) {
  const x = document.createElement(tag);
  if (cls) x.className = cls;
  x.append(...kids);
  return x;
}

const allowed = new Set(["H1", "H2", "H3", "H4", "H5", "H6", "P", "UL", "OL", "LI", "PRE", "CODE", "BLOCKQUOTE", "EM", "STRONG", "DEL", "HR", "BR", "TABLE", "THEAD", "TBODY", "TR", "TH", "TD", "U", "SMALL"]);
/** Чужая разметка собирается заново: только знакомые теги и ни одного атрибута. @param {string} html */
function foreign(html) {
  const doc = new DOMParser().parseFromString(html, "text/html"), out = el("div", "page sel");
  /** @param {Node} from @param {Node} to */
  const walk = (from, to) => {
    for (const n of from.childNodes) {
      if (n instanceof Text || n.nodeType === Node.TEXT_NODE) to.appendChild(document.createTextNode(n.nodeValue ?? ""));
      else if (n.nodeName === "INPUT") to.appendChild(document.createTextNode(/** @type {Element} */ (n).hasAttribute("checked") ? "\u2611 " : "\u2610 "));
      else if (allowed.has(n.nodeName)) { const x = document.createElement(n.nodeName); walk(n, x); to.appendChild(x); }
      else if (n.nodeType === Node.ELEMENT_NODE && !["SCRIPT", "STYLE", "TEMPLATE"].includes(n.nodeName)) walk(n, to);
    }
  };
  walk(doc.body, out);
  return out;
}

/** @type {Record<string, RegExp>} */
const syntax = {
  json: /(?<key>"(?:[^"\\]|\\.)*"(?=\s*:))|(?<str>"(?:[^"\\]|\\.)*")|(?<num>-?\b\d[\d.eE+-]*|\b(?:true|false|null)\b)/g,
  xml: /(?<dim><!--[^]*?-->|<[?!][^]*?>)|(?<key><\/?[^\s>/]+|\/?>)|(?<str>"[^"]*"(?=[^<]*>)|'[^']*'(?=[^<]*>))/g,
  sql: /(?<dim>--[^\n]*|\/\*[^]*?\*\/)|(?<str>'(?:[^']|'')*')|(?<num>\b\d[\d.]*\b)|(?<key>\b(?:select|from|where|and|or|not|in|is|null|as|on|join|left|right|inner|outer|full|cross|group|order|by|having|limit|offset|union|all|distinct|insert|into|values|update|set|delete|with|case|when|then|else|end|asc|desc|create|table|alter|exists|between|like|returning|over|partition)\b)/gi,
};
/** @param {string} text @param {string} [lang] */
export function code(text, lang) {
  const box = el("pre", "res sel mono"), rule = syntax[lang ?? ""];
  box.tabIndex = 0;
  if (text.length > 300_000) {
    box.textContent = text.slice(0, 300_000);
    return el("div", "", el("div", "say info", el("i", "dot"), el("span", "", "На экране начало, копируется и сохраняется целиком")), box);
  }
  if (!rule) { box.textContent = text; return box; }
  let at = 0;
  for (const m of text.matchAll(rule)) {
    const kind = Object.entries(m.groups ?? {}).find(([, v]) => v !== undefined)?.[0];
    if (!kind) continue;
    box.append(text.slice(at, m.index), el("span", `c-${kind}`, m[0]));
    at = m.index + m[0].length;
  }
  box.append(text.slice(at));
  return box;
}

/** @param {ToolSpan[] | undefined} list */
const spans = (list) => (list ?? []).map((s) => s.on ? el("mark", "", s.t) : document.createTextNode(s.t));

const blank = /^\s+$/, line = /^\r?\n$/;
/** Совпадения по очереди двух тонов, чтобы соседние не сливались. Значки пустых и переносов рисует CSS: в копию они не попадают. @param {ToolSpan[]} list */
function hits(list) {
  let n = 0;
  return el("pre", "res sel mono", ...list.map((s) => {
    if (!s.on) return document.createTextNode(s.t);
    const x = el("mark", `${n++ % 2 ? "even" : "odd"}${s.t === "" ? " hollow" : line.test(s.t) ? " break" : ""}`, s.t);
    if (s.t === "") x.title = "Пустое совпадение";
    return x;
  }));
}

/** @param {ToolRow[]} rows */
export function changes(rows) {
  const box = el("div", "diff sel mono");
  box.tabIndex = 0;
  for (const r of rows) {
    if (r.k === ".") { box.append(el("div", "gap", `${r.skip} без изменений`)); continue; }
    const gone = r.k === "-" || r.k === "~", came = r.k === "+" || r.k === "~";
    box.append(el("div", "line", el("i", gone ? "minus" : "", String(r.a ?? "")), el("span", gone ? "minus" : r.k === "+" ? "none" : "", ...spans(r.l)), el("i", came ? "plus" : "", String(r.b ?? "")), el("span", came ? "plus" : r.k === "-" ? "none" : "", ...spans(r.r))));
  }
  return box;
}

/** @param {string} png @param {string} alt @param {string[]} urls */
function image(png, alt, urls) {
  const x = document.createElement("img"), url = URL.createObjectURL(new Blob([Uint8Array.from(atob(png), (c) => c.charCodeAt(0))], { type: "image/png" }));
  urls.push(url);
  x.src = url;
  x.alt = alt;
  x.draggable = false;
  return x;
}

const exact = (/** @type {number} */ n) => `${n.toLocaleString("ru")} байт`;
/** @param {{ title: string, width: number, height: number, size?: number }} s */
const weight = (s) => el("div", "", el("b", "", `${s.title}${s.size ? `, ${bytes(s.size)}` : ""}`), el("div", "dim", `${s.width} x ${s.height}${s.size ? `, ${exact(s.size)}` : ""}`));

/** Две картинки одна над другой, граница между ними двигается. @param {ToolResult} r @param {string[]} urls */
function stage(r, urls) {
  const [a, b] = r.shots ?? [];
  if (!a || !b) return el("div");
  const cut = /** @type {HTMLInputElement} */ (el("input", "cut-at"));
  cut.type = "range";
  cut.min = "0";
  cut.max = "100";
  cut.value = "50";
  cut.setAttribute("aria-label", "Граница между до и после");
  const diff = a.size && b.size ? Math.round((b.size / a.size - 1) * 1000) / 10 : 0;
  const gain = el("strong", diff > 0 ? "warn" : "ok", diff === 0 ? "вес тот же" : `${diff > 0 ? "+" : "-"}${Math.abs(diff).toLocaleString("ru")}%`);
  const after = weight(b);
  after.className = "right";
  const box = el("div", "stage", el("div", "both", image(b.png, "После", urls), image(a.png, "До", urls), el("u")), cut, el("div", "sides", weight(a), gain, after));
  box.setAttribute("style", "--cut: 50%");
  return box;
}

/** @param {ToolResult} r @param {string} kind @param {string[]} urls */
function gallery(r, kind, urls) {
  const kinds = ["", "protan", "deutan", "tritan", "gray"];
  return el("div", "gallery", ...(r.shots ?? []).map((s, i) => {
    const [name, what] = s.title.split(":"), caption = el("span", "cut", name ?? "", i ? el("span", "what", `:${what}`) : `, ${s.width} x ${s.height}`);
    const x = el("button", kinds[i] === kind ? "on" : "", image(s.png, s.title, urls), caption);
    x.title = s.title;
    x.setAttribute("aria-label", s.title);
    if (kinds[i]) { x.dataset.t = "kind"; x.dataset.kind = kinds[i]; x.setAttribute("aria-pressed", String(kinds[i] === kind)); } else x.setAttribute("disabled", "");
    return x;
  }));
}

/** Файл не вышел, а показ остается: что с этим сделать тут же. @param {string} text @param {boolean} large @param {boolean} png */
export function refusal(text, large, png) {
  const line = el("div", "fault refused", el("b", "", text));
  /** @param {string} t @param {string} label @param {string} [cls] */
  const way = (t, label, cls = "") => { const b = el("button", cls, label); b.dataset.t = t; line.append(b); };
  if (large) way("make-small", "Сохранить до 1920", "main");
  if (large && png) way("make-jpeg", "Сохранить в JPEG");
  return line;
}

/** @param {ToolResult} r */
function facts(r) {
  const box = el("div", "facts");
  let group = "", dl = el("dl", "sel");
  for (const f of r.facts ?? []) {
    if ((f.group ?? "") !== group) {
      if (dl.childElementCount) box.append(dl);
      group = f.group ?? "";
      if (group) box.append(el("h2", "", group));
      dl = el("dl", "sel");
    }
    const copy = el("button", "copy");
    copy.innerHTML = icon("copy");
    copy.dataset.t = "value";
    copy.dataset.value = f.value;
    copy.setAttribute("aria-label", `Скопировать: ${f.key}`);
    dl.append(el("dt", "", f.key), el("dd", f.level ?? "", el("span", "", f.value), copy));
  }
  box.append(dl);
  return box;
}

/** @param {NonNullable<ToolResult["table"]>} t */
function table(t) {
  const head = el("tr", "", ...t.head.map((h) => el("th", "", h))), box = el("div", "sheet sel", el("table", "", el("thead", "", head), el("tbody", "", ...(t.rows ?? []).map((r) => el("tr", "", ...r.map((c) => el("td", line.test(c) ? "break" : blank.test(c) ? "blank" : "", c)))))));
  box.tabIndex = 0;
  if (t.all > (t.rows ?? []).length) box.append(el("p", "dim", `Показаны первые ${t.rows.length} из ${t.all}, целиком - в копии и файле`));
  return box;
}

/** @param {Tool} tool @param {Record<string, string>} opts @param {ToolResult | null} r @param {string[]} urls */
export function outcome(tool, opts, r, urls) {
  const box = document.createDocumentFragment();
  if (!r) {
    if (tool.view === "image") {
      const pick = el("button", "main", "Выбрать картинку");
      pick.dataset.t = "pick";
      box.append(el("div", "invite", pick, el("span", "dim", "или перетащи ее сюда. Исходный файл не изменится"), el("span", "small dim", "JPEG до 32 МБ и 64 мегапикселей. PNG, WebP, GIF, BMP, TIFF до 16 МБ и 20 мегапикселей")));
    } else box.append(el("div", "empty", tool.view === "diff" ? "Вставь два текста, покажу разницу" : "Здесь появится результат"));
    return box;
  }
  if (r.fault) {
    const f = r.fault, line = el("div", "fault", el("b", "", f.text.charAt(0).toUpperCase() + f.text.slice(1)));
    if (f.line) {
      const go = el("button", "quiet", `Строка ${f.line}, символ ${f.col}`);
      Object.assign(go.dataset, { t: "error", at: String(f.offset), line: String(f.line) }, f.more ? { more: "1" } : {});
      line.append(go);
    }
    if (f.large) {
      const small = el("button", "quiet", "Уменьшить до 1920"), jpeg = el("button", "quiet", "Оставить JPEG");
      small.dataset.t = "shrink";
      jpeg.dataset.t = "jpeg";
      line.append(small, jpeg);
    }
    box.append(line);
    return box;
  }
  for (const n of r.notes ?? []) box.append(el("div", `say ${n.level}`, el("i", "dot"), el("span", "", n.text)));
  if (r.marks && r.table) {
    const found = hits(r.marks);
    found.classList.add("found");
    box.append(found);
  }
  const main = r.diff ? changes(r.diff) : r.page ? foreign(r.page) : r.table ? table(r.table) : r.marks ? hits(r.marks) : r.text ? code(r.text, tool.id === "jwt" && opts.mode === "make" ? "" : tool.lang) : null;
  const pictures = r.shots?.length ? tool.id === "image" ? stage(r, urls) : tool.id === "vision" ? gallery(r, opts.kind ?? "", urls) : el("div", "single", ...r.shots.flatMap((s) => [image(s.png, s.title, urls), el("span", "dim", `${s.width} x ${s.height}${s.size ? `, ${exact(s.size)}` : ""}`)])) : null;
  if (pictures) box.append(pictures);
  if (r.facts?.length && tool.view !== "image" && tool.view !== "diff") box.append(facts(r));
  if (main && r.marks) main.classList.add("hits");
  if (main) box.append(main);
  return box;
}

/** Пустой результат без ошибки виден как пустой. @param {HTMLElement | null} root */
export function paintWarn(root) {
  const out = root?.querySelector("#t-out");
  if (out && !out.childElementCount) out.append(el("div", "empty", "Результат пустой"));
}
