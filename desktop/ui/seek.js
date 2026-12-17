// Поиск по показанному тексту: находки подсвечиваются поверх, сама разметка не меняется.

/** Подсвечивает находки, показывает текущую и говорит, какая она по счету. @param {HTMLElement | null} box @param {string} query @param {number} by */
export function find(box, query, by) {
  // @ts-ignore: описания CSS.highlights нет в выбранной версии типов
  const marks = window.CSS?.highlights, Mark = window.Highlight, q = query.toLowerCase();
  marks?.clear();
  if (!box || !q) return "";
  const all = (box.textContent ?? "").toLowerCase(), at = [];
  for (let i = all.indexOf(q); i >= 0 && at.length < 5000; i = all.indexOf(q, i + q.length)) at.push(i);
  const now = at.length ? (Number(box.dataset.at ?? 0) + by + at.length) % at.length : 0;
  box.dataset.at = String(now);
  const said = at.length ? `${now + 1} из ${at.length}` : "нет";
  if (!at.length || !marks) return said;
  /** @type {Range[]} */
  const ranges = [];
  const walk = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
  let node = walk.nextNode(), from = 0;
  /** @param {number} n @returns {[Node, number] | null} */
  const spot = (n) => {
    while (node && n > from + (node.nodeValue?.length ?? 0)) { from += node.nodeValue?.length ?? 0; node = walk.nextNode(); }
    return node && [node, n - from];
  };
  for (const i of at) {
    const a = spot(i), b = a && spot(i + q.length);
    if (!a || !b) break;
    const r = document.createRange();
    r.setStart(...a);
    r.setEnd(...b);
    ranges.push(r);
  }
  marks.set("found", new Mark(...ranges));
  const cur = ranges[now];
  if (!cur) return said;
  marks.set("found-now", new Mark(cur));
  cur.startContainer.parentElement?.scrollIntoView({ block: "nearest" });
  const spotAt = cur.getBoundingClientRect(), frame = box.getBoundingClientRect();
  if (spotAt.top < frame.top || spotAt.bottom > frame.bottom) box.scrollTop += spotAt.top - frame.top - frame.height / 2;
  return said;
}
