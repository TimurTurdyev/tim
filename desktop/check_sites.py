"""Сайты: список, карточка и проверка по шагам на подставной сети. Имена и адреса вымышлены."""
import datetime, hashlib, json, os, re, subprocess, time


def run(c, home):
    js, view, ok, wait, click, key, shot = c.js, c.view, c.ok, c.wait, c.click, c.key, c.shot
    config, net = home / ".config/tim/config.toml", home / "net.json"
    names = ["shop.invalid", "blog.invalid", "docs.invalid", "new.invalid"]
    now = lambda: datetime.datetime.now(datetime.timezone.utc)

    def saved(name, hours, site=("ok", "200"), cert=("ok", "61 дн"), dmarc=True):
        at = (now() - datetime.timedelta(hours=hours)).isoformat()
        parts = [{"Name": n, "Level": "ok", "At": at} for n in ("MX", "SPF", "DKIM")] + [{"Name": "DMARC", "Level": "ok" if dmarc else "bad", "Why": None if dmarc else ["нет DMARC"], "At": at}]
        checks = [{"Name": "сайт", "Level": site[0], "Text": site[1], "At": at}, {"Name": "сертификат", "Level": cert[0], "Text": cert[1], "At": at},
                  {"Name": "почта", "Level": "ok" if dmarc else "bad", "Text": "ок" if dmarc else "плохо", "Detail": "" if dmarc else "почта: нет DMARC", "At": at, "Parts": parts},
                  {"Name": "домен", "Level": "ok", "Text": "200 дн", "At": at}]
        path = home / f".local/state/tim/checks/{name}.json"
        path.with_suffix(".new").write_text(json.dumps({"fetched": at, "value": {"Name": name, "Checks": checks}}))
        path.with_suffix(".new").rename(path)

    def network(**change):
        base = {"shop.invalid": {"addrs": ["2001:db8::17", "192.0.2.17"], "dead": ["2001:db8::17"]}, "blog.invalid": {"addrs": ["192.0.2.18"]}, "docs.invalid": {"addrs": ["192.0.2.19"]}}
        for name, more in change.items():
            base[f"{name}.invalid"] |= more
        net.write_text(json.dumps(base))

    hold = lambda name, stage, on=True: (home / f"net-hold-{name}-{stage}").touch() if on else (home / f"net-hold-{name}-{stage}").unlink(missing_ok=True)
    site = lambda name: f"v.sites.find(s => s.name === '{name}')"

    def size(width, height):
        c.tool("window_control", action="set_size", width=width, height=height)
        time.sleep(.3)

    for name in names[:3]:
        saved(name, 3, dmarc=name != "blog.invalid")
    network(shop={"tls": "hang"})
    config.write_text("sites = " + json.dumps(names) + "\n")
    js("window.tim.go('sites')")
    ok("список прочитан", wait(f"v.sites.length === 4 && {site('shop.invalid')}?.at > 0", 90, view), str(view("v.sites")))
    ok("почта не красит доступность", view(f"{site('blog.invalid')}.open.level") == "ok" and view(f"{site('blog.invalid')}.group") == 1)

    click("[data-row='shop.invalid']")
    size(980, 560)
    js("(document.querySelector('[data-row=\"shop.invalid\"]').focus(), 1)")
    hold("shop.invalid", "tls")
    click("aside [data-act=steps]")
    ok("шаги приходят по одному", wait(f"{site('shop.invalid')}.steps?.busy && {site('shop.invalid')}.steps.list.find(s => s.id === 'tls').state === 'ask'", 10, view), str(view(site("shop.invalid"))))
    ok("прежний ответ виден рядом с новым", wait("text('.hops').includes('192.0.2.17') && text('.hops').includes('через VPN, utun4')") and js("text('aside').includes('До этого: 200') && !text('aside').includes('Замечаний нет')"), js("text('aside')"))
    ok("карточка не шире своего места", js("(b => b.scrollWidth <= b.clientWidth)($('aside'))"))
    ok("фокус остался на строке", js("document.activeElement?.dataset.row") == "shop.invalid")
    shot("sites-steps-busy")
    hold("shop.invalid", "tls", False)
    ok("остановка на TLS названа", wait("text('.hops').includes('Остановилось на шаге TLS') && text('.hops').includes('Сертификат не получен за 5 с')", 15), js("text('.hops')"))
    ok("общая проверка и ее давность не тронуты", view(f"{site('shop.invalid')}.at < Date.now() - 3 * 3600e3 + 60e3 && {site('shop.invalid')}.checks.find(c => c.name === 'сертификат').text === '61 дн'"))
    ok("в строке короткая причина, прежний сертификат с давностью", js("(t => t.includes('таймаут TLS') && t.includes('61 дн') && t.includes('3 ч назад'))(text('[data-row=\"shop.invalid\"]'))"), js("text('[data-row=\"shop.invalid\"]')"))
    shot("sites-steps")
    shot("sites-steps-light", light=True)

    ok("через VPN соединение не выдано за ответ сайта", js("document.querySelectorAll('.hops .caveat').length") == 1 and js("text('.hops .caveat')").startswith("TCP через VPN установлен"), js("text('.hops')"))

    # Внутренний адрес: назван тот, с которым соединились, и только он.
    network(shop={"addrs": ["192.168.50.7"], "dead": [], "tls": "hang"})
    click("aside [data-act=steps]")
    ok("внутренний адрес назван", wait("document.querySelectorAll('.hops .caveat').length === 2 && text('.hops .caveat').startsWith('192.168.50.7 - внутренний адрес')", 15), js("text('.hops')"))
    ok("общая оговорка не повторяет пометки", "Это один запрос" not in js("text('.hops')"), js("text('.hops')"))
    ok("пометки не шире карточки", js("(b => b.scrollWidth <= b.clientWidth)($('aside'))"))
    js("$('.hops').scrollIntoView() ?? 1")
    shot("sites-inner")
    shot("sites-inner-light", light=True)
    network(shop={"addrs": ["192.168.50.7", "192.0.2.17"], "dead": ["192.168.50.7"]})
    click("aside [data-act=steps]")
    ok("публичный не обвинен из-за соседнего", wait("text('.hops').includes('Сайт ответил. HTTP 200') && text('.hops').includes('Адрес соединения: 192.0.2.17') && text('.hops').includes('Это один запрос') && !$('.hops .caveat')", 15), js("text('.hops')"))
    network(shop={"tls": "hang"})
    click("aside [data-act=steps]")
    wait("text('.hops').includes('Остановилось на шаге TLS')", 15)

    # Повтор: прежний итог стоит, пока идут новые шаги, а остановка его возвращает.
    hold("shop.invalid", "tcp")
    click("aside [data-act=steps]")
    ok("повторный запуск не возвращает старую проверку", wait(f"{site('shop.invalid')}.steps.busy && {site('shop.invalid')}.open.brief === 'таймаут TLS'", 10, view))
    click("aside [data-act=steps-stop]")
    ok("остановка возвращает прежний итог", wait("text('.hops').includes('Остановилось на шаге TLS')"), js("text('.hops')"))
    hold("shop.invalid", "tcp", False)
    ok("история показывает проверку", wait("text('aside .log:last-child').includes('Таймаут TLS')"), js("text('aside')"))

    # Закрытый сайт: ответ на "почему" открывается своей страницей, чужие команды только копируются.
    (home / "answers").mkdir(exist_ok=True)
    (home / "answers/why shop.invalid.json").write_text(json.dumps({"report": {"title": "shop.invalid", "verdict": {"level": "bad", "text": "Не запущен php8.2-fpm: остановлен в 10:00:07"}, "blocks": [
        {"facts": [{"key": "у кого", "value": "не только у тебя, у других тоже"}]}, {"facts": [{"key": "клиенту", "value": "Сайт shop.invalid не открывается."}]},
        {"facts": [{"key": "запустить", "value": "ssh prod sudo systemctl start php8.2-fpm"}]}]}}))
    ok("у закрытого сайта есть \"Почему\"", js("text('aside [data-run=\"why shop.invalid\"]')").strip() == "Почему", js("text('aside')"))
    click("aside [data-run='why shop.invalid']")
    ok("ответ на своей странице", wait("text('h1') === 'why shop.invalid' && document.body.innerText.includes('остановлен в 10:00:07')"), js("text('h1')"))
    ok("слова для клиента копируются, команда на сервер не выполняется", js("!!$('[data-act=copy][data-args*=\"Сайт shop.invalid\"]') && !!$('[data-act=copy][data-args*=\"systemctl start\"]') && !$('[data-run*=systemctl]')") is True)
    shot("sites-why")
    shot("sites-why-light", light=True)
    js("window.tim.go('sites')")
    click("[data-row='shop.invalid']")

    def fill(selector, value):
        js(f"(e => {{ e.value = {json.dumps(value)}; e.dispatchEvent(new Event('input', {{bubbles: true}})); return 1 }})($({json.dumps(selector)}))")

    def net_log():
        return (home / "net-log").read_text() if (home / "net-log").exists() else ""

    # Список.
    quiet = net_log()
    click("header [data-site=add]")
    ok("окошко ставит курсор в поле", wait("document.activeElement?.id === 'site-name'"))
    for bad, why in (("http://a.invalid", "по https"), ("a.invalid/admin", "путь и параметры"), ("192.0.2.1", "впиши доменное имя сайта"), ("SHOP.invalid", "уже есть")):
        fill("#site-name", bad)
        ok(f"не принято: {bad}", wait(f"text('.site-box .bad').includes('{why}') && $('#site-yes').disabled"), js("text('.site-box')"))
    fill("#site-name", "wiki.invalid")
    ok("видна точная разница", wait("text('.site-box .plus').includes('wiki.invalid') && !$('#site-yes').disabled"), js("text('.site-box')"))
    js("$('#site-name').setSelectionRange(4, 4) ?? 1")
    saved("docs.invalid", 2)  # чужая проверка обновляет страницу посреди набора
    ok("обновление со стороны дошло", wait(f"{site('docs.invalid')}.at > Date.now() - 2.5 * 3600e3", 10, view))
    ok("набор не сбит", js("$('#site-name').value === 'wiki.invalid' && $('#site-name').selectionStart === 4 && document.activeElement.id === 'site-name'"))
    shot("sites-add")
    text = config.read_text()
    config.write_text("# чужое\n" + text)
    click("#site-yes")
    ok("правка мимо окна не затерта", wait("text('.site-box .bad').includes('изменился') && !$('#site-yes').disabled") and config.read_text() == "# чужое\n" + text, js("text('.site-box')"))
    click("#site-yes")
    ok("сайт добавлен, возврат назван", wait("text('.box').includes('wiki.invalid добавлен') && text('.box').includes('cp ')") and "# чужое" in config.read_text() and "wiki.invalid" in config.read_text(), js("text('.box')"))
    click("[data-close]")
    ok("новый сайт выбран", wait("text('aside h1') === 'wiki.invalid'"))
    ok("правка списка не ходит в сеть", net_log() == quiet)

    # Наблюдение: 503 видно сразу, падение - со второго раза, удаление гасит его вместе с поздним ответом.
    network(blog={"status": 404}, docs={"status": 503})
    click("[data-row='blog.invalid']")
    click("aside [data-site=follow]")
    ok("частота названа", wait("text('.site-box').includes('Раз в') && $('[data-pace=\"60\"]').getAttribute('aria-pressed') === 'true'"))
    click("[data-pace='30']")
    shot("sites-follow-ask")
    click("#follow-yes")
    ok("404 - ответ с замечанием", wait(f"{site('blog.invalid')}.follow?.count === 1 && {site('blog.invalid')}.open.text === '404' && {site('blog.invalid')}.open.level === 'warn' && {site('blog.invalid')}.follow.state === 'up'", 10, view), str(view(site("blog.invalid"))))
    ok("видно, что слежение идет", wait("text('aside').includes('Слежу раз в 30 с') && text('[data-row=\"blog.invalid\"]').includes('слежу')"), js("text('aside')"))
    shot("sites-follow")
    click("[data-row='docs.invalid']")
    hold("docs.invalid", "http")
    click("aside [data-site=follow]")
    wait("!!$('#follow-yes')")
    click("#follow-yes")
    ok("наблюдение ждет ответа", wait("text('aside').includes('Жду первого ответа')"))
    end = time.time() + 5
    while "http docs.invalid" not in net_log() and time.time() < end:
        time.sleep(.1)
    click("aside [data-site=edit]")
    wait("!!$('.site-box .danger')")
    click(".site-box .danger")
    ok("сказано, что наблюдение остановится", wait("text('.site-box').includes('Наблюдение за ним остановится') && text('.site-box .minus').includes('docs.invalid')"), js("text('.site-box')"))
    ok("длинная разница видна целиком", js("(e => e.scrollWidth <= e.clientWidth)($('.site-box .lines'))"))
    shot("sites-drop")
    click("#site-yes")
    ok("сайт убран", wait("text('.box').includes('docs.invalid убран')") and "docs.invalid" not in config.read_text())
    hold("docs.invalid", "http", False)
    click("[data-close]")
    time.sleep(.6)
    ok("поздний ответ не вернул сайт", view("!v.sites.some(s => s.name === 'docs.invalid')") and not (home / ".local/state/tim/history/docs.invalid.json").exists())
    click("[data-row='blog.invalid']")
    click("aside [data-act=follow-stop]")
    ok("после остановки остается последний ответ", wait(f"!{site('blog.invalid')}.follow && {site('blog.invalid')}.open.text === '404'", 10, view))

    # Расписание на подставном launchctl.
    plist, loaded = home / "Library/LaunchAgents/dev.tim.sites.plist", home / "loaded"
    click("header [data-site=daily]")
    ok("охват назван до включения", wait("text('.site-box').includes('Выключена') && text('.site-box').includes('4 сайта') && !$('#daily-on').disabled"), js("text('.site-box')"))
    ok("путь к заданию короткий", wait("text('.site-box').includes('Задание: ~/Library/LaunchAgents/dev.tim.sites.plist')"), js("text('.site-box')"))
    shot("sites-daily")
    fill("#daily-at", "08:15")
    click("#daily-on")
    ok("расписание включено", wait("text('.site-box .ok').includes('08:15') && $('#daily-on').disabled") and plist.exists() and str(home / "bin/tim") in plist.read_text() and str(config) in plist.read_text(), js("text('.site-box')"))
    (home / "no-bootstrap").touch()
    before = plist.read_text()
    fill("#daily-at", "10:00")
    click("#daily-on")
    ok("отказ системы сказан, файл прежний", wait("!!$('.site-box [role=alert]')", 12) and plist.read_text() == before, js("text('.site-box')"))
    (home / "no-bootstrap").unlink()
    loaded.write_text(str(plist))
    click("[data-close]")
    click("header [data-site=daily]")
    ok("состояние перечитано", wait("text('.site-box').includes('каждый день в 08:15') && !$('#daily-off').disabled"), js("text('.site-box')"))
    # Пока окошко открыто, список поменяли из терминала: кнопка решает не то, что на экране.
    text = config.read_text()
    config.write_text(text.replace('"new.invalid"', '"new.invalid", "late.invalid"'))
    click("#daily-off")
    ok("по устаревшему экрану не выключает", wait("text('.site-box [role=alert]').includes('изменились')") and plist.exists() and loaded.exists(), js("text('.site-box')"))
    config.write_text(text)
    mine = plist.read_text()
    plist.write_text(mine.replace("<integer>8</integer>", "<integer>11</integer>"))
    click("[data-close]")
    click("header [data-site=daily]")
    ok("правленное руками не трогает", wait("text('.site-box').includes('правили руками') && !$('#daily-off') && $('#daily-on').disabled"), js("text('.site-box')"))
    stamp = re.search(r"<string>([0-9a-f]{16})</string>\n\t</array>", mine)[1]
    blank = mine.replace(str(config), "/tmp/other.toml").replace(stamp, "0" * 16)
    other = blank.replace("0" * 16, hashlib.sha256(blank.encode()).hexdigest()[:16])
    plist.write_text(other)
    click("[data-close]")
    click("header [data-site=daily]")
    ok("расхождение с системой названо", wait("text('.site-box').includes('Система держит не то задание') && !$('#daily-off').disabled"), js("text('.site-box')"))
    shot("sites-daily-stale")
    loaded.with_name("copy").write_text(other)
    click("[data-close]")
    click("header [data-site=daily]")
    ok("задание другого конфига названо", wait("text('.site-box').includes('/tmp/other.toml') && text('#daily-on') === 'Перевести сюда' && !$('#daily-on').disabled"), js("text('.site-box')"))
    shot("sites-daily-other")
    click("#daily-on")
    ok("перевод по явной кнопке", wait("$('#daily-on')?.textContent === 'Сменить время'") and str(config) in plist.read_text(), js("text('.site-box')"))
    ok("незнакомое действие отклонено", js("(await (await fetch('/api/daily', {method: 'POST', body: new URLSearchParams({do: 'wipe'})})).json()).error === 'такого действия нет'") and plist.exists())
    click("#daily-off")
    ok("расписание выключено", wait("text('.site-box').includes('Выключена')") and not plist.exists() and not loaded.exists(), js("text('.site-box')"))
    plist.with_name("dev.tim.check.plist").write_text("чужое")
    click("[data-close]")
    click("header [data-site=daily]")
    ok("конфликт с обходом назван", wait("text('.site-box').includes('tim check') && $('#daily-on').disabled"), js("text('.site-box')"))
    shot("sites-daily-conflict")
    plist.with_name("dev.tim.check.plist").unlink()
    click("[data-close]")

    # Из "Сейчас" к проверке по шагам.
    js("($('[data-go=now]') ?? $('nav a')).click() ?? 1")
    wait("!!$('[data-row*=\"blog.invalid\"]')")
    click("[data-row*='blog.invalid']")
    click("aside [data-go=sites]")
    ok("из Сейчас к шагам", wait("text('aside h1') === 'blog.invalid' && !!$('aside [data-act=steps]')"), js("text('aside')"))

    ok("при 404 не сказано, что замечаний нет", "Замечаний нет" not in js("text('aside')"), js("text('aside')"))

    # Перенаправление на чужой сбой: он назван чужим. Непригодная запись списка не проверяется и правится из окна.
    text = config.read_text()
    config.write_text(text.replace('"new.invalid"', '"new.invalid", "https://odd.invalid:8443/in?key=secret"'))
    ok("непригодная запись названа", wait("text('.odd').includes('odd.invalid') && text('.odd').includes('порту 443') && !text('.odd').includes('secret')"), js("text('.scroll')"))
    network(shop={"status": 302, "location": "https://blog.invalid/in?key=secret"}, blog={"status": 503})
    click("[data-row='shop.invalid']")
    quiet = net_log()
    click("aside [data-act=sites]")
    ok("чужой сбой назван чужим", wait("text('aside').includes('Не открывается. Перенаправляет на blog.invalid, а там 503') && !text('aside').includes('журнал - tim server') && !text('aside').includes('secret')", 15), js("text('aside')"))
    ok("причина названа один раз, действие осталось", js("text('aside').toLowerCase().split('а там 503').length") == 2 and js("text('aside .causes').includes('tim http')"), js("text('aside')"))
    ok("прошлые шаги названы прошлыми", js("text('.hops h2')") == "Ранее. Остановилось на шаге TLS", js("text('.hops h2')"))
    ok("сводка в шапке не обрезана", js("(e => e && e.clientWidth > 0 && e.scrollWidth <= e.clientWidth && e.innerText === 'ОК 0/4')($('header > span.grow'))"), js("text('header')"))
    ok("в истории видно, кто ответил", wait("text('aside .log:last-child').includes('503 после перенаправления на blog.invalid')"), js("text('aside .log:last-child')"))
    ok("непригодная запись не опрошена", "odd.invalid" not in net_log())
    shot("sites-elsewhere")
    click(".odd [data-site=edit]")
    ok("запись исправляется", wait("$('#site-name')?.value === 'odd.invalid' && !$('#site-yes').disabled"), js("text('.site-box')"))
    shot("sites-odd")
    click("#site-yes")
    ok("после правки запись проверяется", wait("!$('.odd') && !!$('[data-row=\"odd.invalid\"]')") and '"odd.invalid"' in config.read_text() and "8443" not in config.read_text(), js("text('.box')"))
    click("[data-close]")
    click("[data-row='blog.invalid']")

    # Клавиши и возврат, широкое окно, пустой и нечитаемый список.
    js("(document.querySelector('[data-row=\"blog.invalid\"]').focus(), 1)")
    key("ArrowDown")
    ok("стрелка ведет по списку", wait("document.activeElement?.dataset.row && document.activeElement.dataset.row !== 'blog.invalid' && text('aside h1') === document.activeElement.dataset.row"), js("document.activeElement?.dataset.row"))
    size(1440, 900)
    shot("sites-wide")
    shot("sites-wide-light", light=True)
    size(980, 560)
    config.write_text("sites = [")
    ok("нечитаемый список назван, прежний на месте", wait("text('footer').includes('не прочитан') && !!$('[data-row=\"shop.invalid\"]')"), js("text('footer')"))
    quiet = net_log()
    click("[data-row='shop.invalid']")
    click("aside [data-act=steps]")
    time.sleep(.5)
    ok("по нечитаемому списку не проверяет", net_log() == quiet)
    config.write_text("sites = []\n")
    ok("пустой список зовет добавить", wait("text('.empty').includes('пока нет сайтов') && !!$('.empty [data-site=add]')"), js("text('.empty')"))
    shot("sites-empty")
