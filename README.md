# Label Printer: plugin ZenShop + bridge di stampa

Voce "Stampa etichette" nel menu del backoffice. La logica di stampa gira nel **browser locale**; ZenShop non contiene nulla di specifico per le stampanti.

| Connessione | Come funziona | Requisiti |
|---|---|---|
| **Stampante di rete (bridge)** | ZPL/BPL-Z via TCP 9100, come LSMS | `printbridge` avviato sul PC del negozio |
| USB diretta | ZPL/BPL-Z via WebUSB | Chrome/Edge/Chromium |
| Stampante di sistema | Finestra di stampa del browser | Qualsiasi browser |

## Plugin (`label_printer/`)
Firma e pacchetto (dalla cartella di ZenShop/GPMotoshop):

    .venv/bin/python manage.py plugins sign ~/Documenti/Progetti/printer-connection-plugin/label_printer --key ~/plugin_signing_key.pem
    cd ~/Documenti/Progetti/printer-connection-plugin
    python3 -c 'import zipfile,pathlib; z=zipfile.ZipFile("label_printer.zip","w",zipfile.ZIP_DEFLATED); [z.write(p) for p in sorted(pathlib.Path("label_printer").rglob("*")) if p.is_file() and "__pycache__" not in p.parts]; z.close()'

Poi Backoffice → Plugin → carica `label_printer.zip`. Per prove locali: `./install.sh /percorso/a/ZenShop`.

## Bridge (`bridge/`, Go)
Build per Linux, macOS e Windows su x86_64 e ARM64 (tutto in `dist/`):

    cd bridge && ./build.sh 1.0.0

Installazione sul PC del negozio (file in `dist/`):
- **Linux**: vedi le istruzioni in `printbridge.service` (servizio utente systemd).
- **macOS**: vedi le istruzioni in `com.zenshop.printbridge.plist` (LaunchAgent).
- **Windows**: `powershell -ExecutionPolicy Bypass -File install-windows.ps1` (si avvia al login).

Configurazione: al primo avvio viene creato `config.json` nella cartella di configurazione utente
(`~/.config/zenshop-printbridge/` su Linux, `~/Library/Application Support/zenshop-printbridge/` su macOS,
`%AppData%\zenshop-printbridge\` su Windows). `allowed_origins` contiene gli origin del backoffice
autorizzati (default: `https://www.gpmotoshop.com`, `https://gpmotoshop.com`). Le stampanti si aggiungono
dalla finestra del bridge (`http://127.0.0.1:9180`).

### Perché una finestra popup
La CSP del backoffice permette chiamate solo al sito stesso e la sandbox dei plugin non consente di
estenderla. Il plugin apre quindi la pagina del bridge in un popup (una navigazione, non una chiamata) e
le due finestre comunicano con `postMessage`, verificando reciprocamente l'origin.

### Sicurezza
- Ascolta solo su loopback (`127.0.0.1`); rifiuta Host estranei (DNS rebinding).
- API utilizzabile solo dalla pagina del bridge (header dedicato + controllo Origin).
- Accetta messaggi solo dagli origin in `allowed_origins`.
- Invia solo a stampanti salvate nella configurazione, solo su IP privati della LAN, solo payload ZPL.

## Limiti noti
- macOS/Windows: eseguibili non firmati → avviso Gatekeeper/SmartScreen al primo avvio.
- Il popup del bridge deve restare aperto (anche ridotto a icona) mentre si stampa.
- Le taglie (size rows) non compaiono nella ricerca: usare l'inserimento manuale.
