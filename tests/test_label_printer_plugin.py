"""Label Printer plugin: declared page/navigation, the page served by the ZenShop core and its static assets.

Run from a ZenShop checkout (it needs ZenShop's conftest and database fixtures):
install the plugin as app/plugins/label_printer (./install.sh /path/to/ZenShop), copy this file into
ZenShop/tests/ and run pytest.
"""

import json
import re
import sys
from pathlib import Path

import pytest
from fastapi.testclient import TestClient

from app.core.plugins import plugin_manager
from app.main import app
from tests.conftest import ADMIN_HEADERS

client = TestClient(app)
PAGE_URL = "/backoffice/plugins/label_printer/labels"
STATIC_URL = "/plugins/label_printer/static"
BRIDGE = "http://127.0.0.1:9180"


def _plugin_dir() -> Path:
    plugin = plugin_manager.get_plugin("label_printer")
    return Path(sys.modules[type(plugin).__module__].__file__).resolve().parent


@pytest.fixture
def enabled(monkeypatch):
    monkeypatch.setattr(plugin_manager.registry, "is_enabled", lambda plugin_id, session=None: True)
    monkeypatch.setitem(plugin_manager._enabled_cache, "label_printer", True)


def test_declared_page_and_navigation_match():
    plugin = plugin_manager.get_plugin("label_printer")
    assert plugin is not None, "install the plugin in ZenShop first"
    (page,) = plugin.get_backoffice_pages()
    (nav,) = plugin.get_navigation_items()
    assert nav["url"] == f"/backoffice/plugins/label_printer/{page['slug']}"
    assert nav["permission"] == page["permission"]
    assert page["loopback_origins"] == [BRIDGE]


def test_page_is_served_with_the_bridge_in_connect_src(enabled):
    res = client.get(PAGE_URL, headers=ADMIN_HEADERS)
    assert res.status_code == 200, res.text[:300]
    connect_src = re.search(r"connect-src ([^;]*)", res.headers["content-security-policy"]).group(1)
    assert BRIDGE in connect_src.split()
    assert 'id="lpPrint"' in res.text


def test_page_loads_static_assets_and_translated_messages(enabled):
    html = client.get(PAGE_URL, headers=ADMIN_HEADERS).text
    for name in ("engine.js", "labels.js"):
        assert f'src="{STATIC_URL}/{name}' in html
    assert f'href="{STATIC_URL}/labels.css' in html
    assert "LabelEngine" not in html, "the scripts must come from static/, not inline"
    raw = re.search(r'<script type="application/json" id="lpMessages">(.*?)</script>', html, re.S).group(1)
    messages = json.loads(raw)
    assert messages["page"]["sent"] and messages["engine"]["noCode"]


def test_messages_cover_every_key_the_scripts_use(enabled):
    html = client.get(PAGE_URL, headers=ADMIN_HEADERS).text
    messages = json.loads(re.search(r'id="lpMessages">(.*?)</script>', html, re.S).group(1))
    script = (_plugin_dir() / "static" / "labels.js").read_text("utf-8")
    used = set(re.findall(r"\bM\.(\w+)", script))
    assert used <= set(messages["page"]), used - set(messages["page"])
    engine = (_plugin_dir() / "static" / "engine.js").read_text("utf-8")
    defaults = set(re.findall(r"^\s{4}(\w+):", engine.split("const messages = {", 1)[1].split("};", 1)[0], re.M))
    assert defaults == set(messages["engine"])


@pytest.mark.parametrize("name, media_type", [
    ("engine.js", "text/javascript"),
    ("labels.js", "text/javascript"),
    ("labels.css", "text/css"),
])
def test_static_assets_are_served_by_the_core(enabled, name, media_type):
    res = client.get(f"{STATIC_URL}/{name}")
    assert res.status_code == 200
    assert res.headers["content-type"].startswith(media_type)
    assert res.content == (_plugin_dir() / "static" / name).read_bytes()


def test_disabled_plugin_hides_page_and_assets(monkeypatch):
    monkeypatch.setattr(plugin_manager.registry, "is_enabled", lambda plugin_id, session=None: False)
    monkeypatch.setattr(plugin_manager, "is_enabled", lambda plugin_id, session=None: False)
    assert client.get(PAGE_URL, headers=ADMIN_HEADERS).status_code == 404
    assert client.get(f"{STATIC_URL}/labels.js").status_code == 404


def test_italian_catalog_translates_every_message():
    from app.core.i18n import get_translator

    catalog = json.loads((_plugin_dir() / "locales/it.json").read_text("utf-8"))
    translate = get_translator("it")
    assert all(translate(msgid) == msgstr for msgid, msgstr in catalog.items())
