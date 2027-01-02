#!/usr/bin/env python3
"""Measure 1,000 nodes and 10,000 routes with intercepted, in-memory HTTP responses."""
import argparse
import re
from datetime import datetime, timezone
from statistics import median
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

from test_service_selection import CSP, ORIGIN, ROOT
from test_ui import menu_item, launch


def fixture(total=10_000):
    day = datetime.now(timezone.utc).date().isoformat()
    nodes, templates, entries, outputs = [], [], [], []
    protected = {1: ("cs-1", "portal-client"), 2: ("ss-2", "selfservice-client"),
                 3: ("bill-3", "metered-client")}
    services, routes, usage = [], [], []
    for index in range(1, total + 1):
        # Interleave two templates per site. All 1,000 nodes participate in
        # the plan, including the last pair of transit and reverse paths.
        site = f"{(index - 1) // 40:03d}"
        if index % 40 == 1:
            entry, ix1, ix2, exit_id = [f"{role}-{site}" for role in ("entry", "ix1", "ix2", "exit")]
            nodes.extend(dict(id=n, enrolled=True, online=True) for n in (entry, ix1, ix2, exit_id))
            limits, exits = [], []
            nodes[-4].update(limits=dict(entries=limits), exits=exits)
            entries.append(dict(id=entry, name=f"入口组 {site}", nodes=[entry]))
            outputs.append(dict(id=exit_id, name=f"出口组 {site}", nodes=[exit_id]))
            templates.extend([
                dict(id=f"fixed-{site}", name=f"固定模板 {site}", driver="gost", protocol="both",
                     meter="entry", entry_group=entry, paths=[dict(entry=entry, hops=[ix1, ix2])]),
                dict(id=f"reverse-{site}", name=f"反向模板 {site}", driver="gost", protocol="tcp",
                     meter="entry", entry_group=entry, paths=[dict(entry=entry)], exit_group=exit_id,
                     policy=dict(strategy="reverse", exits=[exit_id])),
            ])
        sid, owner = protected.get(index, (f"s{index}", "operator"))
        port = 30001 - index
        target = f"dst-{index:05d}.example:443"
        reverse = index % 2 == 0
        disabled = index == 9999
        services.append(dict(id=sid, name=f"线路 {index:05d}", target=target, owner=owner,
                             disabled=disabled, port=port if disabled else 0,
                             groups=["分组甲" if reverse else "分组乙", f"站点-{site}"],
                             limits=dict(quota_bytes=2**30), template_id=("reverse-" if reverse else "fixed-") + site))
        usage.append(dict(day=day, node_id=entry, service_id=sid, rx=index * 1024, tx=0, role="entry"))
        if disabled:
            continue
        listener = f"entry-{index}"
        route = dict(service_id=sid, entry=entry, endpoint=f"{entry}.example:{port}", port=port,
                     target=target, listener_ids=[listener], via=[f"{ix1}.example:40001", f"{ix2}.example:40002"])
        if reverse:
            route.update(via=["carrier.example:50000"],
                         exits=[dict(node_id=exit_id, listener_id=f"out-{index}", endpoint="carrier.example:50000")])
            exits.append(dict(service_id=sid, listener_id=listener, connected=index != 9998))
        routes.append(route)
        limits.append(dict(service_id=sid, used_bytes=index, paused="quota" if index == 9997 else ""))
    return dict(revision=1, version="test", nodes=nodes, usage=usage, plan=dict(routes=routes),
                catalog=dict(nodes=[dict(id=n["id"], name=n["id"], address=n["id"] + ".example") for n in nodes],
                             templates=templates, services=services, entry_groups=entries, exit_groups=outputs))


