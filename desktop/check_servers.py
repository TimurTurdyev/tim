"""Наблюдение за сервером в окне: явный старт, обрыв, возврат, остановка при уходе и закрытии. ssh подставной."""
import json
import os
import pathlib
import tempfile
import time

CONFIG = """Include config.d/*
Host shop
    HostName shop.invalid
    User deploy
    Port 2222
Host mail
    HostName mail.invalid
    User deploy
Host mail-root
    HostName mail.invalid
    User root
Host backup-with-a-very-long-name-in-amsterdam
    HostName backup.invalid
    User backup
"""
# <имя>.hold держит ответ, .say - что ответить, .err - отказ с кодом 255. Полный отчет спрашивает иначе и пишется в full.
SSH = r"""#!/bin/bash
d="$HOME/pulse"; all="$*"; alias=""
while [ $# -gt 0 ]; do case "$1" in --) shift; alias="$1"; break;; -F|-l|-p|-o|-S|-O) shift 2;; -*) shift;; *) alias="$1"; break;; esac; done
get() { awk -v h="$alias" -v k="$1" '$1=="Host"{on=($2==h)} on&&$1==k{print $2;exit}' "$HOME/.ssh/config"; }
case "$all" in *-G*) p=$(get Port); printf 'hostname %s\nport %s\nuser %s\n' "$(get HostName)" "${p:-22}" "$(get User)"; exit;; esac
in=$(cat)
case "$in" in *@@cores*) ;; *) echo "$alias" >> "$d/full"; cat "$HOME/server.txt"; exit;; esac
echo "$alias $$" >> "$d/asked"
n=$(grep -c "^$alias " "$d/asked")
while [ -e "$d/$alias.hold" ]; do sleep .05; done
[ -e "$d/$alias.err" ] && { cat "$d/$alias.err" >&2; exit 255; }
[ -e "$d/$alias.say" ] && { cat "$d/$alias.say"; exit; }
awk -v n="$n" 'BEGIN{l=0.62+0.9*sin(n/2)*sin(n/2); m=4300+n*37%400; printf "@@load\n%.2f 0.80 0.71 2/310 991\n@@cores\n4\n@@mem\nMemTotal: 8000000 kB\nMemAvailable: %d kB\n@@df\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 82000000 %d 20000000 %d%% /\n@@end\n",l,m*1000,58000000+n*90000,71+n/9}'
"""
REFUSED = "ssh: connect to host shop.invalid port 2222: Connection refused\n"
PARTIAL = "@@load\nNaN\n@@cores\n4\n@@mem\n@@df\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 100000000 96000000 4000000 96% /\n@@end\n"
GO = "#pulse-go"


