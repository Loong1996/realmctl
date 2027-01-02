#!/usr/bin/env python3
"""在全新的回环控制器上回归控制台主路径。只模拟需要节点、版本源或迁移目标的响应。"""
import argparse
import contextlib
from datetime import datetime, timezone
import os
from pathlib import Path
import re
import secrets
import shlex
import socket
import sys
import tempfile
import time
import traceback
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

from test_modules import PAGES, check_layout
from test_ui import launch, menu_item, running, spare_port


OUT = Path(__file__).resolve().parents[1] / "bin/next/test-30"
HEIGHT = {320: 640, 390: 844, 1440: 900}
SUBMIT = "#sheet button[type=submit]"
NAME = '入口 <b data-probe>更新中心</b> & "甲"'
GROUP = '入口组 <b data-probe>应用中心</b> & "乙"'
SERVICE = '线路 <b data-probe>系统设置</b> & "丙"'
BUILTINS = {
    "themes", "sources", "observe", "dns", "notifications", "statusboard", "commerce",
    "payments", "accounting", "tickets", "bulletins", "bots", "assistant",
}
# Each page needs a title AND a content marker, including asynchronous mounts.
ALL_PAGES = {
    **PAGES,
    "node-packages": ("节点安装包", "可用安装包"),
    "ssh-installs": ("SSH 自动接入", "最近安装"),
    "kernels": ("转发内核管理", "转发内核"),
    "management-relays": ("管理中继", "可用前置"),
    "routes": ("转发线路", "开通第一条线路"),
    "templates": ("线路模板", "暂无线路模板"),
    "target-policy": ("禁止转发目标", "名单为空"),
    "resources": ("节点管理", NAME),
    "destinations": ("落地资源", "暂无落地资源"),
    "mappings": ("商家映射", "暂无商家映射"),
    "groups": ("入口与出口组", "暂无入口组"),
    "member-rollout": ("入口组扩容", "暂无扩容记录"),
    "traffic": ("流量统计", "未上报的时段不按零计算"),
    "activity": ("节点诊断", NAME),
    "external-services": ("外置服务", "暂无外置服务"),
    "sources": ("来源分析", "采集已关闭"),
    "jobs": ("变更作业", "已完成"),
    "history": ("配置历史", "当前版本"),
    "updates": ("更新中心", "本机离线目录"),
    "handoff": ("控制器交接", "生成交接命令"),
    "apps": ("应用中心", "完整模式"),
    "themes": ("应用中心", "默认主题 · 经典"),
    "features": ("应用中心", "作用范围"),
    "market": ("应用中心", "模块与主题"),
    "access": ("访问控制", "新建规则组"),
    "forward-groups": ("转发链与主备组", "新建转发组"),
    "managed-wg": ("WireGuard 专网", "尚未托管专网"),
    "stream-profiles": ("Nginx Stream", "还没有托管隧道"),
    "secure-channels": ("节点管理通道", "管理监听"),
    "management-traffic": ("管理通信", "心跳超时判离线 · 25 秒"),
    "host-protection": ("主机保护", "国内连通与换址"),
    "host-overview": ("运维总览", "刷新频率"),
    "logical-usage": ("线路用量", "资源类型"),
    "carrier-tests": ("隧道与承载测速", "新建专用测试通道"),
    "health-probes": ("服务检测", "检测节点"),
    "support-pack": ("诊断包", "面板运行日志"),
    "website": ("首页与导航", "发布前"),
    "bot-hub": ("私聊与助手权限", "分步操作"),
    "merge-panel": ("增量合并", "选取离线副本"),
    "database": ("数据库与备份", "运行主库"),
    "bulletins": ("客户公告", "尚无公告"),
    "account-limits": ("账户共享额度", "暂无账户"),
}


@contextlib.contextmanager
def controller(binary):
    password = secrets.token_urlsafe(24)
    port = spare_port(socket.AF_INET)
    with tempfile.TemporaryDirectory(dir=OUT) as folder:
        home = Path(folder)
        (home / "empty").mkdir()
        # Start explicitly in light mode for the light-to-full transition.
        # Keep version lookups on an empty local directory.
        with running(binary, ["controller", "--data", home / "ctl", "--listen", f"127.0.0.1:{port}",
                              "--package-dir", home / "empty"], HOPAXIS_PROFILE="light",
                     HOPAXIS_MIRROR_ONLY="1", HOPAXIS_ADMIN_PASSWORD=password) as process:
            for _ in range(150):
                assert process.poll() is None, "临时控制器退出"
                try:
                    with socket.create_connection(("127.0.0.1", port), timeout=.2):
                        break
                except OSError:
                    time.sleep(.05)
            else:
                raise AssertionError("回环控制器未就绪")
            yield f"https://127.0.0.1:{port}", password