def measure_views(page, engine):
    # Layout is synchronous here. Keep Playwright's transport, auto-waits
    # and HTML inspection outside the timer. DOM size is portable between
    # engines. Chromium additionally exposes post-GC heap counters via CDP.
    cdp = page.context.new_cdp_session(page) if engine == "chromium" else None

    def footprint(scope, selector):
        counts = page.locator(scope).evaluate("""(el, selector) => [
            el.querySelectorAll(selector).length, el.querySelectorAll('*').length
        ]""", selector)
        heap = ""
        if cdp:
            cdp.send("HeapProfiler.collectGarbage")
            usage = cdp.send("Runtime.getHeapUsage")
            heap = f", JS {usage['usedSize']/2**20:.1f} MiB"
            if "embedderHeapUsedSize" in usage:
                heap += f", embedder {usage['embedderHeapUsedSize']/2**20:.1f} MiB"
        print(f"{engine} {selector}: {counts[0]} rows, {counts[1]} elements in {scope}{heap}")
        return counts

    def timing(name, samples):
        print(f"{engine} {name} (ms, n={len(samples)}) median {median(samples):.2f}, max {max(samples):.2f}")
        assert max(samples) < 1500, (name, samples)

    def clicks(name, selectors):
        times = page.evaluate("""async selectors => {
            const samples = []
            for (const selector of selectors) {
                const button = document.querySelector(selector)
                if (!button || button.disabled) throw Error('unavailable ' + selector)
                const start = performance.now()
                button.click()
                await Promise.resolve()
                document.body.getBoundingClientRect()
                samples.push(performance.now() - start)
            }
            return samples
        }""", selectors)
        timing(name, times)

    # Use a fresh object graph for every poll, without timing network,
    # decoding or structuredClone. Include the real view and observer.
    samples = page.evaluate("""async () => {
        const {ui} = await import('/assets/state.js')
        const {indexServices, matchServices} = await import('/assets/service-index.js')
        const build = [], refresh = [], repeat = []
        for (let i=0; i<5; ++i) {
            ui.state = structuredClone(ui.state)
            const start = performance.now()
            const rows = indexServices()
            build.push(performance.now() - start)
            ui.redraw()
            await Promise.resolve()
            document.querySelector('.service-item').getBoundingClientRect()
            refresh.push(performance.now() - start)
            const before = performance.now()
            for (let j=0; j<20; ++j) {
                if (matchServices(rows).rows.length !== 10000) throw Error('lost rows')
            }
            repeat.push(performance.now() - before)
        }
        return {build, refresh, 'match x20':repeat}
    }""")
    for name, times in samples.items():
        timing(name, times)
    rows, elements = footprint("main", ".service-item")
    assert rows == 50 and elements < 1500
    clicks("map paging", ["[data-route-step=next]", "[data-route-step=prev]"] * 4)
    clicks("list render", ["[data-do=route-view][data-id=list]"] * 5)
    rows, elements = footprint("main", ".route-table tbody tr")
    assert rows == 50 and elements < 2000
    clicks("list paging", ["[data-route-step=next]", "[data-route-step=prev]"] * 4)
    clicks("batch open", ["[data-do=batch]"])
    rows, elements = footprint("#sheet", ".batch-row")
    assert rows == 5 and elements < 3000
    clicks("batch select / clear", ["[data-batch=all]", "[data-batch=clear]"] * 4)
    clicks("batch paging", ["[data-batch=next]", "[data-batch=prev]"] * 4)
    page.locator("[name=filterGroup]").select_option("g站点-249")
    expect(page.locator("#batch-range")).to_contain_text("共 40 条")
    page.locator("[data-batch=all]").click()
    expect(page.locator("#batch-count")).to_have_text("已选 40 条")
    page.locator("[name=filterStatus]").select_option("selected")
    # Under 'selected', removing a page immediately shows the next five
    # selected records, so the page checkbox remains checked.
    page.locator("#batch-page").click()
    expect(page.locator("#batch-range")).to_contain_text("共 35 条")
    page.locator("#sheet [data-do=close]").click()
    menu_item(page, "groups")
    clicks("entry groups", [".sidebar [data-do=page][data-id=groups]"] * 5)
    rows, elements = footprint("main", ".group-line")
    assert rows == 50 and elements < 1500
    expect(page.locator(".group-line").first).to_contain_text("2 个模板 · 40 条线路")
    expect(page.locator(".group-line").first).to_contain_text("820 KiB")
    steps = ["[data-catalog-step=next]", "[data-catalog-step=prev]"] * 4
    clicks("group paging", steps)
    clicks("exit groups", ["[data-do=group-kind][data-id=exit_groups]"] * 5)
    expect(page.locator(".group-line").first).to_contain_text("1 个模板 · 20 条线路")
    menu_item(page, "resources")
    clicks("nodes", [".sidebar [data-do=page][data-id=resources]"] * 5)
    rows, elements = footprint("main", ".inventory-row")
    assert rows == 50 and elements < 1600
    clicks("node paging", steps)
    menu_item(page, "routes").click()
    clicks("map open", ["[data-do=route-view][data-id=map]"])
    if cdp:
        cdp.detach()


