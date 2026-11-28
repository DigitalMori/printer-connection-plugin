# Label Printer: plugin ZenShop + bridge di stampa

Voce "Stampa etichette" nel menu del backoffice. La logica di stampa gira nel **browser locale**; ZenShop non contiene nulla di specifico per le stampanti.

| Connessione | Come funziona | Requisiti |
|---|---|---|
| **Stampante di rete (bridge)** | ZPL/BPL-Z via TCP 9100, come LSMS | `printbridge` avviato sul PC del negozio |
| **Stampante USB (bridge)** | ZPL/BPL-Z come lavoro RAW nella coda di stampa del sistema | `printbridge` + stampante installata nel sistema |
| USB diretta | ZPL/BPL-Z via WebUSB | Chrome/Edge/Chromium |
| Stampante di sistema | Finestra di stampa del browser | Qualsiasi browser |

## Installazione del plugin dal Workshop (consigliata)
In ZenShop: Backoffice → **Plugin** → **Workshop**, cerca **Label Printer**, installalo e abilitalo. Il Workshop
ufficiale è già configurato nel core: non serve nessuna chiave. Permesso: `label_printer:use`.

## Release
A ogni push su `main`, [.github/workflows/release.yml](.github/workflows/release.yml) legge `version` in
`label_printer/plugin.py`: se il tag `vX.Y.Z` non esiste ancora, compila il bridge per tutti i sistemi,
firma e impacchetta il plugin, crea il tag e pubblica la release (con `SHA256SUMS`). Se esiste già, non fa nulla.

Per pubblicare: aumenta `version = "X.Y.Z"` in `label_printer/plugin.py` (e il `?v=` degli asset in
`label_printer/templates/label_printer.jinja2`), fai commit e push su `main`. **Non creare il tag a mano**: lo crea
il workflow, e se esiste già salta la release.
Il workflow si può anche avviare a mano dalla tab Actions ("Run workflow").

Configurazione del repository GitHub (una volta sola):
- secret `PLUGIN_SIGNING_KEY`: contenuto di `~/plugin_signing_key.pem` (chiave privata Ed25519);
- variabile `PLUGIN_PUBLIC_KEY` (facoltativa): la chiave pubblica in esadecimale, per bloccare release firmate con la chiave sbagliata.

### Pubblicazione sul Workshop
Il Workshop pubblica direttamente da questo repository (firma formato 4: repository + commit, nessuna chiave autore).
- Una sola volta: nella dashboard del Workshop collega GitHub e questo repository, cartella del plugin
  `label_printer`, id `label_printer`.
- Dopo ogni release: importa il tag `vX.Y.Z` creato dal workflow. Il Workshop lo fissa al commit, impacchetta solo
  `label_printer/` (bridge, packaging e test restano fuori; `signature.sig` viene ignorato) e lo manda in revisione.

## Plugin (`label_printer/`)
JavaScript e CSS della pagina sono file in `label_printer/static/` (`engine.js`, `labels.js`, `labels.css`), serviti
dal core su `/plugins/label_printer/static/...` solo con il plugin abilitato: nessuno script inline. I testi tradotti
arrivano agli script da un blocco JSON (`#lpMessages`) nel template. Nessuna dipendenza Python (nessun `requirements.txt`).

Installazione manuale (zip firmato, per negozi senza Workshop). Firma e pacchetto in locale (serve `pip install cryptography`, non serve ZenShop):

    python3 tools/plugin_package.py sign label_printer --key ~/plugin_signing_key.pem
    python3 tools/plugin_package.py pack label_printer label_printer.zip

Poi Backoffice → Plugin → carica `label_printer.zip`. Per prove locali: `./install.sh /percorso/a/ZenShop`.

Test: installa il plugin con `./install.sh /percorso/a/ZenShop`, copia `tests/test_label_printer_plugin.py` in
`ZenShop/tests/` ed esegui pytest (con `ENVIRONMENT=development`).

## Bridge (`bridge/`, Go)
Programma che resta in background con un'icona nella barra di stato (barra dei menu su macOS, area di
notifica su Windows). Il menu dell'icona ha **Impostazioni…** (stampanti e siti autorizzati, in una finestra del programma),
**Avvia all'accesso** (attivo dopo l'installazione) ed **Esci**. Se lo si avvia una seconda volta apre
solo le impostazioni. La finestra usa il motore web del sistema: WebView2 su Windows, WKWebView su macOS,
WebKitGTK 4.1 su Linux. Il log è in `printbridge.log`, nella stessa cartella di `config.json`.

