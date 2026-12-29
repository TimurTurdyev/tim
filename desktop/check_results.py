"""Возврат из разбора: что изменилось, у кого и что осталось. Ответы команд выдуманные, запись проверок настоящая,
серверы - через подставной ssh."""
import datetime, json, time

NAMES = {"сайт": ("200", ""), "сертификат": ("60 дн", ""), "почта": ("ок", ""), "домен": ("200 дн", "")}
TROUBLE = {"сайт": ("502", "сайт отвечает 502"), "сертификат": ("3 дн", "сертификат истекает через 3 дн"), "почта": ("плохо", "почта: нет DMARC"), "домен": ("5 дн", "домен оплачен на 5 дн")}


# Порты и память этой машины к делу не относятся и на снимках не нужны.
OURS = """(window.realFetch ??= window.fetch, window.fetch = async (u, o) => { const r = await realFetch(u, o); if (String(u) !== '/api/view') return r; const v = await r.json();
  v.troubles = (v.troubles ?? []).filter(t => t.from !== 'mac' && t.from !== 'ports'); v.ports = []; v.machine = {at: Date.now(), disk: 40, diskFree: 3e11, memFree: 50};
  v.summary.text = v.summary.text.replace(/\\d+/, v.troubles.filter(t => t.group === 0).length); return new Response(JSON.stringify(v)); }, window.tim.pull(), 1)"""