def check_directories(page, click):
    loc = page.locator
    query, picker = loc("#catalog-pages input"), loc("#catalog-pages select")
    close = "#sheet [data-do=close]"
    menu_item(page, "groups").click()
    click("[data-do=group-kind][data-id=entry_groups]")
    expect(loc("[data-id=entry_groups]")).to_contain_text("入口组 250")
    picker.select_option("5")
    expect(loc("#catalog-pages small")).to_have_text("201–250 / 250")
    expect(loc("[data-catalog-step=next]")).to_be_disabled()
    expect(loc(".group-line").last).to_contain_text("389.86 MiB")
    click("[data-do=group-edit][data-id=entry-249]")
    expect(loc("#sheet [name=name]")).to_have_value("入口组 249")
    expect(loc("#group-order")).to_contain_text("entry-249")
    expect(loc("#sheet [name=group_node] option")).to_have_count(1000)
    click(close)
    query.fill("入口组 ENTRY-249.example")
    expect(loc(".group-line")).to_have_count(1)
    expect(loc(".group-line")).to_contain_text("2 个模板 · 40 条线路")
    expect(picker).to_have_value("1")
    click("[data-do=group-kind][data-id=exit_groups]")
    expect(query).to_have_value("")
    query.fill("exit-249")
    click(".group-info")
    expect(loc("#sheet-title")).to_have_text("出口组 249")
    expect(loc(".group-refs")).to_contain_text("反向模板 249")
    click(close)

    menu_item(page, "resources").click()
    expect(loc("body.busy")).to_have_count(0)
    expect(loc(".sidebar [data-id=resources] small")).to_have_text("1000")
    picker.select_option("20")
    click("footer [data-do=refresh]:visible")
    expect(picker).to_have_value("20")
    expect(loc(".inventory-body").last).to_have_attribute("data-id", "exit-249")
    click("[data-do=edit-nodes][data-id=exit-249]")
    expect(loc("#sheet [name=name]")).to_have_value("exit-249")
    expect(loc("#sheet [name=address]")).to_have_value("exit-249.example")
    loc("#sheet [name=name]").fill("末页编辑")
    with page.expect_request(ORIGIN + "/api/v2/plans") as preview:
        click("#sheet [type=submit]")
    draft = preview.value.post_data_json["catalog"]
    assert len(draft["nodes"]) == 1000 and len(draft["services"]) == 10000
    assert [n["id"] for n in draft["nodes"] if n["name"] == "末页编辑"] == ["exit-249"]
    expect(loc("#sheet-title")).to_have_text("变更预览")
    click(close)
    query.fill('"><b>missing')
    expect(loc(".inventory-row")).to_have_count(0)
    expect(loc("[data-catalog-step=next]")).to_be_disabled()
    query.fill("ENTRY-249.example")
    click("footer [data-do=refresh]:visible")
    expect(query).to_have_value("ENTRY-249.example")
    expect(loc(".inventory-body")).to_have_attribute("data-id", "entry-249")
    click(".inventory-body")
    expect(loc("#sheet-title")).to_have_text("entry-249")
    expect(loc("#sheet [data-do=show-line]")).to_have_count(40)
    click(close)
    click(".inventory-row [data-do=enroll]")
    expect(loc("#join-progress strong")).to_have_text("entry-249")
    expect(loc("#sheet-title")).to_contain_text("换机恢复")
    click(close)
    menu_item(page, "templates").click()
    expect(query).to_have_value("")
    query.fill("IX2-249 固定")
    expect(loc(".inventory-body")).to_have_attribute("data-id", "fixed-249")
    expect(loc(".inventory-body")).to_contain_text("20 条线路")
    click(".inventory-row [data-do=use-template]")
    expect(loc("#sheet [name=template_id]")).to_have_value("fixed-249")
    click(close)
    # The external service module uses inventory-row too, but owns its
    # selectors, pager and permission rules.
    menu_item(page, "external-services").click()
    expect(loc("#external-services article")).to_have_count(25)
    expect(loc("#catalog-pages")).to_have_count(0)
    click("[data-do=external-page]")
    expect(loc("#external-services article [data-do=show-line]")).to_have_attribute("data-id", "s26")
    menu_item(page, "routes").click()


