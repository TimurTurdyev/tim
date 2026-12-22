"""Раздел "Веб" целиком: вкладки, недавние, избранное, мониторинг рядом с разовой, отчет и его утечки. Сеть подставная,
имена и адреса вымышлены."""
import datetime, json, re, time

LEAK = ("MARK-", "192.0.2.", "10.9.8.7", "mark-path", "mark-query", "secret")


def run(c, home):
    js, view, ok, wait, click, key = c.js, c.view, c.ok, c.wait, c.click, c.key
    config, net, log, board = home / ".config/tim/config.toml", home / "net.json", home / "net-log", home / "clipboard"
    evil = "<img src=x onerror=\"document.title='взлом'\">MARK-TITLE"
    page = f"<html><head><title>{evil.replace('<', '&lt;')}</title><meta name=description content='MARK-DESC'><link rel=canonical href='https://client.invalid/mark-path?mark-query=1'></head><body><h1>MARK-H1</h1></body></html>"
    client = {"addrs": ["192.0.2.17"], "zone": "client.invalid", "mx": ["10 mx1.post.invalid."], "ns": ["ns1.names.invalid."], "txt": ["v=spf1 ip4:10.9.8.7 ~all", "MARK-TXT <b>жирно</b>"],
              "dmarc": ["v=DMARC1; p=reject; rua=mailto:MARK-MAIL@post.invalid"], "body": page}
    long = "very-long-client-name-for-the-printed-report-of-a-small-company." * 2 + "invalid"

    def network(named={}, **change):
        net.write_text(json.dumps({"client.invalid": client | change, "shop.invalid": {"addrs": ["192.0.2.30"], "tls": "expired", "zone": "shop.invalid"}, "blog.invalid": {"addrs": ["192.0.2.31"]},
                                   "other.invalid": {"addrs": ["192.0.2.40"], "zone": "other.invalid"}, long: {"addrs": ["192.0.2.41"], "zone": "invalid", "mx": ["10 mx1.post.invalid."], "body": "<title>a</title><h1>b</h1>"} | named}))

    def saved(name, hours):
        at = (datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(hours=hours)).isoformat()
        checks = [{"Name": n, "Level": "ok", "Text": t, "At": at} for n, t in (("сайт", "200"), ("сертификат", "61 дн"), ("почта", "ок"), ("домен", "200 дн"))]
        (home / f".local/state/tim/checks/{name}.json").write_text(json.dumps({"fetched": at, "value": {"Name": name, "Checks": checks}}))

    def shot(name, light=False):
        js("($('#toast').classList.remove('on'), 1)")
        c.shot(name, light=light)

    def size(width, height):
        c.tool("window_control", action="set_size", width=width, height=height)
        time.sleep(.3)

    def fill(value):
        js(f"(e => {{ e.focus(); e.value = {json.dumps(value)}; e.dispatchEvent(new Event('input', {{bubbles: true}})); return 1 }})($('#once-name'))")
        wait("!$('#once-go').disabled")

    asked = lambda: log.read_text() if log.exists() else ""
    hold = lambda name, stage, on=True: (home / f"net-hold-{name}-{stage}").touch() if on else (home / f"net-hold-{name}-{stage}").unlink(missing_ok=True)
    card = lambda name: click(f"[id='card-{name}']")
    part = lambda name: click(f"#web-{name}")
    done = lambda host, more="true": wait(f"v.once?.host === '{host}' && !v.once.busy && !!v.once.done && ({more})", 20, view)
    fits = lambda: js("document.documentElement.scrollWidth <= innerWidth && [...document.querySelectorAll('header > *, .o-form button, .w-tabs button, aside button, .o-body button')].every(b => b.getBoundingClientRect().right <= innerWidth + 1 && (b.tagName !== 'BUTTON' || b.scrollWidth <= b.clientWidth + 1))")
    draw = lambda: (js("window.tim.pull()"), time.sleep(.3))

    def check(host, more="true"):
        fill(host)
        click("#once-go")
        ok(f"проверено: {host}", done(host, more) and wait("!!$('.o-verdict')"), js("text('.once')"))

    def copied(text):
        end = time.time() + 5
        while (not board.exists() or board.read_text() != text) and time.time() < end:
            time.sleep(.1)
        return board.exists() and board.read_text() == text

    before = config.read_text()
    board.unlink(missing_ok=True)
    size(980, 560)
    network()
    for name in ("shop.invalid", "blog.invalid"):
        saved(name, 3)
    config.write_text('sites = ["shop.invalid", "blog.invalid"]\n')
    js("window.tim.go('sites')")
    ok("свои сайты с заголовками столбцов", wait("text('.cols').replace(/\\s+/g, ' ').trim() === 'HTTP SSL Почта Домен' && !!$('[data-row=\"shop.invalid\"]') && document.querySelectorAll('.row.site').length === 2"), js("text('.cols')"))
    quiet = asked()

    # Избранное: группа сверху, выбор и фокус остаются.
    click("[data-row='shop.invalid']")
    js("($('[data-row=\"shop.invalid\"]').focus(), 1)")
    click("aside [data-star]")
    ok("избранное стоит первым, выбор на месте", wait("text('.scroll .head').startsWith('Избранное') && $('.row.on').dataset.row === 'shop.invalid' && document.activeElement.dataset.row === 'shop.invalid'"), js("text('.scroll')"))
    shot("web-own")
    shot("web-own-light", light=True)

    # Действия подряд: ни одно не теряется, даже когда ответ на первое задержался.
    js("(window.realFetch = window.fetch, window.fetch = async (u, o) => { if (String(u) === '/api/once') { const slow = !window.slowed; window.slowed = true; if (slow) await new Promise(r => setTimeout(r, 600)); } return realFetch(u, o); }, 1)")
    js("(document.querySelector('aside [data-star]').click(), document.querySelector('[data-row=\"blog.invalid\"]').click(), document.querySelector('aside [data-star]').click(), document.querySelector('aside .main').click(), 1)")
    ok("снята одна звезда, поставлена другая, карточка открыта", wait("v.stars?.join() === 'blog.invalid' && v.once?.host === 'blog.invalid'", 10, view), str(view("[v.stars, v.once?.host]")))
    key("Escape")
    js("(window.slowed = false, 1)")
    c.ask("https://late.invalid/reset")
    c.ask("late.invalid")
    js("(document.querySelector('[data-hit=\"once late.invalid\"]').click(), 1)")
    key("Escape")
    time.sleep(1)
    ok("ушли до разбора имени: ни карточки, ни черновика", view("!v.once") and js("text('header h1') === 'Веб' && $('#once-name').value === ''"), js("[text('header h1'), $('#once-name')?.value]"))
    key("Escape")
    js("(window.fetch = realFetch, 1)")
    c.tool("js_eval", js="await fetch('/api/once', {method: 'POST', body: new URLSearchParams({do: 'star', name: 'shop.invalid', era: 0, turn: 0})}); return 1")
    ok("отказ назван", c.tool("js_eval", js="return (await (await fetch('/api/once', {method: 'POST', body: new URLSearchParams({do: 'clear', era: 0, turn: 0})})).json()).error.includes('не выполнено')") is True)
    click("[data-row='blog.invalid']")
    click("aside [data-star]")
    click("[data-row='shop.invalid']")
    click("aside [data-star]")
    ok("избранное снова shop", wait("v.stars?.join() === 'shop.invalid'", 10, view), str(view("v.stars")))

    # Вкладки раздела: пустые состояния честные, в сеть никто не ходит, стрелки ведут по вкладкам.
    part("recent")
    ok("недавних нет, сказано про память", wait("text('.empty').includes('Разовых проверок пока нет') && text('.empty').includes('Только в памяти')"), js("text('.scroll')"))
    part("watch")
    ok("мониторинг: расписание, охват, перемены", wait("text('.w-watch').includes('Выключена') && text('.w-watch').includes('2 сайта из списка') && text('.w-watch').includes('Перемен в истории нет')"), js("text('.w-watch')"))
    ok("стрелка ведет к отчетам", js("($('#web-watch').focus(), $('#web-watch').dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowRight', bubbles: true, cancelable: true})), 1)") and wait("document.activeElement.id === 'web-reports' && text('.empty').includes('Отчетов пока нет')"), js("document.activeElement.id"))
    part("own")
    ok("назад с тем же выбором", wait("text('aside h1') === 'shop.invalid' && $('.row.on').dataset.row === 'shop.invalid'"))

    # Карточка своего сайта: известное с давностью, без запросов; разовая рядом и расходится с мониторингом.
    js("($('[data-row=\"shop.invalid\"]').focus(), 1)")
    key("Enter")
    ok("Enter открыл карточку с известным", wait("text('header h1') === 'shop.invalid' && text('header').includes('мой сайт') && text('.w-own').includes('Отвечает: 200') && /Мониторинг \\d\\d\\.\\d\\d\\.\\d{4} \\d\\d:\\d\\d/.test(text('.w-own h2'))"), js("text('#app') + document.activeElement.outerHTML.slice(0, 200) + text('#over')"))
    ok("фокус не в поле", js("document.activeElement.id") == "card-")
    shot("web-known")
    for name, want in (("ssl", "61 дн"), ("http", "отвечает: 200"), ("seo", "Мониторинг этого не смотрит"), ("report", "Отчета еще нет")):
        card(name)
        ok(f"вкладка {name} из мониторинга", wait(f"text('.o-body').includes({json.dumps(want)})"), js("text('.o-body')"))
    card("")
    ok("ни одного запроса до кнопки", asked() == quiet, asked()[len(quiet):])
    click("#once-go")
    stamps = "(text('.o-verdict') + text('.w-own h2')).match(/\\d\\d\\.\\d\\d\\.\\d{4} \\d\\d:\\d\\d/g)?.length === 2"
    ok("расхождение названо, обе даты рядом", done("shop.invalid") and wait(f"text('.w-differs').includes('Данные мониторинга старше') && {stamps}"), js("text('.o-body')"))
    ok("разовая не попала в мониторинг", view("v.sites.find(s => s.name === 'shop.invalid').checks.find(c => c.name === 'сайт').text === '200'"))
    ok("у вкладки SSL точка цвета беды", js("getComputedStyle($('#card-ssl .dot')).color === getComputedStyle($('.o-verdict .dot')).color"))
    shot("web-differs")
    shot("web-differs-light", light=True)
    click(".w-differs [data-act=sites]")
    ok("мониторинг обновлен явно, расхождение ушло", wait("!$('.w-differs') && text('.w-own').includes('Не открывается')", 20), js("text('.o-body')"))
    js("($('.o-body').scrollTop = 9999, 1)")
    ok("история сайта в карточке", wait("text('.w-own').includes('История') && text('.w-own .log:last-child').includes('проверка')"), js("text('.w-own .log:last-child')"))
    key("Escape")
    ok("Esc: тот же сайт в списке", wait("text('header h1') === 'Веб' && text('aside h1') === 'shop.invalid' && $('.row.on').dataset.row === 'shop.invalid'"))

    # Сбой TLS: в HTTP прочерк, причина в SSL вместе с прежним сроком.
    click("[data-row='shop.invalid']")
    click("aside [data-act=steps]")
    ok("сбой TLS стоит в столбце SSL", wait("(r => r.children[2]?.innerText === '-' && r.children[3]?.className === 'who' && !!r.children[3].querySelector('.bad'))($('[data-row=\"shop.invalid\"]'))", 15), js("text('[data-row=\"shop.invalid\"]')"))

    # Чужой сайт: частичные ответы не сбивают вкладку, фокус и прокрутку.
    hold("client.invalid", "http")
    fill("client.invalid")
    click("#once-go")
    wait("text('.o-wait').includes('HTTPS')", 10)
    card("dns")
    js("($('#card-dns').focus(), $('.o-body').scrollTop = 60, 1)")
    place = lambda: js("[$('.o-body').scrollTop, Math.round($('[data-record=mx]').getBoundingClientRect().top)]")
    top = place()
    hold("client.invalid", "http", False)
    ok("пришел итог: вкладка, фокус и прокрутка те же", done("client.invalid") and wait("text('.o-body').startsWith('Разовая проверка ')") and js("$('#card-dns').getAttribute('aria-selected') === 'true' && document.activeElement.id === 'card-dns'") and place() == top, [js("document.activeElement.id"), top, place()])
    ok("разметка из DNS - текст", js("text('[data-record=txt]').includes('<b>жирно</b>') && !$('[data-record=txt] b')"), js("text('[data-record=txt]')"))
    card("seo")
    ok("разметка из title - текст", wait("text('[data-record=title]').includes('onerror') && !$('.o-body img')") and js("document.title") == "tim", js("text('.o-body')"))
    ok("про robots не сказано лишнего", js("text('[data-record=robots]').includes('общий запрет индексации не найден')"), js("text('[data-record=robots]')"))
    shot("web-seo")
    card("speed")
    ok("четыре замера с полосами", wait("document.querySelectorAll('.w-bar').length === 4 && text('.o-body').includes('Один замер')"), js("text('.o-body')"))
    shot("web-speed")
    card("mail")
    ok("почта: MX, SPF, DMARC", wait("text('.o-body').includes('mx1.post.invalid') && text('[data-record=dmarc]').includes('p=reject')"), js("text('.o-body')"))
    shot("web-mail")

    # Отчет: виден до копирования, без сырых значений; сбой буфера не выдан за успех.
    card("report")
    ok("отчет и страница видны", wait("text('.o-text').length > 100 && $('.w-page').srcdoc.includes('<!doctype html>')"))
    letter, sheet = js("$('.o-text').textContent"), js("$('.w-page').srcdoc")
    ok("в отчете нет сырых значений", not [m for m in LEAK if m in letter or m in sheet] and "<script" not in sheet and "http" not in re.sub(r'http-equiv|https?://client\.invalid|HTTPS?', "", sheet), [m for m in LEAK if m in letter or m in sheet])
    ok("предпросмотр без скриптов и доступа к окну", js("$('.w-page').getAttribute('sandbox') === '' && $('.w-page').contentDocument === null"))
    shot("web-report")
    shot("web-report-light", light=True)
    (home / "clipboard-broken").touch()
    click("#once-copy")
    ok("сбой буфера назван", wait("text('#toast').includes('Не скопировано')") and not board.exists(), js("text('#toast')"))
    (home / "clipboard-broken").unlink()
    click("#once-copy")
    ok("скопировано то, что на экране", copied(letter) and wait("text('#toast') === 'Отчет скопирован'"), js("text('#toast')"))

    # Новый ответ пришел между отрисовкой и нажатием: копируется, сохраняется и берется за образец показанное.
    network(mx=["5 mx2.post.invalid."], tls="expired")
    js("(window.realFetch = window.fetch, window.fetch = (u, o) => String(u) === '/api/view' ? new Promise(() => {}) : realFetch(u, o), 1)")
    seen = js("(async () => (await (await realFetch('/api/view')).json()).once.done.ended)()") if False else c.tool("js_eval", js="const v = await (await realFetch('/api/view')).json(); return v.once.done.ended")
    hidden = lambda expr: c.tool("js_eval", js=f"const v = await (await realFetch('/api/view')).json(); return ({expr})")
    click("#once-go")
    ok("новый итог есть, на экране прежний", wait(f"!v.once.busy && v.once.done.ended !== '{seen}' && !!v.once.diff", 20, hidden) and js("$('.o-text').textContent") == letter)
    board.unlink()
    click("#once-copy")
    ok("в буфере показанный текст", copied(letter), board.exists() and board.read_text())
    folder = home / "reports"
    folder.mkdir(exist_ok=True)
    (home / "save-to").write_text(str(folder))
    click("#once-save")
    wait("text('#toast').includes('Отчет сохранен')")
    files = sorted(folder.glob("*.html"))
    ok("сохранена показанная страница", len(files) == 1 and files[0].read_text() == sheet and files[0].name.startswith("client.invalid-"), [f.name for f in files])
    click("#once-save")
    end = time.time() + 5
    while len(list(folder.glob("*.html"))) < 2 and time.time() < end:
        time.sleep(.1)
    ok("готовый файл не заменен", len(list(folder.glob("*.html"))) == 2 and files[0].read_text() == sheet)
    c.tool("js_eval", js=f"const v = await (await realFetch('/api/view')).json(); await realFetch('/api/once', {{method: 'POST', body: new URLSearchParams({{do: 'base', name: 'client.invalid', seen: '{seen}', era: v.onceGate.era, turn: v.onceGate.turn + 1}})}}); return 1")
    ok("невиденный итог за образец не взят", hidden("!!v.once.diff && v.once.letter.includes('По сравнению')"))
    js("(window.fetch = realFetch, 1)")
    draw()
    ok("новый отчет показан со сравнением", wait("$('.o-text').textContent.includes('По сравнению')"), js("text('.o-text')"))
    new = js("$('.w-page').srcdoc")
    ok("и в нем нет сырых значений", not [m for m in LEAK if m in new or m in js("$('.o-text').textContent")])
    # Список очистили, пока на экране отчет: копируется он же, воскреснуть ему неоткуда.
    shown = js("$('.o-text').textContent")
    js("(window.fetch = (u, o) => String(u) === '/api/view' ? new Promise(() => {}) : realFetch(u, o), 1)")
    c.tool("js_eval", js="const v = await (await realFetch('/api/view')).json(); await realFetch('/api/once', {method: 'POST', body: new URLSearchParams({do: 'clear', era: v.onceGate.era, turn: v.onceGate.turn + 1})}); return 1")
    click("#once-copy")
    ok("после очистки скопировано видимое", copied(shown))
    js("(window.fetch = realFetch, 1)")
    draw()
    ok("после очистки отчета нет", wait("text('.o-body').includes('Отчета еще нет') && !$('#once-copy')") and view("!(v.recent?.length)"), js("text('.o-body')"))
    key("Escape")

    # A -> B -> A: у первого имени остается его образец. Уход во время проверки ее отменяет.
    network()
    check("client.invalid")
    first = view("v.once.done.ended")
    fill("other.invalid")
    ok("при другом имени прежний итог скрыт", wait("!$('.o-verdict') && text('header h1') === 'Проверить сайт'"), js("text('.once')"))
    check("other.invalid", "!v.once.diff")
    network(mx=["5 mx2.post.invalid."])
    check("client.invalid", f"v.once.diff?.since === '{first}'")
    ok("сравнение с первым итогом этого имени", wait("text('.o-diff').includes('mx2.post.invalid')"), js("text('.o-diff')"))
    shot("web-compare")
    shot("web-compare-light", light=True)
    size(1440, 900)
    ok("широкое окно: ничего не вылезает", fits())
    shot("web-compare-wide")
    size(980, 560)
    hold("client.invalid", "tls")
    click("#once-go")
    wait("text('.o-wait').includes('Ниже прежний итог')")
    key("Escape")
    hold("client.invalid", "tls", False)
    time.sleep(.6)
    ok("уход отменил проверку, прежний итог цел", view(f"!v.once && v.recent.length === 2 && !v.recent.some(b => b.busy) && v.recent[0].host === 'client.invalid' && v.recent[0].since === '{first}'"), str(view("v.recent")))
    part("recent")
    ok("недавние: вывод и сравнение", wait("document.querySelectorAll('.row.recent').length === 2 && text('[data-row=\"client.invalid\"]').includes('отличи')"), js("text('.scroll')"))
    click("[data-row='client.invalid']")
    ok("справа вывод и когда", wait("text('aside h1') === 'client.invalid' && text('aside').includes('Разовая проверка') && !!$('aside .main')"), js("text('aside')"))
    ok("ничего не вылезает", fits())
    shot("web-recent")
    shot("web-recent-light", light=True)
    quiet = asked()
    js("$('[data-row=\"client.invalid\"]').dispatchEvent(new MouseEvent('dblclick', {bubbles: true}))")
    ok("из недавних в карточку без сети", wait("text('header h1') === 'client.invalid' && !!$('.o-diff')") and asked() == quiet, js("text('.once')"))
    ok("чужой сайт не добавлен сам, добавить можно", js("text('header').includes('нет в списке') && !!$('header [data-site=add]')") and view("v.sites.length") == 2)
    click("header [data-site=add]")
    ok("имя для списка подставлено, записи еще нет", wait("$('#site-name')?.value === 'client.invalid' && text('.site-box .plus').includes('client.invalid')") and "client" not in config.read_text(), js("text('.site-box')"))
    click("[data-close]")
    key("Escape")
    ok("Esc вернул в недавние", wait("$('#web-recent').getAttribute('aria-selected') === 'true' && $('.row.on').dataset.row === 'client.invalid'"), js("text('#app')"))
    part("reports")
    click("[data-row='other.invalid']")
    click("aside .main")
    ok("из отчетов сразу к отчету", wait("$('#card-report').getAttribute('aria-selected') === 'true' && text('.o-text').includes('other.invalid')"), js("text('.once')"))
    key("Escape")
    click("aside [data-forget]")
    ok("одно имя забыто", wait("document.querySelectorAll('.row.recent').length === 1") and view("v.recent.length") == 1)
    click("[data-forget-all]")
    ok("перед очисткой вопрос", wait("text('.box').includes('Свои сайты и их история останутся')") and view("v.recent.length") == 1)
    click("[data-yes]")
    ok("все забыто, свои и избранное целы", wait("text('.empty').includes('Отчетов пока нет')") and view("!v.recent?.length && v.sites.length === 2 && v.stars.length === 1"))

    # Длинное имя, поиск, закрытое окно.
    part("own")
    check(long)
    ok("длинное имя не ломает карточку", fits() and js("$('.o-body').scrollWidth <= $('.o-body').clientWidth"), js("[$('.o-body').scrollWidth, $('.o-body').clientWidth]"))
    shot("web-long")
    network(named={"deaf": {"MX": "fail"}})
    check(long, "!!v.once.diff?.unsure")
    key("Escape")
    part("recent")
    click(f"[data-row='{long}']")
    ok("неполное сравнение не названо одинаковым", wait("text('.row.recent').includes('не все ясно') && text('aside').includes('Сравнить удалось не все')"), js("text('.scroll') + text('aside')"))
    shot("web-unsure")
    network(named={"days": 5, "mx": ["5 mx2.post.invalid."], "dmarc": ["v=DMARC1; p=none"], "body": "<title>Другой заголовок</title><meta name=robots content=noindex><h1>b</h1><h1>c</h1>"})
    click("aside .main")
    check(long, "v.once.diff?.changes?.length > 4")
    shot("web-long-compare")
    card("report")
    wait("$('.w-page')?.srcdoc.includes('По сравнению')")
    shot("web-long-report")
    (c.SHOTS / "web-report-long.html").write_text(js("$('.w-page').srcdoc"))
    network()
    for word in ("сайты", "веб", "отчеты"):
        c.ask(word)
        ok(f"поиск: {word}", wait("!!$('[data-hit=\"sites\"]')"), js("text('.hits')"))
        key("Escape")
    key("Escape")
    part("own")
    click("[data-row='blog.invalid']")
    config.write_text('sites = ["blog.invalid"]\n')
    ok("исчезнувший сайт ушел из избранного", wait("v.sites.length === 1 && !v.stars?.length", 10, view), str(view("v.stars")))
    click("[data-row='blog.invalid']")
    click("aside [data-star]")
    wait("v.stars?.join() === 'blog.invalid'", 10, view)
    config.write_text("sites = []\n")
    wait("!v.sites?.length", 10, view)
    config.write_text('sites = ["blog.invalid"]\n')
    ok("из пустого списка избранное тоже ушло", wait("v.sites?.length === 1", 10, view) and view("!v.stars?.length"), str(view("v.stars")))
    fill("other.invalid")
    hold("other.invalid", "ask-A")
    click("#once-go")
    wait("!!$('.o-wait')")
    c.tool("js_eval", js="await fetch('/api/do?what=close-sure', {method: 'POST'}); return 1")
    hold("other.invalid", "ask-A", False)
    ok("закрытое окно забыло все", wait("!v.once && !v.recent?.length && !v.stars?.length", 10, view) and wait("text('header h1') === 'Веб' && $('#once-name').value === ''"), js("text('#app')"))
    time.sleep(.5)
    ok("поздний ответ не воскрес", view("!v.once && !v.recent?.length"))
    # Окно закрыли, пока проверка ждала очереди за чужим медленным ответом: в новой жизни окна она не начнется.
    quiet = asked()
    fill("other.invalid")
    js("(window.freed = false, window.fetch = async (u, o) => { if (String(u) === '/api/once') while (!window.freed) await new Promise(r => setTimeout(r, 50)); return realFetch(u, o); }, 1)")
    js("($('#toast').textContent = '', document.querySelector('[data-row=\"blog.invalid\"]').click(), document.querySelector('aside [data-star]').click(), $('#once-go').click(), 1)")
    c.tool("js_eval", js="await realFetch('/api/do?what=close-sure', {method: 'POST'}); return 1")
    wait("text('header h1') === 'Веб' && $('#once-name').value === ''")
    draw()
    js("(window.freed = true, 1)")
    time.sleep(1)
    ok("старая проверка из очереди не ушла в сеть", asked() == quiet and view("!v.once && !v.recent?.length && !v.stars?.length") and js("text('#toast')") == "", [asked()[len(quiet):], js("text('#toast')")])
    js("(window.fetch = realFetch, 1)")
    check("other.invalid")
    key("Escape")
    saved_here = [p for p in home.rglob("*") if p.is_file() and p.parent != folder and p.name not in ("net.json", "net-log", "clipboard") and not p.name.startswith("net-hold")]
    ok("на диске следов разовых нет", not [p for p in saved_here if any(w in p.read_text(errors="ignore") for w in ("client.invalid", "other.invalid", "MARK-"))])
    (home / "save-to").unlink()
    board.unlink(missing_ok=True)
    config.write_text(before)