def run(c, home):
    c.js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
    hang = home / ".config/tim/commands/tim-hang"
    slow = hang.read_text()
    hang.write_text('#!/bin/sh\n# tim: title=Зависший\necho "{}"\n')
    c.js(OURS)
    js, ok, wait, view, click, key, shot = c.js, c.ok, c.wait, c.view, c.click, c.key, c.shot
    now = lambda: datetime.datetime.now(datetime.timezone.utc)
    answers = home / "answers"
    answers.mkdir(exist_ok=True)

    def check(name, level="ok", ago=0, **more):
        text, why = (NAMES if level in ("ok", "skip") else TROUBLE)[name]
        at = (now() - datetime.timedelta(seconds=ago)).isoformat()
        one = {"Name": name, "Level": level, "Text": "-" if level == "skip" else text, "Detail": why, "At": at} | more
        if name == "почта":
            unread = more.get("Unread", "")
            one["Parts"] = [{"Name": n, "Level": "skip", "Miss": at} if n in unread else {"Name": n, "Level": "bad" if n == "DMARC" and level == "bad" else "ok", "At": at,
                             **({"Why": ["нет DMARC"]} if n == "DMARC" and level == "bad" else {})} for n in ("MX", "SPF", "DKIM", "DMARC")]
        return one

    def site(name, hours=3, **bad):
        """Прошлая проверка сайта; bad - имя проверки латиницей."""
        words = {"mail": "почта", "cert": "сертификат", "reg": "домен", "http": "сайт"}
        rows = [check(n, bad.get(next(k for k, w in words.items() if w == n), "ok"), hours * 3600) for n in NAMES]
        for r in rows:
            if r["Name"] != "почта":
                del r["At"]
        at = now() - datetime.timedelta(hours=hours)
        (home / f".local/state/tim/checks/{name}.json").write_text(json.dumps({"fetched": at.isoformat(), "value": {"Name": name, "Checks": rows}}))

    def reply(line, *found, error="", fail="", hold=False):
        body = {"error": error, "fail": fail, "answers": list(found)}
        if not error:
            body["report"] = {"title": line, "blocks": [{"note": "вымышленный отчет"}]}
        (answers / f"{line}.json").write_text(json.dumps(body))
        flag = answers / f"{line}.hold"
        flag.touch() if hold else flag.unlink(missing_ok=True)

    host = lambda name, one: {"host": name, "check": one}
    domain = lambda name, one: {"domain": name, "check": one}

    def ended(line):
        ok(f"{line}: закончен", wait(f"(r => !!r && !r.busy)(v.runs?.find(r => r.line === {json.dumps(line)}))", 20, view))

    def start(line):
        """Разбор кнопкой карточки или, если кнопки нет, через Cmd+K."""
        button = f'aside [data-run="{line}"]'
        if js(f"!!$({json.dumps(button)})"):
            click(button)
        else:
            c.ask(line)
            key("Enter")
        wait(f"document.querySelector('header h1')?.title === {json.dumps(line)}")

    told = lambda: js("text('.told')")
    row = lambda name: f"$('[data-row=\"site:{name}\"]')"
    urgent = lambda: view("v.troubles.filter(t => t.group === 0).length")
    names = ["shop.invalid", "blog.invalid", "docs.invalid", "zeta.invalid", "new.invalid"]
    for n, bad in (("shop.invalid", {"mail": "bad"}), ("blog.invalid", {"mail": "bad", "cert": "bad"}), ("docs.invalid", {"cert": "bad"}), ("zeta.invalid", {"reg": "bad"})):
        site(n, **bad)
    (home / ".local/state/tim/checks/new.invalid.json").unlink(missing_ok=True)
    (home / ".config/tim/config.toml").write_text("sites = " + json.dumps(names) + "\n")
    # Любой разбор перечитывает список; этот ни о ком не спрашивает.
    reply("cert blog.invalid:8443")
    js("window.tim.go('now')")
    reply("mail other.invalid", domain("other.invalid", check("почта")))
    js("fetch('/api/do?' + new URLSearchParams([['what', 'run'], ['arg', 'mail other.invalid']]), {method: 'POST'}) && 1")
    ok("вымышленные беды на экране", wait("v.troubles.filter(t => t.id.startsWith('site:')).length === 4 && !v.sites.some(s => s.name === 'mail.invalid') && v.mods.every(m => m.at > 0 || m.error)", 15, view), str(view("v.troubles")))

    # 1. Почта исправлена: строка остается на месте, выбор не прыгает.
    js("window.tim.go('now', 'site:docs.invalid')")
    wait("!!$('[data-row=\"mod:good:диск\"]') && !$('[data-row=\"site:mail.invalid\"]')")
    order = js("[...document.querySelectorAll('[data-row^=\"site:\"]')].map(r => r.dataset.row)")
    js("window.tim.go('now', 'site:shop.invalid')")
    before, runs = urgent(), view("v.runs.length")
    reply("mail shop.invalid", domain("shop.invalid", check("почта")))
    start("mail shop.invalid")
    ended("mail shop.invalid")
    key("Escape")
    ok("на месте беды - что с ней стало", wait(f"{row('shop.invalid')}?.className.includes('gone') && {row('shop.invalid')}.innerText.includes('почта теперь в порядке')"), js("text('.scroll')"))
    ok("место и порядок строк прежние", js("[...document.querySelectorAll('[data-row^=\"site:\"]')].map(r => r.dataset.row)") == order, str(order))
    ok("выбор не перескочил", js("$('.row.on').dataset.row === 'site:shop.invalid' && text('aside h1') === 'shop.invalid'") is True)
    ok("карточка говорит, что изменилось и что осталось", all(w in told() for w in ("tim mail shop.invalid", "почта теперь в порядке")) and "Замечаний нет" in js("text('aside')"), told())
    ok("в счет срочных не идет", urgent() == before - 1 and js(f"$('nav [data-go=now] b')?.innerText === '{before - 1}' && $('.head i').innerText === '{before - 1}'") is True, js("text('nav')") + js("text('.head')"))
    shot("return-fixed-dark")
    shot("return-fixed-light", light=True)
    key("ArrowDown")
    ok("стрелка ведет дальше, строка не мешает", js("$('.row.on').dataset.row") == order[order.index("site:shop.invalid") + 1])
    js("window.tim.go('sites')")
    js("window.tim.go('now')")
    ok("после ухода строки нет", js("!$('.row.gone') && !$('.told')") is True, js("text('.scroll')"))

    # 2. Одна из двух проблем, по меню вместо Назад.
    js("window.tim.go('now', 'site:blog.invalid')")
    reply("cert blog.invalid", host("blog.invalid", check("сертификат")))
    start("cert blog.invalid")
    ended("cert blog.invalid")
    click("nav [data-go=now]")
    ok("остальные проблемы названы", wait("text('.told').includes('Осталось: почта')") and "сертификат теперь в порядке" in told() and js(f"!!{row('blog.invalid')} && !{row('blog.invalid')}.className.includes('gone')") is True, told())
    shot("return-left-dark")

    # 3. Чужой порт, чужое имя.
    start("cert blog.invalid:8443")
    ended("cert blog.invalid:8443")
    key("Escape")
    ok("чужой порт ничего не говорит о сайте", wait("!!$('nav .on')") and "8443" not in told() and view("v.runs[0].line === 'cert blog.invalid:8443' && !v.runs[0].told") is True, told())

    # 4. Стало хуже, фильтр и прокрутка на месте.
    js("window.tim.go('sites')")
    js("($('#filter').value = 'shop', $('#filter').dispatchEvent(new Event('input', {bubbles: true})))")
    click("[data-row='shop.invalid']")
    reply("cert shop.invalid", host("shop.invalid", check("сертификат", "bad", Text="нет", Detail="сертификат не получен: connection refused")), error="shop.invalid:443: connection refused")
    start("cert shop.invalid")
    ended("cert shop.invalid")
    key("Escape")
    ok("отказ сертификата - беда, как и в обычной проверке", wait("text('.told').includes('появилась проблема')") and view("v.sites.find(s => s.name === 'shop.invalid').group") == 0, told())
    ok("фильтр и строка прежние", js("$('#filter').value === 'shop' && $('.row.on').dataset.row === 'shop.invalid'") is True)
    shot("return-worse-light", light=True)

    # 5. site: регистрация, сертификат и ответ вместе; старый ответ новее не затирает.
    reply("site shop.invalid", domain("shop.invalid", check("домен", ago=7200)), host("shop.invalid", check("сертификат")), host("shop.invalid", check("сайт", "bad")))
    start("site shop.invalid")
    ended("site shop.invalid")
    key("Escape")
    ok("site сказал о каждой проверке", wait("text('.told').includes('сертификат теперь в порядке') && text('.told').includes('ответ сайта: появилась проблема')"), told())
    reply("cert shop.invalid", host("shop.invalid", check("сертификат", "bad", ago=1800)))
    start("cert shop.invalid")
    ended("cert shop.invalid")
    key("Escape")
    ok("опоздавший ответ не затер новый и себе ничего не приписал", wait("text('h1') === 'Веб'") and not told() and view("v.sites.find(s => s.name === 'shop.invalid').checks.find(c => c.name === 'сертификат').level") == "ok", told())
    ok("своя давность регистрации", js("[...document.querySelectorAll('aside dt')].find(e => e.textContent === 'домен')?.nextElementSibling.textContent").endswith("2 ч назад"), js("text('aside')"))

    # 6. Возврат до ответа: строка меняется на глазах.
    js("window.tim.go('now', 'site:blog.invalid')")
    reply("mail blog.invalid", domain("blog.invalid", check("почта")), hold=True)
    start("mail blog.invalid")
    key("Escape")
    ok("вернулись раньше ответа: разбор еще идет", wait("text('.told').includes('разбор еще идет')") and js(f"!!{row('blog.invalid')}") is True, told())
    (answers / "mail blog.invalid.hold").unlink()
    ok("ответ пришел уже после возврата", wait(f"{row('blog.invalid')}?.className.includes('gone') && text('.told').includes('почта теперь в порядке')"), told())
    ok("и выбор на месте", js("$('.row.on').dataset.row") == "site:blog.invalid")
    # Новая проверка поверх: беда снова настоящая.
    site("blog.invalid", mail="bad", hours=0)
    js("fetch('/api/do?' + new URLSearchParams([['what', 'run'], ['arg', 'mail other.invalid']]), {method: 'POST'}) && 1")
    wait("text('h1') === 'mail other.invalid'")
    ended("mail other.invalid")
    js("window.tim.go('now', 'site:blog.invalid')")
    ok("новая беда снова в списке как беда", wait(f"!!{row('blog.invalid')} && !{row('blog.invalid')}.className.includes('gone')"), js("text('.scroll')"))

    # 7. Не вышло: отмена, срок, неполный ответ, нет ответа реестра.
    reply("mail blog.invalid", domain("blog.invalid", check("почта")), hold=True)
    start("mail blog.invalid")
    click("header [data-act=halt]")
    ended("mail blog.invalid")
    key("Escape")
    ok("отмена ничего не исправила и названа", wait("text('.told').includes('разбор остановлен')") and js(f"{row('blog.invalid')}.className.includes('gone')") is False, told())
    reply("mail blog.invalid", domain("blog.invalid", check("почта")), fail="не ответил за 15 мин")
    start("mail blog.invalid")
    ended("mail blog.invalid")
    key("Escape")
    ok("срок вышел: данные прежние", wait("text('.told').includes('ответа нет, данные прежние: не ответил за 15 мин')") and js(f"{row('blog.invalid')}.className.includes('gone')") is False, told())
    shot("return-failed-dark")
    reply("mail blog.invalid", domain("blog.invalid", check("почта", "ok", Unread="DMARC")))
    start("mail blog.invalid")
    ended("mail blog.invalid")
    key("Escape")
    ok("неполный ответ беду не снял", wait("text('.told').includes('ответил не на все')") and js(f"{row('blog.invalid')}.className.includes('gone')") is False, told())
    js("window.tim.go('now', 'site:zeta.invalid')")
    reply("domain zeta.invalid --fast", domain("zeta.invalid", check("домен", "skip")), domain("zeta.invalid", check("почта")))
    start("domain zeta.invalid --fast")
    ended("domain zeta.invalid --fast")
    key("Escape")
    ok("реестр не ответил: срок прежний", wait("text('.told').includes('регистрация: ответа нет')") and "Осталось" not in js(f"{row('zeta.invalid')}.innerText"), told())

    # 8. Поиск: вернулись в тот же запрос, итог строкой, набор его убирает.
    reply("cert docs.invalid", host("docs.invalid", check("сертификат")))
    js("window.tim.go('now', 'site:zeta.invalid')")
    c.ask("cert docs.invalid")
    key("Enter")
    wait("text('h1') === 'cert docs.invalid'")
    ended("cert docs.invalid")
    key("Escape")
    ok("поиск с тем же запросом и итогом", wait("$('#query')?.value === 'cert docs.invalid' && text('.last').includes('docs.invalid: сертификат теперь в порядке')"), js("text('.box')"))
    shot("return-search-dark")
    js("($('#query').value = 'zeta', $('#query').dispatchEvent(new Event('input', {bubbles: true})))")
    ok("новый запрос итог не заслоняет", js("text('.last')") == "", js("text('.last')"))
    key("Escape")
    ok("под поиском ушедшая беда на месте, выбор свой", js(f"{row('docs.invalid')}?.className.includes('gone') && $('.row.on').dataset.row === 'site:zeta.invalid'") is True, js("text('.scroll')"))

    # Два разбора сразу: в поиск возвращается итог только своего.
    site("docs.invalid", cert="bad")
    reply("cert zeta.invalid", host("zeta.invalid", check("сертификат", "bad")), hold=True)
    js("window.tim.go('now', 'site:zeta.invalid')")
    start("cert zeta.invalid")
    key("Escape")
    c.ask("cert docs.invalid")
    key("Enter")
    wait("text('h1') === 'cert docs.invalid'")
    ended("cert docs.invalid")
    (answers / "cert zeta.invalid.hold").unlink()
    ended("cert zeta.invalid")
    key("Escape")
    ok("в поиске итог своего разбора, а не последнего", wait("$('#query')?.value === 'cert docs.invalid' && text('.last').startsWith('docs.invalid:')"), js("text('.box')"))
    key("Escape")

    # 9. Сайт, которого еще не проверяли: один разбор не делает его исправным.
    js("window.tim.go('sites', 'new.invalid')")
    reply("site new.invalid", domain("new.invalid", check("домен")), host("new.invalid", check("сертификат")), host("new.invalid", check("сайт")))
    start("site new.invalid")
    ended("site new.invalid")
    key("Escape")
    ok("непроверенное названо", wait("!!$('.told')") and view("v.sites.find(s => s.name === 'new.invalid').group") == 3 and "проверено не все: почта" in js("text('aside')"), js("text('aside')"))

    servers(c, home, told, start, ended)
    widths(c, home, site, reply, domain, check, start, ended)
    js("(window.fetch = realFetch, window.tim.pull(), 1)")
    hang.write_text(slow)