### Installazione (file della release)
| Sistema | File | Note |
|---|---|---|
| Windows x64 / ARM | `ZenShopPrintBridge-X.Y.Z-windows-x64-setup.exe` / `…-arm64-setup.exe` | Non servono permessi di amministratore. Alla fine avvia il bridge. Disinstallazione da Impostazioni → App. |
| macOS (Apple Silicon e Intel) | `ZenShopPrintBridge-X.Y.Z-macos-universal.dmg` | Trascina l'app in Applicazioni e aprila. Non è firmata: al primo avvio macOS la blocca, quindi Impostazioni di Sistema → Privacy e sicurezza → **Apri comunque**. |
| Debian/Ubuntu | `zenshop-printbridge_X.Y.Z_amd64.deb` / `_arm64.deb` | `sudo apt install ./zenshop-printbridge_….deb`, poi avvialo dal menu delle applicazioni. |
| Fedora/openSUSE | `zenshop-printbridge-X.Y.Z-1.x86_64.rpm` / `.aarch64.rpm` | `sudo dnf install ./zenshop-printbridge-….rpm`, poi avvialo dal menu delle applicazioni. |
| Linux (binario) | `printbridge-linux-amd64` / `printbridge-linux-arm64` | Eseguibile senza installazione, anche per server: `printbridge -headless`. |
| Linux (AppImage) | `ZenShopPrintBridge-X.Y.Z-linux-x86_64.AppImage` / `…-aarch64.AppImage` | Rendilo eseguibile (`chmod +x`) e avvialo. Tienilo in una cartella fissa (es. `~/Applicazioni`): l'avvio all'accesso punta a quel file. |
| Linux (Flatpak) | `ZenShopPrintBridge-X.Y.Z-linux-x86_64.flatpak` / `…-aarch64.flatpak` | `flatpak install --user ./ZenShopPrintBridge-….flatpak` (scarica da Flathub il runtime se manca), poi avvialo dal menu delle applicazioni. |

- **Linux, librerie:** binari, AppImage, `.deb` e `.rpm` richiedono GTK 3 e WebKitGTK 4.1 (`libwebkit2gtk-4.1-0`
  su Debian/Ubuntu, `webkit2gtk4.1` su Fedora; i pacchetti li installano da soli) e glibc 2.34 o successiva.
  Il Flatpak li prende dal runtime GNOME.
- **Linux, icona di stato:** GNOME mostra l'icona solo con l'estensione "AppIndicator and KStatusNotifierItem
  Support" (già attiva su Ubuntu). Senza, il bridge funziona lo stesso: il pannello è su `http://127.0.0.1:9180`.
- **Server o terminale:** `printbridge -headless` avvia il bridge senza icona.
- **Flatpak e stampanti USB:** il bridge parla direttamente con CUPS via IPP attraverso il permesso
  `--socket=cups` (senza eseguire comandi fuori dal sandbox).
- **Disinstallare su macOS e Linux:** togli prima la spunta da "Avvia all'accesso" (oppure cancella
  `~/Library/LaunchAgents/com.zenshop.printbridge.plist` / `~/.config/autostart/zenshop-printbridge.desktop`).
  Su Windows lo fa il programma di disinstallazione.

### Build
Gli installer li produce il workflow di release: macOS su un runner Mac, Linux in un container Ubuntu 22.04
(GTK/WebKitGTK, arm64 emulato), Windows in Go puro. In locale (Windows x86_64/ARM64 e Linux per questa macchina,
in `dist/`):

    cd bridge && ./build.sh 1.2.0