def exercise(browser, engine):
    state = fixture()
    inventory = False
    live_requests = []
    errors = []
    page = browser.new_page(viewport={"width": 1360, "height": 880}, locale="zh-CN",
                            reduced_motion="reduce", service_workers="block")
    page.set_default_timeout(10_000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.on("console", lambda msg: errors.append(msg.text) if msg.type == "error" else None)

    def respond(route):
        if route.request.url == ORIGIN + "/api/v2/public/theme" and route.request.method == "GET":
            return route.fulfill(json={})
        url = route.request.url
        path = urlsplit(url).path
        if url == ORIGIN + "/api/v2/management-traffic/live" and route.request.method == "POST":
            ids = route.request.post_data_json["nodes"]
            assert 0 < len(ids) <= 32 and len(set(ids)) == len(ids)
            assert not state.get("staff")
            live_requests.append(ids)
            return route.fulfill(json={"nodes": [n for n in state["nodes"] if n["id"] in ids]})
        if url == ORIGIN + "/api/v2/plans" and route.request.method == "POST":
            return route.fulfill(json=dict(id="preview", plan=dict(changes=["编辑节点"])))
        if url.startswith(ORIGIN + "/") and route.request.method == "GET":
            if path == "/":
                return route.fulfill(path=ROOT / "index.html", headers={"Content-Security-Policy": CSP + "; form-action 'none'"})
            if path.startswith("/assets/") and (ROOT / path[1:]).is_file():
                return route.fulfill(path=ROOT / path[1:])
            if path == "/api/v2/plugins/sidebar":
                return route.fulfill(json=[])
            if inventory and path == "/api/v2/hosts/inventory":
                ids = [n["id"] for n in state["nodes"]]
                directory = dict(revision=1, catalog=state["revision"], order=ids, countries={"exit-249": "HK"},
                                 groups=[dict(name="倒序", members=ids[::-1])])
                return route.fulfill(json={"directory": directory, "detected": {}})
            if path == "/api/v2/state":
                if inventory:
                    return route.fulfill(json=state, headers={
                        "X-HopAxis-Appearance": '{"account":"admin","revision":1,"nodes":"list","motion":"system"}'})
                return route.fulfill(json=state)
            if path == "/api/v2/onboarding/entry-249":
                return route.fulfill(json=dict(id="entry-249", catalog=1, phase="online", node_key="mock"))
            if path == "/api/v2/external-services":
                return route.fulfill(json=dict(
                    node="entry-249", nodes=[dict(id="entry-249", state="ready")],
                    profiles=[dict(name="p", health="tcp_open", protocol="tcp", active=26)],
                    services=[dict(id=f"s{i}", profile="p", protocol="tcp", matches=True, entries=1)
                              for i in range(1, 27)]))
        errors.append(url)
        return route.abort()

    page.route("**/*", respond)
    page.goto(ORIGIN, wait_until="networkidle")
    assert not errors, errors
    loc = page.locator

    def click(selector):
        loc(selector).click()
        expect(loc("body.busy")).to_have_count(0, timeout=10_000)

    def jump(number):
        loc("#route-page").fill(str(number))
        loc("#route-page").press("Enter")
        expect(loc("#route-page")).to_have_value(str(number))

    def fits():
        assert page.evaluate("""() => {
            const nav = document.querySelector('.route-pages')
            return document.documentElement.scrollWidth <= innerWidth && nav.scrollWidth <= nav.clientWidth + 1
        }"""), page.viewport_size

    def search_timings(selector):
        # Flush layout after a real input event and the label observer. Check a
        # mix of broad and narrow matches, including the final service.
        times = page.evaluate("""async selector => {
            const field = document.querySelector('#search')
            const samples = []
            for (const query of ['模板','分组甲 TCP', 'dst-10000', 'UDP ix2', 'dst-09997', '线路', 'dst-10000', '']) {
                field.value = query
                const start = performance.now()
                field.dispatchEvent(new Event('input', {bubbles:true}))
                await Promise.resolve()
                const items = document.querySelectorAll(selector)
                if (!items.length || items.length>50 || !items[0].getBoundingClientRect().width) throw Error(query)
                if (query==='dst-10000' && (items.length!==1 || items[0].dataset.id!=='s10000')) throw Error(query)
                samples.push(performance.now()-start)
            }
            return samples
        }""", selector)
        print(f"{engine} {selector} input to layout (ms) median {median(times):.1f}, max {max(times):.1f}")
        assert max(times) < 1500

    expect(loc(".route-pages small")).to_contain_text("1–50 · 共 10000 条线路")
    expect(loc(".service-list h3 small")).to_have_text(["20", "20", "10"])
    measure_views(page, engine)
    check_directories(page, click)
    expect(loc(".service-item")).to_have_count(50)
    expect(loc(".topology")).to_have_count(1)
    expect(loc(".station.transit")).to_have_count(2)
    expect(loc("[data-route-step=prev]")).to_be_disabled()
    fits()
    search_timings(".service-item")
    click("[data-route-step=next]")
    expect(loc(".service-item").first).to_have_attribute("data-id", "s61")
    click(".service-item[data-id=s91]")
    click("footer [data-do=refresh]:visible")
    expect(loc("#route-page")).to_have_value("2")
    expect(loc(".service-item[aria-current=true]")).to_have_attribute("data-id", "s91")
    loc("#route-size").select_option("25")
    expect(loc("#route-page")).to_have_value("4")
    expect(loc(".service-item")).to_have_count(25)
    expect(loc(".service-head h2")).to_have_text("线路 00091")
    loc("#route-size").select_option("50")
    click("[data-do=route-filter][data-id=attention]")
    expect(loc(".service-item strong")).to_have_text(["线路 09997", "线路 09998"])
    expect(loc(".service-item .status")).to_have_text(["额度已耗尽", "等待回连"])
    click("[data-do=route-filter][data-id=disabled]")
    expect(loc(".service-item strong")).to_have_text("线路 09999")
    click("[data-do=route-filter][data-id=all]")
    click("[data-do=route-view][data-id=list]")
    expect(loc(".route-table tbody tr")).to_have_count(50)
    expect(loc(".service-item,.topology")).to_have_count(0)
    search_timings(".open-line")
    click("[data-columns]")
    loc("[data-field=owner] input").check()
    click("#sheet [type=submit]")
    jump(200)
    expect(loc(".open-line").last).to_have_attribute("data-id", "s10000")
    expect(loc("td[data-column=owner]").last).to_have_text("operator")
    expect(loc("[data-route-step=next]")).to_be_disabled()
    click("footer [data-do=refresh]:visible")
    expect(loc("#route-page")).to_have_value("200")
    click("[data-do=route-sort][data-id=usage]")
    expect(loc("#route-page")).to_have_value("1")
    expect(loc(".open-line").first).to_have_attribute("data-id", "s10000")
    click("[data-do=route-sort][data-id=port]")
    expect(loc(".open-line").first).to_have_attribute("data-id", "s10000")
    click("[data-do=route-sort][data-id=port]")
    expect(loc(".open-line").first).to_have_attribute("data-id", "cs-1")
    expect(loc(".route-table [data-do=biz-subscriptions]")).to_have_count(1)
    expect(loc(".route-table [data-do=page][data-id=selfservice]")).to_have_count(1)
    expect(loc(".route-table [data-do=page][data-id=metered]")).to_have_count(1)
    click("[data-do=batch]")
    expect(loc("#batch-rows [data-item]:disabled")).to_have_count(3)
    click("[data-batch=all]")
    expect(loc("#batch-count")).to_have_text("已选 9997 条")
    click("[data-batch=next]")
    loc("#batch-page").uncheck()
    expect(loc("#batch-count")).to_have_text("已选 9992 条")
    loc("#batch [name=q]").fill("dst-10000")
    expect(loc("#batch-count")).to_have_text("已选 9992 条（筛选外 9991 条）")
    click("#sheet [data-do=close]")
    click("[data-do=route-sort][data-id=port]")
    click(".open-line[data-id=s10000]")
    expect(loc("#route-page")).to_have_value("200")
    expect(loc(".service-item[aria-current=true]")).to_have_attribute("data-id", "s10000")
    expect(loc(".service-heading .status")).to_have_text("已启用")
    expect(loc(".station.transit small")).to_have_text("主动回连")

    # A new response can reorder services or change live metrics without a
    # revision change. The selected ID must be followed across page boundaries.
    services = state["catalog"]["services"]
    services.insert(1, services.pop())
    services[1]["name"] = "移动后的线路"
    state["nodes"][-4]["exits"][-1]["connected"] = False
    click("footer [data-do=refresh]:visible")
    expect(loc("#route-page")).to_have_value("1")
    expect(loc(".service-heading h2")).to_have_text("移动后的线路")
    expect(loc(".service-heading .status")).to_have_text("等待回连")
    loc("#search").fill("分组甲 反向 20001")
    expect(loc(".service-item")).to_have_count(1)
    expect(loc(".service-heading h2")).to_have_text("移动后的线路")
    loc("#search").fill("no-results")
    expect(loc(".no-matches")).to_be_visible()
    click("[data-do=clear-search]")
    expect(loc("#route-page")).to_have_value("1")
    page.set_viewport_size({"width": 320, "height": 790})
    fits()
    page.evaluate("async()=> (await import('/assets/i18n.js')).setLanguage('en')")
    expect(loc("#route-page")).to_have_accessible_name("Page number")
    expect(loc(".route-pages small")).to_contain_text("10000 routes")
    fits()
    page.evaluate("async()=> (await import('/assets/i18n.js')).setLanguage('zh-CN')")
    jump(200)
    click(".service-item[data-id=s9997]")
    expect(loc(".route-pages")).to_be_hidden()
    click("[data-do=back-to-list]")
    expect(loc("#route-page")).to_have_value("200")
    click(".service-item[data-id=s9997]")
    state = fixture(63)
    state["catalog"]["destinations"] = [
        dict(id=f"d{i}", name=f"目标 {i}", target=f"d{i}.example:443") for i in range(50)]
    state["catalog"]["mappings"] = [
        dict(id=f"m{i}", name=f"映射 {i}", endpoint=f"m{i}.example:443", target="dst.example:443",
             protocol="tcp") for i in range(51)]
    click(".compact-header [data-do=refresh]:visible")
    expect(loc("#route-page")).to_have_value("2")
    expect(loc(".service-item")).to_have_count(13)
    expect(loc(".route-pages")).to_be_visible()
    click(".tab-bar [data-id=resources]")
    expect(loc(".inventory-row")).to_have_count(8)
    expect(loc("#catalog-pages")).to_have_count(0)
    click(".resources [data-id=destinations]")
    expect(loc(".inventory-row")).to_have_count(50)
    expect(loc("#catalog-pages")).to_have_count(0)
    click(".resources [data-id=mappings]")
    click("[data-catalog-step=next]")
    expect(loc(".inventory-body")).to_have_attribute("data-id", "m50")
    state["catalog"]["mappings"].pop()
    click(".compact-header [data-do=refresh]:visible")
    expect(loc(".inventory-row")).to_have_count(50)
    expect(loc("#catalog-pages")).to_have_count(0)
    click(".tab-bar [data-id=routes]")
    # Replacing the active session must throw away the old account's view
    # and reset pagination, unlike an ordinary same-account data refresh.
    state = fixture()
    state["staff"] = dict(username="reader", version=1, permissions=["routes.read"])
    loc(".compact-header [data-do=refresh]:visible").click()
    expect(loc("html")).to_have_class(re.compile(r".*staff-mode.*"))
    expect(loc("#route-page")).to_have_value("1")
    expect(loc(".service-item")).to_have_count(50)
    loc("#search").fill("selfservice-client")
    click(".service-item")
    expect(loc(".service-actions button:visible, .usage-link:visible, [data-do=batch]:visible")).to_have_count(0)
    click(".tab-bar [data-id=resources]")
    expect(loc(".sidebar [data-id=groups]")).to_have_count(0)
    fits()
    page.evaluate("window.scrollTo(0, 1000)")
    click("[data-catalog-step=next]")
    expect(loc(".inventory-body").first).to_have_attribute("data-id", "ix2-012")
    expect(loc(".inventory-body").first).to_be_in_viewport()
    expect(loc(".inventory-row .actions button:visible")).to_have_count(0)
    page.evaluate("async()=> (await import('/assets/i18n.js')).setLanguage('en')")
    expect(loc("#catalog-pages input")).to_have_accessible_name("Find resources")
    expect(loc("#catalog-pages select")).to_have_accessible_name("Page number")
    fits()
    loc("#catalog-pages input").fill("entry-249")
    click(".inventory-body")
    expect(loc("#sheet-title")).to_have_text("entry-249")
    expect(loc("#sheet [data-do=enroll]:visible, #sheet [data-do=edit-nodes]:visible")).to_have_count(0)
    expect(loc("#host-list")).to_have_count(0)
    # Simulate a new admin login with synchronized layout. Ordering precedes
    # pagination and the live request is restricted to visible rows.
    inventory = True
    state = fixture()
    live_requests.clear()
    page.set_viewport_size({"width": 1360, "height": 880})
    page.goto(ORIGIN + "/#resources")
    page.reload(wait_until="networkidle")
    picker = loc("[data-host-filter]")
    picker.select_option("group/倒序")
    expect(loc("#host-list .inventory-row")).to_have_count(50)
    expect(loc("#host-list .inventory-body").first).to_have_attribute("data-id", "exit-249")
    expect(loc("#host-list .inventory-body").first).to_contain_text("HK")
    page.wait_for_load_state("networkidle")
    assert live_requests
    loc("#catalog-pages select").select_option("20")
    click("footer [data-do=refresh]:visible")
    expect(loc("[data-host-filter]")).to_have_value("group/倒序")
    expect(loc("#host-list .inventory-body").last).to_have_attribute("data-id", "entry-000")
    assert not errors, errors
    page.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--browser", choices=["chromium", "webkit", "both"], default="both")
    args = parser.parse_args()
    with sync_playwright() as playwright:
        for name in (["chromium", "webkit"] if args.browser == "both" else [args.browser]):
            instance = launch(playwright, name)
            try:
                print(f"{name} {instance.version}")
                exercise(instance, name)
                print(f"PASS {name}: 1,000 nodes, 10,000 routes, groups, paging, selection, refresh and permissions")
            finally:
                instance.close()