class Console:
    def __init__(self, page, origin, label, screenshots):
        self.page = page
        self.loc = page.locator
        self.mobile = page.viewport_size["width"] <= 390
        self.origin = origin
        self.label = label
        self.screenshots = screenshots
        self.errors = []
        self.mock = {}
        self.posts = []
        # On macOS WebKit, Option+Tab includes links and buttons.
        self.tab = "Alt+Tab" if label.startswith("webkit") and sys.platform == "darwin" else "Tab"
        page.set_default_timeout(4500)
        page.context.route("**/*", self.route)
        page.on("pageerror", lambda exc: self.errors.append(str(exc)))
        page.on("response", lambda r: self.errors.append((r.status, urlsplit(r.url).path))
                if r.status >= 400 else None)

    def route(self, route):
        req = route.request
        path = urlsplit(req.url).path
        if req.url.startswith(self.origin + "/"):
            # Read-only filters and short-lived live views use POST too.
            if req.method == "POST" and path in {
                "/api/v2/commerce/directory", "/api/v2/hosts/overview",
                "/api/v2/sources/geography", "/api/v2/management-traffic/live",
            }:
                return route.continue_()
            if req.method == "POST":
                self.posts.append((path, req.post_data_json))
            key = (req.method, path)
            if key in self.mock:
                return route.fulfill(json=self.mock[key])
            if req.method == "GET" or (req.method == "POST" and
                    re.fullmatch(r"/api/v2/(apps|plans|plans/[^/]+/apply)", path)):
                return route.continue_()
        self.errors.append(("blocked", req.method, path))
        route.abort()

    def api(self, path, data=None, status=200):
        result = self.page.request.fetch(self.origin + "/api/v2/" + path, data=data,
                                         method="GET" if data is None else "POST", max_redirects=0)
        assert result.status == status, (path, result.status, status)
        return result.json()

    def seed(self, password):
        self.api("login", {"password": password})
        nodes = [
            dict(id="a", name=NAME, address="127.0.0.1", bind="127.0.0.1", pool="21001-21004",
                 excluded=[21003], location=dict(latitude=23, longitude=110)),
            dict(id="b", name="节点管理", address="::1", bind="::1",
                 location=dict(latitude=24, longitude=111)),
        ]
        draft = self.api("plans", {"revision": 0, "catalog": {"nodes": nodes}})
        assert self.api("plans/" + draft["id"] + "/apply", {})["job"]["status"] == "succeeded"

    def load(self, key):
        self.page.goto(f"{self.origin}/admin#{key}", wait_until="networkidle", timeout=20000)
        expect(self.loc("main h1")).to_be_visible()

    def shot(self, name):
        if self.screenshots:
            self.page.screenshot(path=OUT / f"{self.label}-{name}.png", caret="initial")

    def failed(self, name):
        active, width = self.page.evaluate("""() => [
            document.activeElement?.outerHTML.slice(0,100), document.documentElement.scrollWidth
        ]""")
        print(f"FAIL {self.label} {name} #{urlsplit(self.page.url).fragment} "
              f"width={width} focus={active!r} {self.errors}", flush=True)
        traceback.print_exc(limit=3)
        self.shot("FAIL-" + name)
        if self.screenshots and width > self.page.viewport_size["width"] + 2:
            scroll = self.page.evaluate("""() => {
                window.scrollTo({left:document.documentElement.scrollWidth,top:scrollY,behavior:'instant'})
                return window.scrollX
            }""")
            print(f"  scrollX={scroll}", flush=True)
            if scroll:
                self.shot("FAIL-" + name + "-right")

    def click(self, selector):
        target = self.loc(selector)
        target.evaluate("el => el.scrollIntoView({block:'center', inline:'nearest'})")
        target.click()
        expect(self.loc("body.busy")).to_have_count(0)

    def action(self, what, key=None, scope="main"):
        extra = "" if key is None else f'[data-id="{key}"]'
        self.click(f'{scope} [data-do="{what}"]{extra}:visible')

    def field(self, name):
        return self.loc(f'#sheet [name="{name}"]')

    def escape(self):
        self.page.keyboard.press("Escape")
        expect(self.loc("#sheet[open]")).to_have_count(0)

    def goto(self, key):
        if self.mobile:
            self.action("page", "more", ".tab-bar")
        item = menu_item(self.page, key, ".feature-groups" if self.mobile else ".sidebar")
        item.evaluate("el => el.scrollIntoView({block:'center', inline:'nearest'})")
        item.click()
        expect(self.page).to_have_url(self.origin + "/admin#" + key)
        expect(self.loc("body.busy")).to_have_count(0)
        expect(self.loc("main")).to_be_focused()
        current = ".tab-bar" if self.mobile else ".sidebar"
        active = "apps" if key in {"market", "plugins", "themes", "features"} else key
        if self.mobile:
            if key in ("templates", "destinations", "mappings"):
                active = "resources"
            elif key in ("jobs", "history"):
                active = "activity"
            elif key not in ("routes", "activity", "traffic", "resources"):
                active = "more"
        expect(self.loc(current + " [aria-current=page]")).to_have_attribute("data-id", active)

    def menu(self, expected):
        for selector in (".module-link", ".sidebar [data-id]"):
            ids = self.loc(selector).evaluate_all("els => els.map(e => e.dataset.id)")
            want = (expected - {"plugins", "themes", "market", "features"}) | {"more"} if selector.startswith(".sidebar") else expected
            assert sorted(ids) == sorted(want), (selector, ids, sorted(want))
        if self.mobile:
            expect(self.loc(".tab-bar button:visible")).to_have_text(["线路", "节点", "流量", "诊断", "更多"])
        else:
            expect(self.loc(".sidebar")).to_be_visible()
        check_layout(self.page)

    def light(self):
        self.load("more")
        data = self.api("apps")
        assert {app["id"] for app in data["apps"]} == BUILTINS
        assert not data["status"]
        off = {page for app in data["apps"] for page in app.get("pages", [])}
        assert set(self.api("state")["disabled_pages"]) == off | {"security-records"}
        assert {"observe", "commerce", "payments", "dns", "themes"} <= off
        self.menu(set(ALL_PAGES) - off)
        self.shot("light")
        self.api("payments", status=404)
        self.page.keyboard.press("Control+k")
        search = self.loc("#feature-search")
        expect(search).to_be_focused()
        search.fill("payments")
        expect(self.loc("#no-feature")).to_be_visible()
        expect(self.loc(".module-link:visible")).to_have_count(0)
        search.fill("apps")
        expect(self.loc(".module-link:visible")).to_have_attribute("data-id", "apps")
        self.page.keyboard.press(self.tab)
        expect(self.loc(".module-link[data-id=apps]")).to_be_focused()
        self.page.keyboard.press("Enter")
        expect(self.loc(".app-mode h2")).to_have_text("轻量模式")
        expect(self.loc("main")).to_be_focused()
        self.page.keyboard.press(self.tab)
        self.page.keyboard.press(self.tab)
        menu = self.loc("[data-do=apps-menu]")
        expect(menu).to_be_focused()
        self.page.keyboard.press("Enter")
        expect(self.loc("#sheet [name^=show_]").first).to_be_focused()
        self.page.keyboard.press("Control+k")
        expect(self.loc("#sheet")).to_be_visible()
        check_layout(self.page)
        self.escape()
        expect(menu).to_be_focused()

    def apps(self):
        self.goto("apps")
        self.loc("#apps-search").fill("payments")
        expect(self.loc(".app-row")).to_have_count(1)
        self.action("apps-enable", "payments")
        expect(self.loc(".sheet-body")).to_contain_text("同时启用依赖应用 用户与套餐")
        self.click(SUBMIT)
        expect(self.loc("#toast.visible[role=status]")).to_contain_text("启用「在线支付」 · 已完成")
        expect(self.loc(".app-row")).to_contain_text("已启用")
        assert self.api("apps")["status"] == {"commerce": "enabled", "payments": "enabled"}
        self.api("payments")
        self.action("apps-menu")
        self.field("show_payments").uncheck()
        self.click(SUBMIT)
        expect(self.loc("#toast.visible[role=status]")).to_contain_text("菜单已保存")
        self.page.reload(wait_until="networkidle")
        expect(self.loc(".app-mode h2")).to_have_text("自定义模式")
        expect(self.loc(".sidebar [data-id=payments]")).to_have_count(0)
        self.page.keyboard.press("Control+k")
        self.loc("#feature-search").fill("payments")
        self.page.keyboard.press("Enter")
        expect(self.loc("main")).to_contain_text("收款配置")
        expect(self.loc("main")).to_be_focused()
        self.goto("apps")
        self.action("apps-menu")
        self.field("show_payments").check()
        self.click(SUBMIT)
        self.action("apps-light")
        self.click(SUBMIT)
        expect(self.loc(".app-mode h2")).to_have_text("轻量模式")
        self.api("payments", status=404)
        self.action("apps-full")
        self.click(SUBMIT)
        expect(self.loc(".app-mode h2")).to_have_text("完整模式")
        assert self.api("apps")["status"] == dict.fromkeys(BUILTINS, "enabled")
        expect(self.loc(".app-row")).to_have_count(len(BUILTINS))
        self.shot("apps")
        self.action("market-home")
        expect(self.loc("#module-market")).to_contain_text("模块与主题")
        check_layout(self.page)
        self.action("market-exit")
        expect(self.loc("#apps-search")).to_be_visible()

    def module(self, key):
        self.goto(key)
        title, marker = ALL_PAGES[key]
        expect(self.loc("main h1")).to_have_text(title)
        expect(self.loc("main")).to_contain_text(marker)
        expect(self.loc("[data-probe]")).to_have_count(0)
        check_layout(self.page)

    def settings(self):
        self.goto("settings")
        trigger = self.loc(".settings [data-language]")
        trigger.press("Enter")
        picker = self.loc("#language-picker")
        expect(picker.locator("[name=language]:checked")).to_be_focused()
        picker.get_by_role("radio", name="English").check()
        self.page.keyboard.press("Escape")
        expect(trigger).to_be_focused()
        expect(self.loc("html")).to_have_attribute("lang", "zh-CN")
        self.action("theme", "dark")
        expect(self.loc("html")).to_have_attribute("data-dark", "true")
        self.page.reload(wait_until="networkidle")
        expect(self.loc(".settings [data-id=dark]")).to_have_attribute("aria-pressed", "true")
        self.action("theme", "light")
        expect(self.loc("html")).to_have_attribute("data-dark", "false")
        self.loc("[data-do=view-audit]").press("Enter")
        expect(self.loc("#sheet-title")).to_have_text("最近的管理操作")
        expect(self.loc(".sheet-body")).to_contain_text("登录")
        check_layout(self.page)
        self.escape()
        expect(self.loc("[data-do=view-audit]")).to_be_focused()
        self.shot("settings")

    def updates(self):
        current = "v2.1.0"
        new = "v2.2.0"
        revision = self.api("state")["revision"]
        info = dict(current=current, supported=True, index="offline", available=True, connected=True,
                    host=dict(mode="native", phase="idle", version=current, source="offline"),
                    settings=dict(checked_at="2026-01-02T00:00:00Z", automatic=False, revision=1,
                                  release=dict(tag_name=new, body=SERVICE)))
        self.mock["GET", "/api/v2/updates"] = info
        self.mock["POST", "/api/v2/updates/check"] = info
        preview = dict(action="upgrade", current=current, version=new, revision=revision)
        self.mock["POST", "/api/v2/updates/preview"] = dict(**preview, ticket="fake")
        self.goto("settings")
        self.action("page", "updates")
        expect(self.loc("main h1")).to_have_text("更新中心")
        expect(self.loc("main")).to_be_focused()
        self.action("updates-check")
        expect(self.loc("#toast.visible[role=status]")).to_contain_text("发现新版本")
        expect(self.loc("#updates")).to_have_attribute("aria-busy", "false")
        self.click(".up-notes summary")
        expect(self.loc(".up-notes pre")).to_have_text(SERVICE)
        expect(self.loc("[data-probe]")).to_have_count(0)
        self.shot("updates")
        button = self.loc("[data-do=updates-preview]")
        button.press("Enter")
        expect(self.field("confirm")).to_be_visible()
        expect(self.field("password")).to_have_count(0)
        expect(self.loc("#sheet")).to_contain_text("切换前自动备份")
        expect(self.loc("#sheet")).to_contain_text(new)
        check_layout(self.page)
        self.click(SUBMIT)
        expect(self.loc("#sheet-error[role=alert]")).to_contain_text("请确认版本和影响范围")
        self.escape()
        expect(button).to_be_focused()
        assert self.posts == [("/api/v2/updates/check", {}), ("/api/v2/updates/preview", preview)]

    def primary(self):
        state = self.api("state")
        item = next(n for n in state["catalog"]["nodes"] if n["id"] == "a")
        ipv6 = "2001:db8:1abc:2def:3bbb:4999:5444:6888"
        item.update(primary_ipv4="192.0.2.99", primary_ipv6=ipv6, address="edge.example.test",
                    reachable_from={"b": "ix.example.test"}, egress_ip="10.0.0.1")
        current = next(n for n in state["nodes"] if n["id"] == "a")
        current.update(online=True, enrolled=True, resources=dict(
            sampled_at=datetime.now(timezone.utc).isoformat(),
            primary=dict(ipv4=dict(selected="192.0.2.5", candidates=["192.0.2.5", "192.0.2.7"], fallback=True),
                         ipv6=dict(selected=ipv6, candidates=[ipv6]))))
        self.mock["GET", "/api/v2/state"] = state
        self.mock["POST", "/api/v2/plans"] = {"id": "test", "plan": {"changes": ["更新目录"]}}
        self.page.reload(wait_until="networkidle")
        self.goto("resources")
        self.action("inspect-nodes", "a")
        expect(self.loc("#sheet-title")).to_have_text(NAME)
        expect(self.loc("#sheet")).to_contain_text("临时回退，等待 192.0.2.99 恢复")
        self.action("edit-nodes", "a", "#sheet")
        self.click("#primary-settings summary")
        expect(self.field("primary_ipv4")).to_have_value(item["primary_ipv4"])
        expect(self.field("primary_ipv6")).to_have_value(ipv6)
        expect(self.loc("[data-primary-state=ipv4]")).to_contain_text("192.0.2.5")
        self.loc("#primary-settings").scroll_into_view_if_needed()
        check_layout(self.page)
        self.shot("primary")
        self.field("primary_ipv4").select_option("192.0.2.7")
        self.field("primary_ipv6").select_option("custom")
        self.field("primary_ipv6_manual").fill("2001:db8::3")
        expect(self.loc("[data-primary-apply=ipv6]")).to_be_hidden()
        self.loc(SUBMIT).press("Enter")
        expect(self.loc("#sheet-title")).to_have_text("变更预览")
        for address in ("192.0.2.7", "2001:db8::3"):
            expect(self.loc(".preview-title")).to_contain_text(address)
        [(path, draft)] = self.posts
        assert path == "/api/v2/plans" and draft["revision"] == state["revision"]
        node = next(n for n in draft["catalog"]["nodes"] if n["id"] == "a")
        assert (node["primary_ipv4"], node["primary_ipv6"]) == ("192.0.2.7", "2001:db8::3")
        for key in ("address", "bind", "egress_ip", "reachable_from"):
            assert node[key] == item[key], key
        self.page.keyboard.press("Escape")
        expect(self.loc(SUBMIT)).to_be_focused()
        expect(self.field("primary_ipv6_manual")).to_have_value("2001:db8::3")
        self.click("[data-primary-apply=ipv4]")
        expect(self.field("address")).to_have_value("192.0.2.7")
        expect(self.field("address")).to_be_focused()
        expect(self.field("reach_b")).to_have_value("ix.example.test")
        self.escape()

    def onboarding(self):
        self.goto("resources")
        path = "/api/v2/onboarding/a"
        info = dict(id="a", catalog=self.api("state")["revision"], review="1",
                    phase="new", fingerprint="a"*64, version="v2.1.0")
        token = "SYNTHETIC_TOKEN_TEST_ONLY"
        self.mock["GET", path] = info
        self.mock["POST", path] = dict(info, phase="pending", review="2", token=token)
        self.mock["GET", "/api/v2/releases"] = []
        trigger = self.loc("main [data-do=enroll][data-id=a]")
        trigger.press("Enter")
        expect(self.field("manager")).to_be_focused()
        expect(self.field("manager")).to_have_value("")
        expect(self.field("source")).to_have_value("auto")
        expect(self.field("deploy")).to_have_value("native")
        expect(self.loc("[data-id=join-recipe]")).to_be_disabled()
        expect(self.loc("#join-token")).to_have_count(0)
        assert not self.posts
        self.field("manager").fill(self.origin)
        self.field("localTunnel").check()
        if not self.field("source").is_visible():
            self.loc("#join-files > summary").click()
        self.field("source").select_option("mirror")
        self.field("mirrorRoot").fill("https://mirror.test/releases")
        self.field("manifest").fill("c"*64)
        self.action("join-issue", scope="#sheet")
        expect(self.loc("#join-token")).to_have_value(token)
        assert self.posts == [(path, dict(action="issue", review="1"))]
        info.update(phase="pending", review="2")
        expect(self.loc("#join-progress")).to_contain_text("等待登记")
        expect(self.loc("#sheet-title")).to_have_text(NAME + " · 安装与接入")
        for selector in ("#join-recipe", "#join-linux", "#join-docker"):
            command = self.loc(selector).input_value()
            assert token not in command and self.origin in command and info["fingerprint"] in command
        recipe = self.loc("#join-recipe")
        assert "join-node.sh native" in recipe.input_value()
        self.field("deploy").select_option("compose")
        assert "docker --compose" in recipe.input_value()
        self.field("deploy").select_option("native")
        if not self.field("withDrivers").is_visible():
            self.loc("#join-files > summary").click()
        self.field("withDrivers").check()
        assert "--drivers" in recipe.input_value() and "github.com" not in recipe.input_value()
        check_layout(self.page)
        # The enrollment credential stays out of screenshots.
        self.loc("#join-secret").evaluate("host=>host.hidden=true")
        self.shot("onboarding")
        self.loc("#join-secret").evaluate("host=>host.hidden=false")
        self.field("manager").fill("http://127.0.0.1")
        expect(recipe).to_have_count(0)
        expect(self.loc("#join-command")).to_contain_text("https://")
        self.escape()
        expect(trigger).to_be_focused()
        self.goto("maintenance")
        self.action("enroll", "a")
        expect(self.loc("#join-progress")).to_contain_text("等待登记")
        expect(self.loc("#join-token")).to_have_count(0)
        expect(self.loc("[name=invalidate]")).to_be_visible()
        assert len(self.posts) == 1
        self.escape()

    def handoff(self):
        self.goto("handoff")
        info = self.api("handoff")
        expect(self.loc("#handoff-pin")).to_have_value(info["fingerprint"])
        trigger = self.loc("[data-do=handoff-start]")
        trigger.press("Enter")
        expect(self.field("origin")).to_be_focused()
        self.field("target").fill("127.0.0.1:19981")
        self.click("#sheet summary")
        self.field("listen").fill("127.0.0.1:19980")
        self.field("ready").check()
        self.mock["GET", "/api/v2/handoff"] = dict(info, revision=info["revision"]+1)
        self.click(SUBMIT)
        expect(self.loc("#sheet-error[role=alert]")).to_contain_text("源信息已变化")
        expect(self.loc("#handoff-receive")).to_have_count(0)
        self.mock.clear()
        self.loc(SUBMIT).press("Enter")
        expect(self.loc("#handoff-receive")).to_be_visible()
        args = shlex.split(self.loc("#handoff-receive").input_value().splitlines()[-1])
        assert args[:3] == ["hopaxis", "handoff", "receive"] and "--retire-source" in args
        assert args[args.index("--fingerprint")+1] == info["fingerprint"]
        assert args[args.index("--revision")+1] == str(info["revision"])
        assert "hopaxis controller" in self.loc("#handoff-start").input_value()
        assert "--target '127.0.0.1:19981'" in self.loc("#handoff-relay").input_value()
        assert not self.posts
        expect(self.loc("#sheet-title")).to_be_focused()
        check_layout(self.page)
        self.shot("handoff")
        self.page.keyboard.press("Escape")
        expect(self.field("target")).to_have_value("127.0.0.1:19981")
        expect(self.loc(SUBMIT)).to_be_focused()
        self.escape()
        expect(trigger).to_be_focused()

    def groups(self):
        self.goto("groups")
        previous = self.api("state")["revision"]
        self.loc("[data-do=group-new]").press("Enter")
        expect(self.field("name")).to_be_focused()
        self.field("name").fill(GROUP)
        self.click(SUBMIT)
        expect(self.loc("#sheet-error[role=alert]")).to_contain_text("请输入名称并选择")
        assert not self.posts
        for node in ("a", "b"):
            self.field("group_node").select_option(node)
        self.loc("[data-do=group-up]").press("Enter")
        expect(self.loc("[data-do=group-down]")).to_be_focused()
        self.loc(SUBMIT).press("Enter")
        expect(self.loc("#sheet-title")).to_have_text("变更预览")
        expect(self.loc(".preview-title h3")).to_have_text(GROUP)
        expect(self.loc(".group-review")).to_contain_text("生效顺序 · 节点管理 → " + NAME)
        expect(self.loc("[data-probe]")).to_have_count(0)
        check_layout(self.page)
        self.shot("group-preview")
        self.page.keyboard.press("Escape")
        expect(self.loc(SUBMIT)).to_be_focused()
        expect(self.field("name")).to_have_value(GROUP)
        expect(self.loc("#group-order .group-node").first).to_contain_text("节点管理")
        assert self.api("state")["revision"] == previous
        self.page.keyboard.press("Enter")
        expect(self.loc("#sheet-title")).to_have_text("变更预览")
        self.loc(SUBMIT).press("Enter")
        expect(self.loc(".job-result[data-state=succeeded]")).to_contain_text(GROUP)
        expect(self.loc("#change-status[role=status]")).to_contain_text("配置已保存")
        expect(self.loc(".group-info")).to_contain_text("未采集")
        saved = self.api("state")
        group, = saved["catalog"]["entry_groups"]
        assert saved["revision"] == previous + 1
        assert group["name"] == GROUP and group["nodes"] == ["b", "a"]
        assert saved["jobs"][0]["status"] == "succeeded"
        self.shot("group-result")
        self.page.reload(wait_until="networkidle")
        expect(self.loc(".job-result [data-do=job-details]")).to_have_attribute("data-id", saved["jobs"][0]["id"])
        self.action("dismiss-result", scope=".job-result")
        expect(self.loc("#change-status")).to_be_empty()
        self.click(".group-info")
        expect(self.loc("#sheet-title")).to_have_text(GROUP)
        expect(self.loc(".group-node").first).to_contain_text("节点管理")
        expect(self.loc("#group-dns")).to_contain_text("动态 DNS · 0 条记录")
        check_layout(self.page)
        self.escape()
        self.action("group-reuse")
        expect(self.field("entry_group")).to_have_value(group["id"])
        self.escape()

    def traffic(self):
        state = self.api("state")
        day = datetime.now(timezone.utc).date().isoformat()
        mib = 1024 ** 2
        state["catalog"]["services"] = [dict(id="svc", name=SERVICE, template_id="t", warn_bytes=3*mib)]
        state["catalog"]["templates"] = [dict(id="t", name="测试模板", meter=True, driver="native",
                                                entry_group="east", paths=[dict(entry="a"), dict(entry="b")])]
        state["catalog"]["entry_groups"] = [dict(id="east", name=GROUP, nodes=["a", "b"])]
        state["usage"] = [
            dict(role="entry", node_id="a", service_id="svc", day=day, rx=mib, tx=mib, incomplete=True),
            dict(role="entry", node_id="b", service_id="svc", day=day, rx=0, tx=mib),
            dict(role="host", node_id="a", day=day, rx=10*mib, tx=20*mib),
            dict(role="transit", node_id="b", listener_id="l-ix", day=day, rx=4*mib, tx=mib),
        ]
        self.mock["GET", "/api/v2/state"] = state
        self.page.reload(wait_until="networkidle")
        self.goto("traffic")
        expect(self.loc(".volume h2")).to_have_text("30 MiB")
        expect(self.loc(".traffic")).to_contain_text("请勿与入口流量相加")
        self.action("scope", "entry")
        expect(self.loc(".traffic")).to_contain_text("已达到月用量预警值，转发仍在继续。" + SERVICE)
        expect(self.loc(".volume h2")).to_have_text("≥ 3 MiB")
        expect(self.loc(".volume")).to_contain_text("数据有缺口")
        expect(self.loc(".usage-rows")).to_contain_text(NAME)
        expect(self.loc(".usage-rows")).to_contain_text(SERVICE)
        expect(self.loc("[data-probe]")).to_have_count(0)
        self.loc(".volume").scroll_into_view_if_needed()
        check_layout(self.page)
        self.shot("traffic")
        self.loc("[data-filter=nodeFilter]").select_option("b")
        expect(self.loc(".volume h2")).to_have_text("1 MiB")
        expect(self.loc(".volume")).not_to_contain_text("数据有缺口")
        self.action("scope", "transit")
        expect(self.loc(".volume h2")).to_have_text("5 MiB")
        expect(self.loc(".traffic")).to_contain_text("多个入口共用时只计一次")
        self.goto("groups")
        expect(self.loc(".group-info")).to_contain_text("≥ 3 MiB")
        expect(self.loc(".group-list")).to_contain_text("≥ 表示上报有缺口")
        self.click(".group-info")
        expect(self.loc(".group-ref")).to_contain_text(SERVICE)
        expect(self.loc(".group-node").first).to_contain_text("≥ 2 MiB")
        expect(self.loc(".group-node").last).to_contain_text("1 MiB")
        check_layout(self.page)
        self.escape()

    def speed(self):
        state = self.api("state")
        for node in state["nodes"]:
            node.update(online=True, enrolled=True, resources=dict(speed_v2=True, chain=True, probe_port=21012))
        state["catalog"]["services"] = [dict(id="svc", name=SERVICE, template_id="t")]
        state["plan"] = dict(
            listeners=[dict(id=k, node_id=k, port=21001) for k in ("a", "b")],
            routes=[dict(service_id="svc", entry="a", port=21001, listener_ids=["a", "b"], via=["[::1]:21001"])],
        )
        self.mock["GET", "/api/v2/state"] = state
        self.mock["GET", "/api/v2/observe/latency"] = dict(minutes=0, series=[], segments=[])
        self.page.reload(wait_until="networkidle")
        self.goto("observe")
        expect(self.loc("#observe-chart")).to_be_visible()
        self.action("observe-view", "speed")
        expect(self.loc("#observe-results")).to_contain_text("暂无测试记录")
        self.loc("[data-observe=kind]").select_option("tcp-chain-rate")
        expect(self.loc("#observe-budget")).to_contain_text("双向合计 16 MiB")
        self.loc("[data-observe=load]").select_option("custom")
        expect(self.loc("[data-observe=load]")).to_be_focused()
        self.loc("[data-observe=seconds]").select_option("3")
        rate = self.loc("[data-observe=mbps]")
        rate.fill("500")
        button = self.loc("[data-do=observe-run]")
        expect(button).to_be_disabled()
        expect(self.loc("#observe-budget")).to_contain_text("每方向最多 128 MiB")
        rate.fill("8")
        budget = "每方向目标 3 秒 · 8 Mbit/s · 每方向 2.86 MiB · 1 段双向合计 5.72 MiB"
        expect(self.loc("#observe-budget[aria-live=polite]")).to_contain_text(budget)
        expect(button).to_be_enabled()
        button.press("Enter")
        expect(self.loc("#sheet")).to_contain_text(budget)
        expect(self.loc("#sheet")).to_contain_text("可能影响其他连接并计入主机用量")
        self.shot("budget")
        try:
            check_layout(self.page)
        finally:
            self.escape()
            expect(button).to_be_focused()
            assert not self.posts
            self.loc("[data-observe=route]").evaluate("el => el.scrollIntoView({block:'center'})")

    def names(self):
        self.goto("settings")
        self.click(".settings [data-language]")
        self.loc("#language-picker").get_by_role("radio", name="English").check()
        self.click("#language-picker button[type=submit]")
        expect(self.loc("html")).to_have_attribute("lang", "en")
        expect(self.loc(".settings")).to_contain_text("Backup and recovery")
        self.goto("resources")
        expect(self.loc(".inventory-body[data-id=a] h3")).to_have_text(NAME)
        expect(self.loc(".inventory-body[data-id=b] h3")).to_have_text("节点管理")
        self.action("inspect-nodes", "b")
        expect(self.loc("#sheet-title")).to_have_text("节点管理")
        self.escape()
        self.goto("groups")
        expect(self.loc(".group-info strong")).to_have_text(GROUP)
        self.click(".group-info")
        expect(self.loc("#sheet-title")).to_have_text(GROUP)
        expect(self.loc(".group-node").first).to_contain_text("节点管理")
        expect(self.loc("[data-probe]")).to_have_count(0)
        check_layout(self.page)
        self.shot("names")
        self.escape()

    def menu_focus(self):
        self.goto("apps")
        expect(self.loc("#apps-search")).to_be_visible()
        trigger = self.loc("[data-do=apps-menu]")
        trigger.press("Enter")
        expect(self.loc("#sheet-title")).to_have_text("菜单偏好")
        self.loc(SUBMIT).press("Enter")
        expect(self.loc("#toast.visible[role=status]")).to_contain_text("菜单已保存")
        expect(self.loc("#apps-search")).to_be_visible()
        expect(trigger).to_be_focused(timeout=1000)

    def traffic_focus(self, action, value):
        self.goto("traffic")
        button = self.loc(f"[data-do={action}][data-id={value}]")
        button.press("Enter")
        expect(button).to_have_attribute("aria-pressed", "true")
        expect(button).to_be_focused(timeout=1000)

    def filter_focus(self):
        self.goto("traffic")
        node = self.loc("[data-filter=nodeFilter]")
        node.focus()
        node.select_option("b")
        expect(node).to_have_value("b")
        expect(node).to_be_focused(timeout=1000)


