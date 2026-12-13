"""Сайты: список, карточка и проверка по шагам на подставной сети. Имена и адреса вымышлены."""
import datetime, json, os, subprocess, time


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
        (home / f".local/state/tim/checks/{name}.json").write_text(json.dumps({"fetched": at, "value": {"Name": name, "Checks": checks}}))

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
