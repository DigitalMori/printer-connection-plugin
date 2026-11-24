from typing import Any, Dict, List

from app.core.i18n import N_
from app.core.plugin_contracts import BasePlugin

PERMISSION = "label_printer:use"
PAGE_SLUG = "labels"
BRIDGE_ORIGIN = "http://127.0.0.1:9180"  # must match BRIDGE in templates/label_printer.jinja2


class LabelPrinterPlugin(BasePlugin):
    """Back-office label printing.

    The plugin is declarative only: it contributes a permission, a page and a sidebar entry. All the
    printing logic (barcode rendering, ZPL/BPL-Z generation, WebUSB, browser print) runs in the
    operator's local browser, so the printer is the one connected to *that* machine, not the server.
    """

    id = "label_printer"
    name = "Label Printer"
    version = "1.3.2"
    description = "Prints product labels (EAN-13 / Code 128 / QR) on a thermal label printer connected to the local browser."
    author = "ZenShop"

    def get_permissions(self) -> List[Dict[str, str]]:
        return [{"code": PERMISSION, "description": N_("Print product labels")}]

    def get_backoffice_pages(self) -> List[Dict[str, Any]]:
        return [
            {
                "slug": PAGE_SLUG,
                "template": "label_printer/templates/label_printer.jinja2",
                "permission": PERMISSION,
                "active_view": "label_printer",
                # The page calls the print bridge on this computer (ZenShop adds it to connect-src).
                "loopback_origins": [BRIDGE_ORIGIN],
            }
        ]

    def get_navigation_items(self) -> List[Dict[str, str]]:
        return [
            {
                "title": N_("Label printer"),
                "url": "/backoffice/plugins/label_printer/" + PAGE_SLUG,
                "icon": "ti ti-printer",
                "active_view": "label_printer",
                "permission": PERMISSION,
            }
        ]