- Linux come nella release (serve Docker): `packaging/linux/build-binary.sh amd64 1.2.0`
- macOS (solo su un Mac): `packaging/macos/build-app.sh 1.2.0`
- Pacchetti `.deb`/`.rpm`: [packaging/linux/nfpm.yaml](packaging/linux/nfpm.yaml) (istruzioni nel file)
- AppImage: [packaging/linux/appimage.sh](packaging/linux/appimage.sh) (serve `appimagetool`)
- Flatpak: [packaging/linux/flatpak/com.zenshop.PrintBridge.yml](packaging/linux/flatpak/com.zenshop.PrintBridge.yml) (comandi nel file)
- Installer Windows: [packaging/windows/printbridge.iss](packaging/windows/printbridge.iss) (Inno Setup 6)
- Icone: `python3 tools/make_icons.py`

Configurazione: al primo avvio viene creato `config.json` nella cartella di configurazione utente
(`~/.config/zenshop-printbridge/` su Linux, `~/Library/Application Support/zenshop-printbridge/` su macOS,
`%AppData%\zenshop-printbridge\` su Windows). `allowed_origins` contiene gli origin HTTPS del backoffice
autorizzati (vuoto di default: va aggiunto il proprio backoffice dal pannello del bridge; `http://` è
consentito solo su loopback per sviluppo locale). Le stampanti si aggiungono
dalla finestra del bridge (`http://127.0.0.1:9180`), scegliendo il collegamento **Rete** o **USB**.

### Stampanti USB
Il bridge non parla direttamente con l'USB: invia lo ZPL come lavoro grezzo (RAW) alla coda di stampa del
sistema, quindi la stampante va prima installata nel sistema operativo. Poi, nella finestra del bridge,
scegli «USB (stampante di sistema)» e selezionala dall'elenco.

- **Windows**: driver «Generic / Text Only» oppure il driver ZPL del produttore (v3). I driver v4/XPS non
  accettano dati RAW: in quel caso la stampa fallisce con un errore `StartDocPrinter`.
- **macOS**: aggiungi la stampante da Impostazioni → Stampanti; se il driver Zebra non c'è, crea una coda
  grezza da terminale: `lpadmin -p Zebra -E -v "usb://..." -m raw` (l'URI lo mostra `lpinfo -v`).
- **Linux**: serve CUPS (`lpstat` e `lp`). Stessa procedura: `lpinfo -v` per l'URI, poi
  `lpadmin -p Zebra -E -v "usb://..." -m raw`. L'utente che esegue il bridge deve poter stampare.

Il bridge invia lavori solo alle code che il sistema riporta come installate.

### Come il backoffice raggiunge il bridge
La pagina Etichette chiama il bridge direttamente dal browser (`http://127.0.0.1:9180/api/v1/...`):
- il plugin dichiara `loopback_origins: ["http://127.0.0.1:9180"]` per la sua pagina, e ZenShop aggiunge
  quell'indirizzo al `connect-src` della CSP di quella pagina soltanto (accetta solo indirizzi loopback);
- il bridge risponde (CORS) solo ai siti in **Siti autorizzati**, che si gestiscono dal pannello del bridge;
- Chrome/Edge (142+) chiedono una volta il permesso di "accedere alla rete locale": va concesso.

Le impostazioni del bridge si aprono dall'icona (Impostazioni…): per stampare non devono essere aperte.

### Sicurezza
- Ascolta solo su loopback (`127.0.0.1`); rifiuta Host estranei (DNS rebinding).
- API del pannello (`/api/...`, configurazione): solo dalla pagina del bridge (header dedicato + controllo Origin).
- API del backoffice (`/api/v1/printers`, `/api/v1/print`): solo dai siti autorizzati; non espone indirizzi
  né nomi delle code di stampa, e non permette di cambiare la configurazione.
- Invia solo a stampanti salvate nella configurazione: su IP privati della LAN o su code di stampa
  installate nel sistema; solo payload ZPL.

## Limiti noti
- macOS/Windows: installer non firmati → avviso Gatekeeper/SmartScreen al primo avvio.
- Richiede ZenShop con il supporto a `loopback_origins` per le pagine dei plugin e con il route degli asset statici
  dei plugin (`/plugins/<plugin>/static/`).
- Safari potrebbe convertire in `https` le chiamate a `127.0.0.1` (per via di `upgrade-insecure-requests`):
  usare Chrome, Edge o Firefox.
- La ricerca usa `/api/v1/products/sellable-items` (permesso `products:read`), disponibile da ZenShop con
  quella route: una voce per taglia, con il prezzo di listino (senza promozioni).