def servers(c, home, told, start, ended):
    js, ok, wait, view, key = c.js, c.ok, c.wait, c.view, c.key
    group = "v.servers.find(s => s.name === 'alpha').group"
    js("window.tim.go('servers', 'alpha')")
    start("server alpha")
    ended("server alpha")
    key("Escape")
    ok("карточка сервера обновлена разбором", wait("text('h1') === 'Серверы'") and view("v.servers.find(s => s.name === 'alpha').at > Date.now() - 60e3") is True and bool(told()), told())
    was = view("v.servers.find(s => s.name === 'alpha').at")
    line = view("v.troubles.find(t => t.ref === 'alpha')?.id ?? ''")
    js(f"window.tim.go('now', {json.dumps(line)})")
    (home / "down-alpha").touch()
    start("server alpha")
    ended("server alpha")
    key("Escape")
    ok("не ответил: выбор на том же сервере", wait("$('.row.on')?.dataset.row === 'server:alpha:silent'"), js("text('.scroll')"))
    ok("сбой назван, данные прежние со своим временем", "не ответил: ssh не подключился" in told() and js("text('aside').split('ssh не подключился').length === 2 && text('aside').includes('Прошлые данные, сняты')") is True and view("v.servers.find(s => s.name === 'alpha').at") == was and view(group) == 3, told())
    c.shot("return-silent-dark")
    (home / "down-alpha").unlink()
    start("server alpha")
    ended("server alpha")
    key("Escape")
    ok("снова отвечает", wait("text('.told').includes('снова отвечает')") and js("$('.row.on').dataset.row") == line, told())
    sample = (home / "server.txt").read_text()
    for pct, words in ((89, "появилось: диск"), (98, 'диск - стало хуже: было "/ 89%", теперь "/ 98%"'), (50, "больше нет: диск")):
        (home / "server.txt").write_text(sample.replace("50% /", f"{pct}% /"))
        start("server alpha")
        ended("server alpha")
        key("Escape")
        ok(f"диск {pct}%: {words}", wait("!!$('.told')") and words in told(), told())
    # Общий опрос начался позже разбора, а ответил раньше.
    (home / "slow-alpha").touch()
    start("server alpha")
    began = view("v.runs[0].started")
    for _ in range(40):
        if not (home / "slow-alpha").exists():
            break
        time.sleep(.1)
    js("fetch('/api/do?what=servers', {method: 'POST'}) && 1")
    ok("опрос успел раньше разбора", wait(f"v.servers.find(s => s.name === 'alpha').at > {began} && v.runs[0].busy", 5, view))
    ended("server alpha")
    key("Escape")
    ok("чужой ответ себе не приписан", wait("text('h1') !== 'Сервер alpha'") and view("v.runs[0].line === 'server alpha' && !v.runs[0].told") is True and not told(), told())
    wait("v.servers.every(s => !s.busy)", 10, view)
    before = view("v.servers.find(s => s.name === 'alpha').at")
    (home / "down-alpha").touch()
    start("server alpha --attacks")
    ended("server alpha --attacks")
    key("Escape")
    ok("частный отчет о состоянии не говорит", wait("text('h1') !== 'server alpha --attacks'") and "attacks" not in told() and view(group) != 3 and view("v.servers.find(s => s.name === 'alpha').at") == before, told())
    (home / "down-alpha").unlink()