def run(c, home):
    d, conf, state = home / "pulse", home / ".ssh/config", home / ".local/state/tim"
    d.mkdir()
    (home / "bin/ssh").write_text(SSH)
    tmp = pathlib.Path(os.environ.get("TMPDIR") or tempfile.gettempdir())
    before_tmp = set(tmp.glob("tim-ssh-*"))
    pace = home / "every-ms"
    pace.write_text("700")

    def write(name, text=""):
        path = d / name
        path.with_suffix(".new").write_text(text)
        path.with_suffix(".new").rename(path)

    def drop(*names):
        for n in names:
            (d / n).unlink(missing_ok=True)

    def asked():
        p = d / "asked"
        return p.read_text().splitlines() if p.exists() else []

    def alive():
        out = []
        for line in asked():
            try:
                os.kill(int(line.split()[1]), 0)
                out.append(line)
            except ProcessLookupError:
                pass
        return out

    def until(good, seconds=8):
        end = time.time() + seconds
        while time.time() < end:
            if good():
                return True
            time.sleep(.05)
        return False

    def quiet(seconds=1.6):
        """Больше ни одного захода, хотя ждали дольше двух промежутков."""
        n = len(asked())
        time.sleep(seconds)
        return len(asked()) == n and not alive()

    def live():
        return c.js("text('#live')")

    def says(*words, seconds=8):
        return c.wait(" && ".join(f"text('#live').includes({json.dumps(w)})" for w in words), seconds)

    def send(what, *args):
        c.js(f"(fetch('/api/do?' + new URLSearchParams([['what', {json.dumps(what)}], ...{json.dumps([str(a) for a in args])}.map((a) => ['arg', a])]), {{method: 'POST'}}), 1)")

    def press(code, chars):
        send("press", f"{code}|{chars}||")

    def gate():
        return c.view("[v.pulseGate.era, v.pulseGate.turn]")

    def saved():
        return {str(p): p.read_bytes() for r in (state / "servers", state / "ssh-off", home / ".ssh") for p in r.rglob("*") if p.is_file()}

    c.key("Digit4", meta=True)
    conf.write_text(CONFIG)
    c.ok("серверы из нового списка", c.wait("v.servers.map(s => s.name).includes('shop') && !v.servers.some(s => s.name === 'alpha')", 10, c.view))
    c.click("[data-act=servers], footer [data-refresh]")
    c.ok("полная проверка прошла", c.wait("v.servers.length === 3 && v.servers.every(s => s.at && !s.busy)", 20, c.view), str(c.view("v.servers")))
    full, at = (d / "full").read_text(), c.view("v.servers.find(s => s.name === 'shop').at")

    c.click("[data-row=mail-root]")
    c.click("[data-row=shop]")
    c.ok("до старта видно, куда и как часто", says("Следить", "30 с", "1 мин", "5 мин", "deploy@shop.invalid:2222"), live())
    c.click(".live .pick button:nth-child(2)")
    c.ok("интервал выбран", c.wait("$('.live .pick [aria-pressed=true]').innerText === '1 мин'"))
    c.click(".live .pick button:nth-child(1)")
    c.ok("просмотр ничего не запускает", quiet(1) and c.view("v.pulse === undefined") is True)
    c.shot("servers-1-before")

    was = saved()
    write("shop.hold")
    c.js("($('#pulse-go').focus(), 1)")
    c.click(GO)
    c.ok("ждем первого ответа", says("Первого ответа еще нет", "жду ответа", "Остановить", "Слежу раз в 30 с") and until(lambda: len(asked()) == 1), live())
    c.ok("фокус остался на кнопке", c.js("document.activeElement?.id") == "pulse-go")
    c.ok("удержание клавиши не включает и не выключает", c.js("(() => { const e = new KeyboardEvent('keydown', {code: 'Enter', key: 'Enter', repeat: true, bubbles: true, cancelable: true}); $('#pulse-go').dispatchEvent(e); return e.defaultPrevented; })()") is True and c.view("v.pulse.on") is True)
    c.shot("servers-2-first")
    # Дальше настоящая клавиша: кнопка под фокусом обязана быть той же и после старта, и после остановки.
    press(49, " ")
    c.ok("остановка до первого ответа, ssh не остался", says("Ни одного ответа не дождались", "Следить снова") and until(lambda: not alive()) and quiet(1), live())
    drop("shop.hold")
    c.ok("фокус на кнопке и после остановки", c.js("document.activeElement?.id") == "pulse-go")
    press(49, " ")
    c.ok("показатели пришли", says("SSH отвечает", "Последний ответ", "за минуту, ядер 4", "GB из"), live())
    c.ok("набралась динамика", c.wait("v.pulse.count >= 8", 20, c.view))

    # Живая карточка не трогает того, кто на ней стоит.
    c.tool("window_control", action="set_size", width=980, height=560)
    c.js("(window.rowNode = $('[data-row=shop]'), window.goNode = $('#pulse-go'), $('aside').scrollTop = 90, $('#filter').focus(), $('#filter').value = 'o', $('#filter').dispatchEvent(new Event('input', {bubbles: true})), 1)")
    n = c.view("v.pulse.count")
    c.wait(f"v.pulse.count > {n + 2}", 10, c.view)
    c.ok("строка, кнопка, прокрутка, фильтр и фокус на месте", c.js("window.rowNode === $('[data-row=shop]') && window.goNode === $('#pulse-go') && $('aside').scrollTop === 90 && document.activeElement.id === 'filter' && $('#filter').value === 'o' && $('.row.on').dataset.row === 'shop'") is True, c.js("[$('aside').scrollTop, document.activeElement.id]"))
    c.js("($('aside').scrollTop = 0, $('#filter').value = '', $('#filter').dispatchEvent(new Event('input', {bubbles: true})), $('#filter').blur(), 1)")
    c.ok("полная проверка не освежилась", c.view("v.servers.find(s => s.name === 'shop').at") == at and (d / "full").read_text() == full and saved() == was)
    c.ok("доли в списке названы полной проверкой, у строки знак наблюдения", c.js("text('.cols').includes('полная проверка') && text('footer').includes('полная проверка') && !!$('.row.on .watched svg') && document.querySelectorAll('.watched svg').length === 1") is True, c.js("text('footer')"))
    c.ok("вбок ничего не торчит", c.js("document.documentElement.scrollWidth <= innerWidth && $('aside').scrollWidth <= $('aside').clientWidth") is True)
    c.shot("servers-3-up")
    c.shot("servers-3-up-light", light=True)
    c.js("(() => { const p = $('.plot'), b = p.getBoundingClientRect(); p.dispatchEvent(new PointerEvent('pointermove', {bubbles: true, clientX: b.left + b.width / 2, clientY: b.top + 5})); return 1; })()")
    c.ok("под указателем время и значение", c.wait("/\\d\\d:\\d\\d:\\d\\d: \\d/.test(text('.legend')) && !!$('.aim')"), c.js("text('.legend')"))
    c.js("($('.plot').dispatchEvent(new PointerEvent('pointerout', {bubbles: true, relatedTarget: document.body})), $('.plot').dispatchEvent(new PointerEvent('pointerleave')), 1)")

    write("shop.err", REFUSED)
    c.ok("обрыв назван, сервер не объявлен упавшим", says("SSH не отвечает", "порт SSH не принимает соединения", "Сам сервер при этом может работать", "Прежние данные, не сейчас", "Последнее известное"), live())
    c.wait("v.pulse.beats.filter(b => !b.linked).length >= 3", 10, c.view)
    c.ok("на графике разрыв, а не ноль", c.js("document.querySelectorAll('.gauge:first-of-type .gap').length >= 3 || document.querySelectorAll('.plot .gap').length >= 9") is True and c.view("v.pulse.gauges.every(g => g.values[0] === null)") is True)
    c.shot("servers-4-lost")
    c.shot("servers-4-lost-light", light=True)
    pace.write_text("2500")
    drop("shop.err")
    c.ok("связь вернулась", says("SSH снова отвечает", "Связи не было", "Последний ответ"), live())
    c.shot("servers-5-back")
    c.shot("servers-5-back-light", light=True)
    pace.write_text("700")
    c.ok("дальше просто отвечает", says("Последний перерыв связи"), live())
    c.ok("после перерыва новый отрезок линии", c.js("$('.plot svg').childElementCount") == 2, c.js("$('.plot svg').outerHTML"))
    write("shop.say", PARTIAL)
    c.ok("часть показателей названа частью", says("Получена часть показателей", "96%", "места осталось мало", "Последнее известное"), live())
    c.shot("servers-6-partial")
    drop("shop.say")
    c.wait("v.pulse.fresh && v.pulse.gauges.every(g => g.at === v.pulse.beats[0].at)", 8, c.view)
    c.click(GO)
    c.ok("после остановки результат на экране", says("Остановлено", "SSH отвечал", "Последние данные", "Следить снова", "Замеры сеанса") and quiet(), live())
    c.ok("кнопка не обрезана", c.js("$('#pulse-go').scrollWidth <= $('#pulse-go').clientWidth") is True)
    c.shot("servers-7-stopped")
    c.tool("window_control", action="set_size", width=1440, height=900)

    # Уход с карточки.
    c.click(GO)
    c.wait("v.pulse.on && v.pulse.count > 0", 8, c.view)
    c.js("($('#filter').value = 'mail', $('#filter').dispatchEvent(new Event('input', {bubbles: true})), 1)")
    c.ok("фильтр убрал выбранный: опрос кончился сразу", says("сервер скрыли фильтром", "Сервер скрыт фильтром") and quiet() and c.js("$('#pulse-go').disabled") is True, live())
    c.js("($('#filter').value = '', $('#filter').dispatchEvent(new Event('input', {bubbles: true})), 1)")
    c.click(GO)
    c.wait("v.pulse.on && v.pulse.count > 3", 10, c.view)
    c.shot("servers-wide")
    c.shot("servers-wide-light", light=True)
    write("shop.hold")
    until(lambda: alive())
    c.click("[data-row=mail-root]")
    c.ok("другой сервер: опрос кончился, новый сам не начался", c.wait("!v.pulse.on", 5, c.view) and until(lambda: not alive()) and quiet() and c.wait("text('#toast').includes('shop остановлено')"), str(alive()))
    drop("shop.hold")
    c.click("[data-row=shop]")
    c.ok("вернулись - прежний итог, опроса нет", says("Остановлено", "открыли другой экран") and quiet(), live())
    c.click(GO)
    c.wait("v.pulse.on && v.pulse.count > 0", 8, c.view)
    c.click(GO)
    c.click(GO)
    c.click("nav [data-go=ports]")
    c.ok("ушли из раздела сразу после старта", c.wait("!v.pulse.on", 5, c.view) and quiet() and c.view("!v.pulse.on") is True)
    era, turn = gate()
    entry = "deploy\nshop.invalid\n2222"
    send("pulse", era, turn - 1, "shop", 30, entry, "")
    c.ok("опоздавший старт не оживает", quiet() and c.view("!v.pulse.on") is True)

    # Настоящее закрытие окна системной кнопкой, потом возврат.
    c.js("window.tim.go('servers', 'shop')")
    c.click(GO)
    c.wait("v.pulse.on && v.pulse.count > 0", 8, c.view)
    write("shop.hold")
    until(lambda: alive())
    era, turn = gate()
    send("system-close")
    c.ok("закрытое окно не опрашивает", c.wait("!v.pulse.on", 5, c.view) and until(lambda: not alive()) and quiet(), str(alive()))
    drop("shop.hold")
    send("pulse", era, turn + 50, "shop", 30, entry, "")
    c.ok("старт до закрытия не оживает и после", quiet() and c.view("!v.pulse.on") is True and gate()[0] == era + 1, str(gate()))
    c.ok("причина осталась на экране", says("окно закрыли"), live())
    c.click(GO)
    c.ok("после возврата новый старт работает", c.wait("v.pulse.on && v.pulse.count > 0", 8, c.view))
    c.click(GO)

    # Вход поправили между выбором и стартом, во время опроса и отключили.
    n = len(asked())
    era, turn = gate()
    conf.write_text(CONFIG.replace("shop.invalid", "other.invalid"))
    send("pulse", era, turn + 1, "shop", 30, entry, "")
    c.ok("по старому клику к новой цели не идет", c.wait("!v.pulse.on && v.pulse.cut?.includes('изменили')", 8, c.view) and len(asked()) == n, str(c.view("v.pulse")))
    c.ok("на экране уже новая цель", says("deploy@other.invalid:2222"), live())
    conf.write_text(CONFIG)
    says("deploy@shop.invalid:2222")
    write("shop.hold")
    c.click(GO)
    until(lambda: alive())
    conf.write_text(CONFIG.replace("Port 2222", "Port 2200"))
    c.ok("правка входа обрывает заход", says("вход shop изменили") and until(lambda: not alive()), live())
    conf.write_text(CONFIG)
    says("deploy@shop.invalid:2222")
    c.click(GO)
    until(lambda: alive())
    send("login-off", "shop")
    c.ok("отключенный вход: заход оборван, причина и дорога к входам видны", says("вход shop отключили") and until(lambda: not alive()) and c.wait("text('aside').includes('больше нет в списке') && $('#pulse-go').disabled && !!$('aside [data-go=logins]')"), c.js("text('aside')"))
    c.shot("servers-8-off")
    c.click("aside [data-go=logins]")
    c.ok("у отключенного входа сказано, почему не следить", c.wait("text('aside').includes('Следить вживую через этот вход нельзя: он отключен')"), c.js("text('aside')"))
    send("login-on", "shop")
    drop("shop.hold")
    c.js("window.tim.go('logins', 'mail')")
    c.ok("у запасного назван основной", c.wait("text('aside').includes('он запасной') && text('aside').includes('Открыть mail-root')"), c.js("text('aside')"))
    c.click("aside .part [data-go=servers]")
    c.ok("оттуда к серверу, без опроса", c.wait("$('.row.on')?.dataset.row === 'mail-root' && text('#live').includes('Следить')") and quiet(1))

    write("mail-root.err", "root@mail.invalid: Permission denied (publickey).\n")
    c.click(GO)
    c.ok("отказ не повторяется и не винит ключ", says("Вход не разрешен", "Сам tim больше не пробует", "доступ на сервере закрыли") and quiet() and "mail.invalid: Permission" not in live(), live())
    c.shot("servers-9-denied")
    c.js("window.tim.go('servers', 'backup-with-a-very-long-name-in-amsterdam')")
    c.click(GO)
    c.wait("v.pulse.alias.startsWith('backup') && v.pulse.count > 1", 8, c.view)
    c.tool("window_control", action="set_size", width=980, height=560)
    c.ok("длинное имя помещается", c.js("$('aside').scrollWidth <= $('aside').clientWidth") is True)
    c.shot("servers-long")
    c.click("aside [data-run^='server backup']")
    c.ok("разбор открылся, наблюдение кончилось", c.wait("!v.pulse.on", 8, c.view) and until(lambda: not alive()))
    c.ok("временных файлов ssh не осталось", until(lambda: set(tmp.glob("tim-ssh-*")) <= before_tmp), str(set(tmp.glob("tim-ssh-*")) - before_tmp))