def exercise(args, browser, engine, width):
    label = f"{engine}-{width}"
    mobile = width < 1000
    passed, failed = [], []
    with controller(args.binary) as (origin, password), contextlib.closing(browser.new_context(
        locale="zh-CN", viewport={"width": width, "height": HEIGHT[width]},
        is_mobile=mobile, has_touch=mobile, reduced_motion="reduce", color_scheme="light",
        service_workers="block", ignore_https_errors=True,
    )) as context:
        page = context.new_page()
        c = Console(page, origin, label, args.screenshots)
        c.seed(password)

        def case(name, test, *params):
            c.posts.clear()
            try:
                test(*params)
                assert not c.errors, c.errors
            except Exception:
                failed.append(name)
                c.failed(name)
            else:
                passed.append(name)
            finally:
                # Keep synthetic GET state out of subsequent workflows.
                if c.mock or name in failed:
                    page.goto("about:blank")
                    c.mock.clear()
                    c.errors.clear()
                    c.load("more")

        case("light", c.light)
        case("apps", c.apps)
        if "apps" in failed:
            # Still check all the modules if the app center UI broke.
            data = c.api("apps")
            if data.get("hidden"):
                data = c.api("apps", dict(action="menu", revision=data["revision"], hidden=[]))
            c.api("apps", dict(action="full", revision=data["revision"]))
        page.goto("about:blank")
        c.load("more")
        case("menu", c.menu, set(ALL_PAGES))
        for key in ALL_PAGES:
            case("page-" + key, c.module, key)
        case("scope_focus", c.traffic_focus, "scope", "entry")
        case("period_focus", c.traffic_focus, "period", "week")
        case("filter_focus", c.filter_focus)
        for test in (c.settings, c.updates, c.primary, c.onboarding, c.handoff, c.groups,
                     c.traffic, c.speed, c.menu_focus, c.names):
            case(test.__name__, test)
        print(f"{label} {browser.version} PASS {len(passed)} / {len(passed)+len(failed)} "
              f"FAIL {failed}\n  PASS {' '.join(passed)}", flush=True)
        return len(failed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True, help="本地构建的 HopAxis 程序")
    parser.add_argument("--browser", choices=("chromium", "webkit", "both"), default="both")
    parser.add_argument("--width", type=int, choices=HEIGHT, help="默认遍历全部尺寸")
    parser.add_argument("--screenshots", action="store_true", help="保存截图到 bin/next/test-30")
    args = parser.parse_args()
    args.binary = args.binary.resolve(strict=True)
    OUT.mkdir(parents=True, exist_ok=True)
    os.environ["TMPDIR"] = str(OUT)
    expect.set_options(timeout=3500)
    failures = 0
    with sync_playwright() as pw:
        for engine in (("chromium", "webkit") if args.browser == "both" else (args.browser,)):
            with contextlib.closing(launch(pw, engine)) as browser:
                for width in ([args.width] if args.width else HEIGHT):
                    failures += exercise(args, browser, engine, width)
    if failures:
        raise SystemExit(f"{failures} 项未通过")


if __name__ == "__main__":
    main()