def widths(c, home, site, reply, domain, check, start, ended):
    """Узкое окно и 1076: длинное имя, строка не режет соседей и не дает прокрутки вбок."""
    js, ok, wait = c.js, c.ok, c.wait
    name = "very-long-shop-name.example-company.invalid"
    site(name, mail="bad")
    config = home / ".config/tim/config.toml"
    config.write_text(config.read_text().replace('sites = [', f'sites = ["{name}", '))
    mail = "example-company.invalid"
    reply("mail other.invalid", domain("other.invalid", check("почта")))
    start("mail other.invalid")
    ended("mail other.invalid")
    js(f"window.tim.go('now', 'site:{name}')")
    reply(f"mail {mail}", domain(mail, check("почта")))
    start(f"mail {mail}")
    ended(f"mail {mail}")
    c.key("Escape")
    ok("поддомен: разбор почты его домена", wait("$('.row.on.gone')?.innerText.includes('почта теперь в порядке')"), js("text('.scroll')"))
    for width, height, shot in ((980, 620, "return-narrow"), (1076, 680, "return-1076")):
        c.tool("window_control", action="set_size", width=width, height=height)
        time.sleep(.4)
        ok(f"{width}: ничего не вылезает", js("[...document.querySelectorAll('.tile .cut')].every(e => e.scrollWidth <= e.clientWidth) && ['.scroll', 'aside', '.told'].every(q => $(q).scrollWidth <= $(q).clientWidth) && document.body.scrollWidth <= innerWidth") is True)
        c.shot(shot + "-dark")
        c.shot(shot + "-light", light=True)
