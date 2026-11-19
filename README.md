# Label Printer — plugin ZenShop

Voce "Stampa etichette" nel menu laterale del backoffice. Tutto gira nel **browser locale** dell'operatore.

- Ricerca prodotto (API backoffice) o inserimento manuale, anteprima SVG, copie, formato in mm.
- **USB diretta** (WebUSB, Chrome/Edge/Chromium): invia ZPL/BPL-Z (stesso layout di LSMS `buildBplZ`).
- **Stampante di sistema**: finestra di stampa del browser con `@page` della dimensione dell'etichetta.
- Permesso RBAC: `label_printer:use` (assegnato all'admin all'avvio).

## Installazione
    ./install.sh /percorso/a/ZenShop   # copia in app/plugins/label_printer, poi riavvia ZenShop

## Limiti noti
- Un browser non apre socket TCP: le stampanti di rete di LSMS non sono raggiungibili senza un bridge locale.
- Linux/WebUSB: serve una regola udev per il dispositivo e che `usblp` non lo occupi (`modprobe -r usblp`).
- Le taglie (size rows) non sono ancora elencate nella ricerca: usare l'inserimento manuale.
