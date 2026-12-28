"""Разовая проверка сайта на подставных DNS и HTTPS. Имена и адреса вымышлены."""
import json, time


def run(c, home):
    js, view, ok, wait, click, key = c.js, c.view, c.ok, c.wait, c.click, c.key
    config, net, log = home / ".config/tim/config.toml", home / "net.json", home / "net-log"
    token = "site-verification=" + "Zx9" * 120
    good = {"addrs": ["192.0.2.17", "2001:db8::17"], "zone": "client.invalid", "mx": ["10 mx1.post.invalid.", "20 mx2.post.invalid."], "ns": ["ns1.names.invalid.", "ns2.names.invalid."],
            "txt": ["v=spf1 include:post.invalid ~all", token]}

    def network(**change):
        net.write_text(json.dumps({"client.invalid": good | change, "other.invalid": {"addrs": ["192.0.2.30"], "status": 503, "zone": "other.invalid"}}))

    def shot(name, light=False):
        js("($('#toast').classList.remove('on'), 1)")
        c.shot(name, light=light)

    def size(width, height):
        c.tool("window_control", action="set_size", width=width, height=height)
        time.sleep(.3)

    def fill(value):
        js(f"(e => {{ e.focus(); e.value = {json.dumps(value)}; e.dispatchEvent(new Event('input', {{bubbles: true}})); return 1 }})($('#once-name'))")

    def enter(repeat="false"):
        js(f"($('#once-name').dispatchEvent(new KeyboardEvent('keydown', {{key: 'Enter', code: 'Enter', bubbles: true, cancelable: true, repeat: {repeat}}})), 1)")

    asked = lambda: log.read_text() if log.exists() else ""
    hold = lambda name, stage, on=True: (home / f"net-hold-{name}-{stage}").touch() if on else (home / f"net-hold-{name}-{stage}").unlink(missing_ok=True)
    done = lambda text="": wait(f"!v.once?.busy && !!v.once?.done && JSON.stringify(v.once.done.verdict).includes({json.dumps(text)})", 20, view)
    fits = lambda: js("document.documentElement.scrollWidth <= innerWidth && $('.o-body').scrollWidth <= $('.o-body').clientWidth && [...document.querySelectorAll('.once button')].every(b => b.getBoundingClientRect().right <= innerWidth)")

    tab = lambda name: click(f"[id='card-{name}']")
    both = lambda expr: c.tool("js_eval", js=f"const $ = (q) => document.querySelector(q), v = await (await fetch('/api/view')).json(); return ({expr})")
    before = config.read_text()
    size(980, 560)

    # Пустой список: строка проверки есть, сеть молчит.
    network(tls="expired")
    config.write_text("sites = []\n")
    js("window.tim.go('sites')")
    ok("строка проверки видна при пустом списке", wait("!!$('#once-name') && $('#once-go').disabled && !!$('.empty [data-site=add]')"), js("text('#app')"))
    ok("шапка раздела не вылезает", js("[...document.querySelectorAll('header > *')].every(b => b.getBoundingClientRect().right <= innerWidth) && text('header h1') === 'Веб' && text('header [data-site=add]') === 'Добавить'"))
    shot("once-entry")
    quiet = asked()
    for bad, why in (("192.0.2.1", "а не адрес"), ("router.local", "только в своей сети"), ("ftp://a.invalid", "не похоже"), ("https://me:pw@a.invalid", "вход и пароль")):
        fill(bad)
        ok(f"не принято: {bad}", wait(f"text('#once-about').toLowerCase().includes('{why}') && $('#once-go').disabled"), js("text('#once-about')"))
    fill("https://Client.invalid/cart?key=secret")
    ok("из ссылки взято имя, сказано что и куда уйдет", wait("text('#once-about').includes('взято имя client.invalid') && text('#once-about').includes('https://client.invalid/') && text('#once-about').includes('публичный DNS (Cloudflare или Google) и HTTPS') && !text('#once-about').includes('secret')"), js("text('#once-about')"))
    shot("once-target")
    enter("true")
    time.sleep(.4)
    ok("открытие, набор и удержанный Enter в сеть не ходят", asked() == quiet and view("!v.once"), asked()[len(quiet):])

    # Первая проверка: просроченный сертификат, один вопрос DNS без ответа.
    hold("client.invalid", "ask-MX")
    enter()
    ok("видно, чего ждем", wait("text('.o-wait').includes('осталось MX') && text('[data-part=site]').includes('2 адреса в DNS')"), js("text('.o-body')"))
    ok("фокус ушел из поля: второй Enter проверку не повторит", js("document.activeElement?.id") == "card-", js("document.activeElement?.outerHTML.slice(0, 80)"))
    shot("once-busy")
    hold("client.invalid", "ask-MX", False)
    ok("причина названа", done("просрочен") and wait("text('.o-verdict').includes('Сертификат сайта просрочен') && text('.o-verdict').includes('Выпустить сертификат заново')"), js("text('.o-body')"))
    ok("схема: сайт, почта, DNS", js("text('[data-part=mail]').includes('post.invalid') && text('[data-part=dns]').includes('names.invalid') && text('[data-part=mail]').includes('SPF есть')"), js("text('.o-map')"))
    ok("итог и плитки на первом экране", js("$('[data-tile=site]').getBoundingClientRect().bottom <= innerHeight && text('[data-tile=cert]').includes('не принят')"), js("text('.ov-board')"))
    ok("ссылка очищена до имени", js("$('#once-name').value") == "client.invalid")
    ok("назван адрес, с которым соединялись", js("text('[data-part=site] b') === '192.0.2.17' || text('[data-part=site] b') === '2001:db8::17'") and js("text('[data-part=site]').includes('всего в DNS 2 адреса')"), js("text('[data-part=site]')"))
    ok("ссылки схемы на месте", js("[...document.querySelectorAll('[data-aim]')].length === 3"))
    ok("ничего не вылезает", fits())
    shot("once-bad")
    shot("once-bad-light", light=True)
    for target, record in (("http", "http"), ("mail", "mx"), ("dns", "txt")):
        tab("")
        click(f"[data-aim={target}]")
        ok(f"схема ведет к вкладке {target}", wait(f"document.activeElement.id === 'card-{target}' && $('#card-{target}').getAttribute('aria-selected') === 'true' && !!$('[data-record={record}]')"))
    shot("once-records")
    ok("у записей DNS есть TTL", js("text('[data-record=a]').includes('TTL 60 с')"), js("text('.w-rows')"))
    ok("длинная TXT свернута честно, копируется целиком", js("text('[data-record=txt]').includes('Показать все, 378 знаков')"), js("text('[data-record=txt]')"))
    js("([...document.querySelectorAll('[data-record=txt] .copy')].find(b => b.title && b.parentElement.innerText.includes('site-verification')).click(), 1)")
    end = time.time() + 5
    while (not (home / "clipboard").exists() or (home / "clipboard").read_text() != token) and time.time() < end:
        time.sleep(.1)
    ok("в буфере вся запись", (home / "clipboard").exists() and (home / "clipboard").read_text() == token)
    ok("отсутствие CAA не названо бедой", js("!$('[data-record=caa] .warn') && text('[data-record=caa]').includes('у этого имени нет CAA')"), js("text('[data-record=caa]')"))
    tab("ssl")
    ok("SSL: срок, издатель и что делать", wait("text('[data-record=till]').includes('срок вышел') && !!$('[data-record=issuer]') && text('.o-body').includes('Выпустить сертификат заново')"), js("text('.o-body')"))
    tab("")

    # Повтор после правки: прежний итог на экране, пока идет новый; остановка его не портит.
    network(mx=["5 mx1.post.invalid.", "20 mx2.post.invalid."], deaf={"NS": "fail"})
    hold("client.invalid", "tls")
    js("($('#once-name').focus(), 1)")
    js("($('.o-body').scrollTop = 9999, 1)")
    ok("отчет прокручен", js("$('.o-body').scrollTop") > 0)
    enter()
    ok("идет повтор, прежний итог на месте", wait("text('.o-wait').includes('Ниже прежний итог') && text('.o-verdict').includes('просрочен') && text('#once-go').includes('Остановить')"), js("text('.once')"))
    click("#once-go")
    ok("остановка вернула прежний итог", wait("text('.o-body').includes('Повторная проверка остановлена') && !$('.o-diff') && text('.o-verdict').includes('просрочен')"), js("text('.o-body')"))
    hold("client.invalid", "tls", False)
    time.sleep(.5)
    ok("поздний ответ ничего не поменял", view("!v.once.busy && !v.once.diff && v.once.done.verdict.text.includes('просрочен')"))
    js("($('.o-body').scrollTop = 9999, 1)")
    click("#once-go")
    ok("после повтора из глубины видно сравнение", wait("$('.o-body').scrollTop === 0 && $('.o-diff')?.getBoundingClientRect().top < innerHeight * .6"), js("$('.o-body').scrollTop"))
    ok("сравнение: было и стало", done("отвечает") and wait("text('.o-diff').includes('просрочен') && text('.o-diff').includes('Главный адрес отвечает') && text('.o-diff').includes('приоритет 5')"), js("text('.o-body')"))
    ok("молчание DNS не названо отличием", js("text('.o-diff').includes('NS: ответа не было сейчас') && ![...document.querySelectorAll('.o-change > b')].some(b => b.innerText === 'NS')"), js("text('.o-diff')"))
    tab("report")
    ok("текст клиенту без технических значений", wait("!!$('.o-text')") and js("(t => t.includes('- было: Сертификат') && !t.includes('стало:') && t.split('Главный адрес сайта ответил').length === 2 && !/192\\.0|2001:|MX|post|200|Zx9/.test(t.replace('2026', '')))(text('.o-text'))"), js("text('.o-text')"))
    shot("once-diff")
    tab("report")
    wait("!!$('.o-text')")
    shot("once-letter")
    letter = js("$('.o-text').textContent")
    click("#once-copy")
    end = time.time() + 5
    while (home / "clipboard").read_text() != letter and time.time() < end:
        time.sleep(.1)
    ok("скопировано ровно то, что видно", (home / "clipboard").read_text() == letter)
    size(1440, 900)
    tab("")
    shot("once-wide")
    shot("once-wide-light", light=True)
    ok("в широком ничего не вылезает", fits())
    size(980, 560)
    shot("once-diff-light", light=True)
    click(".o-diff button")
    ok("текущий взят за образец", wait("!$('.o-diff') && !v.once.diff && !v.once.letter.includes('По сравнению')", 10, both))

    # Другое имя: прежний отчет скрыт сразу, а после проверки не подмешан.
    fill("other.invalid")
    ok("чужой отчет скрыт с текстом и копированием", wait("!$('.o-verdict') && !$('.o-map') && text('#once-go') === 'Проверить'"), js("text('.once')"))
    hold("other.invalid", "ask-TXT")
    enter()
    wait("text('.o-wait').includes('осталось TXT')")
    fresh = asked()
    key("Escape")
    ok("Esc вернул в список и остановил", wait("text('header h1') === 'Веб'") and wait("!v.once && !v.recent?.some(b => b.host === 'other.invalid')", 5, view))
    hold("other.invalid", "ask-TXT", False)
    time.sleep(.5)
    ok("после ухода ни ответа, ни запроса к сайту", view("!v.once && !v.recent?.some(b => b.host === 'other.invalid')") and "tcp other.invalid" not in asked()[len(fresh):] and js("text('header h1')") == "Веб")

    # Из карточки: имя подставлено, проверка не начата, выбор и фильтр списка целы.
    config.write_text('sites = ["aaa.invalid", "client.invalid"]\n')
    wait("!!$('[data-row=\"client.invalid\"]')", 10)
    whole = "(e => e.clientWidth > 0 && e.scrollWidth <= e.clientWidth && e.innerText.startsWith('ОК '))($('header > span.grow')) && [...document.querySelectorAll('header > *')].every(b => b.getBoundingClientRect().right <= $('main').getBoundingClientRect().right)"
    for width in (980, 1060, 1210, 1440):
        size(width, 560)
        js("window.tim.go('sites')")
        ok(f"шапка со списком цела: {width}", js(whole), js("$('header').innerText"))
        ok(f"строка проверки не вылезает: {width}", js("[...document.querySelectorAll('.o-line > *, #once-about')].every(b => b.getBoundingClientRect().right <= $('main').getBoundingClientRect().right)"))
        shot(f"once-head-{width}")
        js("(window.tim.go('now'), window.tim.open('sites'), 1)")
        ok(f"и со ссылкой назад: {width}", js("!!$('header .back')") and js(whole), js("$('header').innerText"))
        shot(f"once-back-{width}")
    size(980, 560)
    click("[data-row='client.invalid']")
    js("(e => { e.value = 'client'; e.dispatchEvent(new Event('input', {bubbles: true})); return 1 })($('#filter'))")
    fresh = asked()
    click("aside [data-go=once]")
    ok("имя подставлено, сеть молчит", wait("$('#once-name')?.value === 'client.invalid' && !$('#once-go').disabled && !!$('.w-own')") and asked() == fresh, js("text('.once')"))
    fill("https://client.invalid/reset?token=abc")
    key("Escape")
    ok("назад с тем же выбором и фильтром", wait("text('aside h1') === 'client.invalid' && $('#filter').value === 'client'"), js("text('#app')"))
    js("(e => { e.value = ''; e.dispatchEvent(new Event('input', {bubbles: true})); return 1 })($('#filter'))")
    ok("ссылка в черновике не осталась", js("$('#once-name').value") == "", js("$('#once-name')?.value"))

    # Cmd+K: имя открывает экран, а не проверку.
    key("KeyK", meta=True)
    js("($('#query').value = 'other.invalid', $('#query').dispatchEvent(new Event('input', {bubbles: true})), 1)")
    ok("в поиске есть разовая проверка и прежние разборы", wait("text('.hits').includes('Разовая проверка other.invalid') && text('.hits').includes('domain other.invalid')"), js("text('.hits')"))
    shot("once-find")
    fresh = asked()
    ok("само по себе ничего не выбрано", js("!$('.hits .on')"))
    js("document.querySelector('[data-hit=\"once other.invalid\"]').click()")
    ok("пункт поиска только вписал имя", wait("$('#once-name')?.value === 'other.invalid' && !$('#once-go').disabled") and asked() == fresh and view("!v.once?.busy"), js("text('.once')"))
    click("#once-go")
    ok("ошибка сервера названа фактом", done("Сервер ответил ошибкой 503") and view("v.once.letter.includes('сервер ответил ошибкой вместо страницы')") and js("!$('.o-diff')"), js("text('.o-body')"))
    js("window.tim.wipe()")
    ok("на диске следов нет", not any("other.invalid" in p.read_text(errors="ignore") for p in home.rglob("*") if p.is_file() and p.name not in ("net.json", "net-log", "clipboard") and not p.name.startswith("net-hold")), "")
    ok("список не тронут", config.read_text() == 'sites = ["aaa.invalid", "client.invalid"]\n')
    (home / "clipboard").unlink()
    config.write_text(before)
