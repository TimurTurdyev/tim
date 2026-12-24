"""Обзор карточки сайта: плитки, что исправить, схема, серверы, записи и история. Ответы подставные, имена и адреса вымышлены."""
import json, time


def run(c, home):
    js, view, ok, wait, click = c.js, c.view, c.ok, c.wait, c.click
    config, answers, net = home / ".config/tim/config.toml", home / "answers", home / "net.json"
    answers.mkdir(exist_ok=True)
    before = config.read_text()
    evil = "<img src=x onerror=\"document.title='взлом'\">"
    domain, guard, sharp = "domain client.invalid", "audit www.client.invalid --gentle", "audit www.client.invalid"

    def reply(line, overview=None, fail="", hold=False):
        (answers / f"{line}.json").write_text(json.dumps({"fail": fail, "report": {"title": line, "verdict": {"level": "ok", "text": "готово"}, "blocks": [{"note": "подставной"}]}, "overview": overview}))
        flag = answers / f"{line}.hold"
        flag.touch() if hold else flag.unlink(missing_ok=True)

    def about(names=3):
        """Домен: один свой сервер, почта рядом, DNS у двух хозяев."""
        hosts = [{"name": f"host{i}.client.invalid" if i else "client.invalid", "ips": ["192.0.2.17"], "status": 200, "source": ["dns"]} for i in range(names)]
        addrs = [{"ip": "192.0.2.17", "ptr": "box.client.invalid", "as": {"asn": "64500"}, "country": "NL", "hosts": [h["name"] for h in hosts], "own": True},
                 {"ip": "198.51.100.5", "as": {"asn": "64501"}, "country": "DE", "mx": ["mx1.post.invalid"]}, {"ip": "203.0.113.53", "as": {"asn": "64502"}, "country": "US", "ns": ["ns1.names.invalid"]}]
        seen = {"192.0.2.17": {"ports": [22, 443, 3306], "answers": ["nginx"]}, "198.51.100.5": {"ports": [25], "answers": []}, "203.0.113.53": {"ports": [53], "answers": ["PowerDNS"]}}
        servers = [{"ip": "192.0.2.17", "ptr": "box.client.invalid", "role": "сайт", "owner": evil, "asn": "64500", "prefix": "192.0.2.0/24", "country": "NL", "city": "Amsterdam", "hosts": names, "ports": [22, 443, 3306], "runs": ["nginx 1.20"], "cve": 2, "level": "bad", "note": "MySQL виден всем"},
                   {"ip": "198.51.100.5", "role": "почта", "owner": "Post Host", "asn": "64501", "country": "DE", "ports": [25], "level": "skip"},
                   {"ip": "203.0.113.53", "role": "DNS", "owner": "Names Host", "asn": "64502", "country": "US", "blank": "сканеры не видели", "level": "skip"}]
        tile = lambda id, level, value, note="": {"id": id, "title": id, "level": level, "value": value, "note": note}
        return {"tiles": [tile("domain", "warn", "до 10.01.2027", "осталось 16 дней"), tile("mail", "ok", "настроена верно", "mx1.post.invalid"), tile("dns", "ok", "2 сервера в 2 сетях", "CAA нет, DNSSEC нет"),
                          tile("ports", "bad", "открыто лишнее", "MySQL виден всем"), tile("lists", "ok", "чисто"), tile("tech", "info", "nginx"), tile("names", "info", f"{names} имен", "3 адреса, 3 сети")],
                "fixes": [{"area": "порты", "level": "bad", "subject": "192.0.2.17", "text": "MySQL на 192.0.2.17 виден всем", "why": "базу подбирают", "fix": "закрыть порт 3306"}] + [{"area": "dns", "level": "warn", "text": f"мелочь {i}", "fix": "поправить"} for i in range(8)],
                "servers": servers, "owns": ["почта", "порты"], "marks": [{"name": "CAA", "state": "none", "about": "кому можно"}, {"name": "SPF", "state": "ok", "about": "кто шлет"}, {"name": "BIMI", "state": "fail", "about": "логотип"}], "since": "2026-10-01T10:00:00Z", "notes": ["порты - по данным Shodan"],
                "events": [{"after": "2026-11-01T10:00:00Z", "at": "2026-11-20T10:00:00Z", "what": "адрес сайта", "was": ["192.0.2.99"], "now": ["192.0.2.17"]}],
                "moved": [{"ip": "192.0.2.98", "names": ["old.client.invalid"], "owner": "Old Host", "country": "FI"}],
                "scheme": {"domain": "client.invalid", "hosts": hosts, "addrs": addrs, "seen": seen, "mx": [{"name": "mx1.post.invalid", "pref": 10, "ips": ["198.51.100.5"]}], "ns": [{"name": "ns1.names.invalid", "ips": ["203.0.113.53"]}],
                           "networks": [{"asn": "64500", "owner": evil, "countries": ["NL"]}, {"asn": "64501", "owner": "Post Host", "countries": ["DE"]}, {"asn": "64502", "owner": "Names Host", "countries": ["US"]}], "countries": []}}

    def size(width, height):
        c.tool("window_control", action="set_size", width=width, height=height)
        time.sleep(.3)

    def shot(name, light=False):
        js("($('#toast').classList.remove('on'), 1)")
        c.shot(name, light=light)

    def fill(value):
        js(f"(e => {{ e.focus(); e.value = {json.dumps(value)}; e.dispatchEvent(new Event('input', {{bubbles: true}})); return 1 }})($('#once-name'))")

    ran = lambda line: view(f"v.runs?.filter(r => r.line === {json.dumps(line)}).length ?? 0")
    state = lambda line, more: wait(f"(r => !!r && {more})(v.runs?.find(r => r.line === {json.dumps(line)}))", 20, view)
    tile = lambda name: js(f"text('[data-tile={name}]')")
    fits = lambda: js("document.documentElement.scrollWidth <= innerWidth && $('.o-body').scrollWidth <= $('.o-body').clientWidth && [...document.querySelectorAll('.once button')].every(b => b.getBoundingClientRect().right <= innerWidth + 1 && b.scrollWidth <= b.clientWidth + 1)")
    secure = {"tiles": [{"id": "guard", "title": "Безопасность", "level": "warn", "value": "1 замечание", "note": "нет HSTS"}],
              "fixes": [{"area": "заголовки", "level": "warn", "text": "нет HSTS", "fix": "добавить заголовок"}, {"area": "порты", "level": "bad", "text": "порт 3306 открыт"}, {"area": "движок", "level": "info", "text": "Laravel"}]}

    config.write_text("sites = []\n")
    net.write_text(json.dumps({"www.client.invalid": {"addrs": ["192.0.2.17"], "zone": "client.invalid", "days": 80, "mx": ["10 mx1.post.invalid."], "ns": ["ns1.names.invalid."], "txt": ["v=spf1 include:post.invalid ~all"]}}))
    size(980, 560)
    reply(domain, about(), hold=True)
    reply(guard, secure)
    reply(sharp, secure)
    js("window.tim.go('sites')")
    wait("!!$('#once-name')")
    count = view("v.runs?.length ?? 0")
    fill("www.client.invalid")
    ok("кнопка говорит, кто узнает имя", wait("!$('#once-all').disabled && text('#once-about').includes('его имя узнают crt.sh')"), js("text('#once-about')"))
    click("#once-go")
    ok("обычная проверка чужого не тянет", wait("!v.once?.busy && !!v.once?.done", 20, view) and view("v.runs?.length ?? 0") == count and wait("text('[data-tile=site]').includes('отвечает, 200')"), js("text('.o-body')"))
    ok("чего нет, так и сказано", "не собрано" in tile("ports") and "не собрано" in tile("guard") and js("text('.ov-rest').includes('домен целиком и безопасность')"), js("text('.o-body')"))
    ok("почта и DNS известны и без разбора", "post.invalid" in tile("mail") and "names.invalid" in tile("dns"), tile("mail"))
    ok("ничего не вылезает", fits())
    shot("overview-quick")

    # Остальное: безопасность готова раньше домена, чужой сайт спрашивают осторожно.
    click("#once-rest")
    ok("чужой сайт спрашивают осторожно", state(guard, "!r.busy") and ran(sharp) == 0 and ran(domain) == 1)
    ok("готовое видно, пока остальное идет", wait("text('[data-tile=guard]').includes('1 замечание') && text('[data-tile=ports]').includes('собираю') && text('.o-body').includes('Собираю: домен целиком, ')"), js("text('.o-body')"))
    shot("overview-busy")
    click("#once-halt")
    ok("остановлено, и это сказано", state(domain, "!r.busy") and wait("text('.ov-rest').includes('Не собрано: домен целиком. Остановлено') && text('[data-tile=ports]').includes('не вышло')"), js("text('.o-body')"))
    reply(domain, about())
    click("#once-rest")
    ok("повтор только недостающего", state(domain, "!r.busy && r.at > 0") and ran(guard) == 1)
    ok("плитки собраны", wait("!document.querySelector('.ov-tile.none') && !$('.ov-rest') && document.querySelectorAll('.ov-tile').length === 12 && text('[data-tile=ports]').includes('открыто лишнее')"), js("text('.ov-board')"))
    ok("разбор знает о почте больше", "настроена верно" in tile("mail"), tile("mail"))
    ok("исправить: тяжелое сверху, повторов и просто фактов нет", js("text('#ov-fixes .finding').includes('MySQL на 192.0.2.17') && !text('#ov-fixes').includes('Порт 3306 открыт') && !text('#ov-fixes').includes('Laravel') && document.querySelectorAll('#ov-fixes .finding').length === 6"), js("text('#ov-fixes')"))
    click("[data-unfold=fixes]")
    ok("все замечания по кнопке", wait("document.querySelectorAll('#ov-fixes .finding').length === 10 && text('#ov-fixes').includes('Нет HSTS')"), js("text('#ov-fixes')"))
    click("[data-unfold=fixes]")
    ok("схема нарисована по ширине", wait("document.querySelectorAll('.ov-map .node').length > 8 && Math.abs($('.ov-map svg').getBoundingClientRect().width - $('.ov-map').clientWidth) < 8"), js("$('.ov-map').innerHTML.slice(0, 300)"))
    ok("маленькая схема уступила место", js("!$('.o-map')"))
    ok("серверы: чужие почта и DNS тоже", js("document.querySelectorAll('[data-server]').length === 3 && text('[data-server=\"192.0.2.17\"]').includes('3306') && text('[data-server=\"203.0.113.53\"]').includes('сканеры не видели')"), js("text('.ov-servers')"))
    ok("настройки: есть, нет и не узнали - разное", js("text('[data-mark=CAA]').includes('CAA нет') && text('[data-mark=SPF]').includes('SPF есть') && text('[data-mark=BIMI]').includes('не узнали')"), js("text('.ov-marks')"))
    ok("внешнее - только текст", js("!$('.o-body img') && document.title === 'tim' && text('.ov-servers').includes('onerror')"))
    ok("история: перемена и старый адрес", js("text('.o-body').includes('192.0.2.99 -> 192.0.2.17') && text('.o-body').includes('192.0.2.98')"), js("text('.o-body')"))
    ok("ничего не вылезает со всем собранным", fits(), js("[$('.o-body').scrollWidth, $('.o-body').clientWidth]"))
    shot("overview-top")
    js("($('.ov-map').scrollIntoView({block: 'center'}), 1)")
    js("($('.ov-map .node.name').dispatchEvent(new MouseEvent('mouseenter')), 1)")
    ok("цепочка узла подсвечена", js("$('.ov-map svg').classList.contains('dim') && document.querySelectorAll('.ov-map .node.on').length >= 3"))
    shot("overview-map")
    js("($('.ov-map .node.name').dispatchEvent(new MouseEvent('mouseleave')), 1)")
    size(1280, 900)
    ok("схема растянулась за окном", wait("Math.abs($('.ov-map svg').getBoundingClientRect().width - $('.ov-map').clientWidth) < 8 && $('.ov-map').clientWidth > 900"), js("[$('.ov-map svg').getBoundingClientRect().width, $('.ov-map').clientWidth]"))
    js("($('.o-body').scrollTop = 0, 1)")
    shot("overview-wide")
    shot("overview-wide-light", light=True)
    size(980, 560)

    # Плитка ведет туда, где подробности; назад возвращает обзор.
    click("[data-tile=cert]")
    ok("плитка ведет на вкладку", wait("$('#card-ssl').getAttribute('aria-selected') === 'true' && document.activeElement.id === 'card-ssl'"))
    click("[id='card-']")
    click("[data-tile=guard]")
    ok("безопасность открывает разбор", wait(f"text('#app').includes('подставной') && !$('.ov-board')"), js("text('#app')"))
    js("window.tim.go('once', 'www.client.invalid')")
    ok("собранное ждет на карточке", wait("text('[data-tile=ports]').includes('открыто лишнее') && document.querySelectorAll('.ov-map .node').length > 8"), js("text('.o-body')"))

    # Одной кнопкой: свой сайт спрашивают полностью, выбранный вид разбора соблюдается.
    config.write_text('sites = ["www.client.invalid"]\n')
    wait("v.once?.scans === true", 15, view)
    own = "domain client.invalid --own"
    reply(own, about(60))
    click("#card-domain")
    click("[name=domain-mode][value=own]")
    click("[id='card-']")
    was = view(f"v.runs.find(r => r.line === {json.dumps(domain)}).started")
    click("#once-all")
    ok("три проверки одной кнопкой", state(sharp, "!r.busy && r.at > 0") and state(own, "!r.busy && r.at > 0") and wait("!v.once.busy && !!v.once.done", 20, view))
    ok("выбрали только свои силы - наружу не пошло", view(f"v.runs.find(r => r.line === {json.dumps(domain)}).started") == was)
    ok("много имен свернуты и раскрываются", wait("text('.ov-map').includes('60 имен')"), js("text('.ov-map')"))
    js("($('.ov-map .node.more').dispatchEvent(new MouseEvent('click', {bubbles: true})), 1)")
    ok("раскрыты", js("text('.ov-map').includes('host59')") and js("(box => [...document.querySelectorAll('.ov-map .node')].every(n => n.getBoundingClientRect().bottom <= box.bottom))($('.ov-map svg').getBoundingClientRect())"), js("$('.ov-map svg').style.height"))

    # Сайт убрали из своих: остановленную полную проверку повторяют уже осторожно.
    started = lambda line: view(f"v.runs?.find(r => r.line === {json.dumps(line)})?.started ?? ''")
    reply(sharp, secure, hold=True)
    click("#once-all")
    ok("свой сайт снова спрашивают полностью", state(sharp, "r.busy") and state(own, "!r.busy") and wait("!v.once.busy", 20, view))
    click("#once-halt")
    state(sharp, "!r.busy")
    config.write_text("sites = []\n")
    ok("сайт больше не свой", wait("v.once?.audit.endsWith(' --gentle')", 15, view), view("v.once?.audit"))
    full, soft = started(sharp), started(guard)
    click("#once-rest")
    ok("чужой сайт повторяют осторожно", wait(f"v.runs.find(r => r.line === {json.dumps(guard)})?.started !== {json.dumps(soft)}", 15, view) and started(sharp) == full, [started(sharp), full])
    js("window.tim.wipe()")
    config.write_text(before)
    net.unlink()
