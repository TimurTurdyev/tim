// Схема домена: имена, адреса и сети. Одна и та же в карте для браузера и в окне.
export function scheme(rep) {
  const list = x => x || [];
  const hosts = list(rep.hosts), addrs = list(rep.addrs), networks = list(rep.networks);
  const addrByIP = new Map(addrs.map(a => [a.ip, a]));
  const portsOf = a => list((rep.seen[a.ip] || {}).ports).join(" ");
  const answersOf = a => list((rep.seen[a.ip] || {}).answers);
  const more = (items, n) => items.length <= n ? items.join(", ") : items.slice(0, n).join(", ") + " и еще " + (items.length - n);
  const plural = (n, one, few, many) => {
    const d = n % 10, h = n % 100;
    return n + " " + (h >= 11 && h <= 14 ? many : d === 1 ? one : d >= 2 && d <= 4 ? few : many);
  };
  const netName = n => n.internal ? "внутренние адреса" : n.owner || "неизвестно чья";
  const netKey = x => [x.asn || "", x.cdn ? 1 : 0, x.internal ? 1 : 0].join("|");
  const addrNet = a => netKey({ asn: (a.as || {}).asn, cdn: a.cdn, internal: a.internal });
  const ownerOf = a => { const n = networks.find(n => netKey(n) === addrNet(a)); return n ? netName(n) : ""; };
  const placeOf = a => a.cdn ? "везде" : a.country || "";

  // Ответ имени: знак и слово, а не только цвет.
  function state(h) {
    if (h.takeover) return ["bad", "захват", "CNAME " + h.takeover.target + ": " + h.takeover.why];
    if (!h.status && h.cname && !list(h.ips).length) return ["warn", "в никуда", "CNAME " + h.cname + " не резолвится"];
    if (h.internal) return ["warn", "внутри", "внутренний адрес"];
    if (h.unchecked) return ["none", "", "по HTTP не спрашивали"];
    if (!h.status) return ["bad", "молчит", "не отвечает по HTTP"];
    if (h.status >= 500) return ["bad", String(h.status), "сервер отвечает ошибкой"];
    if (h.cert_error) return ["warn", String(h.status), "сертификат: " + h.cert_error];
    if (h.status >= 400) return ["warn", String(h.status), ""];
    return ["good", String(h.status), ""];
  }
  const whatOf = h => [state(h)[2], h.engine || h.server, h.final ? "-> " + h.final : "", h.title].filter(Boolean).join(" · ");

  const SVG = "http://www.w3.org/2000/svg";
  const svgEl = (tag, attrs, text) => {
    const e = document.createElementNS(SVG, tag);
    for (const k in attrs) e.setAttribute(k, attrs[k]);
    if (text !== undefined) e.textContent = text;
    return e;
  };
  const ROW = 26, H = 20, CHAR = 7.25, NARROW = 660, WIDEST = 1240, ROLE = 46;
  const opened = new Set();
  const fit = (s, w) => { const n = Math.floor(w / CHAR); return s.length > n ? s.slice(0, Math.max(1, n - 1)) + "~" : s; };
  const avg = xs => xs.reduce((s, x) => s + x, 0) / xs.length;

  // Имен много - те, что живут в одних и тех же сетях, сворачиваются в счетчик; клик раскрывает.
  function nameNodes(collapse) {
    const out = [], groups = new Map();
    const netOfIP = ip => { const a = addrByIP.get(ip); return a ? addrNet(a) : ""; };
    for (const h of hosts) {
      const key = "имена " + [...new Set(list(h.ips).map(netOfIP))].sort().join(" ");
      (groups.get(key) || groups.set(key, []).get(key)).push(h);
    }
    for (const [key, g] of groups) {
      if (collapse && g.length > 3 && !opened.has(key)) {
        out.push({ role: "A", label: plural(g.length, "имя", "имени", "имен"), sub: "раскрыть", ips: [...new Set(g.flatMap(h => list(h.ips)))], open: key, tip: more(g.map(h => h.name), 12) });
        continue;
      }
      for (const h of g) {
        const [lvl, word] = state(h);
        out.push({ role: "A", label: h.name, sub: word, dot: lvl, ips: list(h.ips), tip: h.name + "\n" + whatOf(h) });
      }
    }
    for (const [role, servers] of [["MX", list(rep.mx)], ["NS", list(rep.ns)]])
      for (const s of servers) out.push({ role, label: s.name, sub: s.pref ? String(s.pref) : "", ips: list(s.ips), tip: s.name });
    return out;
  }

  // Адреса сети строками рамки; в большом домене длинная рамка - тоже счетчик.
  function slots(f, collapse) {
    const key = "адреса " + netKey(f.net);
    if (collapse && f.addrs.length > 8 && !opened.has(key))
      return [{ label: plural(f.addrs.length, "адрес", "адреса", "адресов"), sub: "раскрыть", ips: f.addrs.map(a => a.ip), open: key, tip: more(f.addrs.map(a => a.ip), 12) }];
    return f.addrs.map(a => {
      const ports = portsOf(a);
      return { label: a.ip, sub: ports || a.ptr || "", ips: [a.ip], tip: [a.ip, a.ptr, (a.as || {}).prefix, ports && "порты " + ports, answersOf(a).join(", ")].filter(Boolean).join("\n") };
    });
  }

  // Рисует в svg под ширину room; many - с какого числа имен сворачивать. Возвращает подсказку под схемой.
  function draw(svg, room, many = 200) {
    const collapse = hosts.length > many;
    const width = Math.max(NARROW, Math.min(room || NARROW, WIDEST)) - 4, gap = Math.max(24, Math.round(width * .04));
    const root = Math.min(190, Math.max(110, Math.round(width * .16))), rest = width - root - ROLE - 3 * gap - 10;
    const name = Math.round(rest / 2), addr = rest - name;
    const WIDE = { root, role: ROLE, name, addr }, COL = { root: 0, role: root + gap, name: root + ROLE + 2 * gap, addr: root + ROLE + name + 3 * gap };
    svg.replaceChildren();
    const nodes = [], edges = [], names = nameNodes(collapse);
    // Адреса - рамками по сетям: сначала сети с сайтами, потом почта и DNS, как и имена.
    const used = new Set(names.flatMap(n => n.ips));
    const frames = networks.map(n => ({ net: n, addrs: addrs.filter(a => addrNet(a) === netKey(n) && used.has(a.ip)) })).filter(f => f.addrs.length);
    const order = f => f.addrs.some(a => list(a.hosts).length) ? 0 : f.addrs.some(a => list(a.mx).length) ? 1 : 2;
    frames.sort((a, b) => order(a) - order(b));
    const rank = new Map(), slotOf = new Map();
    for (const f of frames) {
      f.slots = slots(f, collapse);
      for (const s of f.slots) for (const ip of s.ips) { slotOf.set(ip, s); rank.set(ip, rank.size); }
    }
    const roleRank = { A: 0, MX: 1, NS: 2 };
    const mean = n => n.ips.length ? n.ips.reduce((s, ip) => s + (rank.get(ip) ?? 0), 0) / n.ips.length : 1e9;
    names.sort((a, b) => roleRank[a.role] - roleRank[b.role] || mean(a) - mean(b) || a.label.localeCompare(b.label));

    // Выше тот столбец, где строк больше; второй тянется к своим соседям, не накладываясь.
    const frameH = f => f.slots.length * ROW + 28;
    const addrTotal = frames.reduce((s, f) => s + frameH(f) + 12, 0), nameTotal = names.length * ROW;
    const nameByIP = new Map();
    names.forEach(n => n.ips.forEach(ip => (nameByIP.get(ip) || nameByIP.set(ip, []).get(ip)).push(n)));
    const placeNames = want => { let y = 0; for (const n of names) { n.y = Math.max(y, want(n)); y = n.y + ROW; } };
    const placeFrames = want => {
      let y = 0;
      for (const f of frames) {
        f.y = Math.max(y, want(f));
        f.slots.forEach((s, i) => { s.y = f.y + 24 + i * ROW; });
        y = f.y + frameH(f) + 12;
      }
    };
    if (addrTotal >= nameTotal) {
      placeFrames(() => 0);
      placeNames(n => n.ips.length ? avg(n.ips.map(ip => (slotOf.get(ip) || {}).y || 0)) : 0);
    } else {
      placeNames(() => 0);
      placeFrames(f => { const ys = f.addrs.flatMap(a => (nameByIP.get(a.ip) || []).map(n => n.y)); return ys.length ? avg(ys) - frameH(f) / 2 : 0; });
    }
    const bottom = Math.max(...names.map(n => n.y + ROW), ...frames.map(f => f.y + frameH(f)), 60);

    const add = (kind, label, sub, y, opt = {}) => {
      const n = { kind, x: COL[kind], w: WIDE[kind], y, label, sub, links: [], ...opt };
      nodes.push(n);
      return n;
    };
    const link = (a, b) => { const e = { a, b }; edges.push(e); a.links.push(e); b.links.push(e); };
    const top = add("root", rep.domain, "", bottom / 2 - H / 2, { tip: rep.domain });
    for (const role of ["A", "MX", "NS"]) {
      const mine = names.filter(n => n.role === role);
      if (!mine.length) continue;
      const r = add("role", role, "", avg(mine.map(n => n.y)));
      link(top, r);
      for (const n of mine) { n.node = add("name", n.label, n.sub, n.y, { dot: n.dot, tip: n.tip, open: n.open }); link(r, n.node); }
    }
    for (const f of frames) {
      svg.append(svgEl("rect", { class: "frame", x: COL.addr - 10, y: f.y, width: WIDE.addr + 20, height: frameH(f) - 4, rx: 8 }));
      svg.append(svgEl("text", { class: "net", x: COL.addr, y: f.y + 12 }, fit(netName(f.net) + (f.net.cdn ? " (CDN)" : "") + (f.net.countries ? ", " + f.net.countries.slice(0, 3).join(" ") : ""), WIDE.addr)));
      for (const s of f.slots) {
        const node = add("addr", s.label, s.sub, s.y, { tip: s.tip, open: s.open });
        for (const n of new Set(s.ips.flatMap(ip => nameByIP.get(ip) || []))) link(n.node, node);
      }
    }
    svg.setAttribute("width", width + 4);
    svg.setAttribute("height", bottom + 8);
    svg.setAttribute("viewBox", "-2 -4 " + (width + 4) + " " + (bottom + 8));

    const layer = svgEl("g", {});
    svg.prepend(layer);
    for (const e of edges) {
      const x1 = e.a.x + e.a.w, y1 = e.a.y + H / 2, x2 = e.b.x, y2 = e.b.y + H / 2, mid = (x1 + x2) / 2;
      e.path = svgEl("path", { class: "edge", d: `M${x1},${y1} C${mid},${y1} ${mid},${y2} ${x2},${y2}` });
      layer.append(e.path);
    }
    for (const n of nodes) {
      const g = svgEl("g", { class: "node " + n.kind + (n.open !== undefined ? " more" : ""), tabindex: 0 });
      g.append(svgEl("rect", { x: n.x, y: n.y, width: n.w, height: H, rx: 4 }));
      if (n.tip) g.append(svgEl("title", {}, n.tip));
      let left = n.x + 8, space = n.w - 16;
      if (n.dot) { g.append(svgEl("circle", { class: "dot " + n.dot, cx: left + 4, cy: n.y + H / 2, r: 4 })); left += 14; space -= 14; }
      const label = fit(n.label, space - (n.kind === "addr" ? Math.min(90, n.sub.length * CHAR + 8) : n.sub ? n.sub.length * CHAR + 8 : 0));
      g.append(svgEl("text", { x: left, y: n.y + H / 2 + 1 }, label));
      if (n.sub) g.append(svgEl("text", { class: "sub", x: n.x + n.w - 8, y: n.y + H / 2 + 1, "text-anchor": "end" }, fit(n.sub, space - label.length * CHAR - 8)));
      g.addEventListener("mouseenter", () => light(n));
      g.addEventListener("focus", () => light(n));
      g.addEventListener("mouseleave", () => light(null));
      g.addEventListener("blur", () => light(null));
      if (n.open !== undefined) {
        const open = () => { opened.add(n.open); draw(svg, room, many); };
        g.addEventListener("click", open);
        g.addEventListener("keydown", e => { if (e.key === "Enter") open(); });
      }
      svg.append(g);
      n.g = g;
    }

    // Цепочка узла: вправо до адресов и влево до домена.
    function light(n) {
      const on = new Set(), lines = new Set();
      const walk = (x, side) => {
        on.add(x);
        for (const e of x.links) {
          const next = side > 0 ? e.b : e.a;
          if (next !== x && !lines.has(e)) { lines.add(e); walk(next, side); }
        }
      };
      if (n) { walk(n, 1); walk(n, -1); }
      svg.classList.toggle("dim", !!n);
      for (const x of nodes) x.g.classList.toggle("on", on.has(x));
      for (const e of edges) e.path.classList.toggle("on", lines.has(e));
    }
    return (collapse ? "Имена и адреса одной сети свернуты в счетчик, клик раскрывает. " : "") + "Наведи на узел - подсветится его цепочка.";
  }

  return { list, hosts, addrs, networks, portsOf, answersOf, more, plural, netName, ownerOf, placeOf, state, whatOf, draw };
}
