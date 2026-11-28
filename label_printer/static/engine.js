/* Label engine: pure functions (no DOM, no network). Served from the plugin static folder before labels.js. */
const LabelEngine = (function () {
  "use strict";

  // User-facing messages. Defaults are Italian; the page overrides them with translated strings.
  const messages = {
    badChar: "Carattere non valido per Code 128: {c}",
    width: "La larghezza etichetta deve essere compresa tra 20 e 120 mm.",
    height: "L'altezza etichetta deve essere compresa tra 15 e 200 mm.",
    copies: "Il numero di copie deve essere compreso tra 1 e 100.",
    noCode: "Manca un barcode o SKU da stampare."
  };

  // ---- text helpers -------------------------------------------------------------------------
  const ACCENTS = { "à": "a", "è": "e", "é": "e", "ì": "i", "ò": "o", "ù": "u", "À": "A", "È": "E", "É": "E", "Ì": "I", "Ò": "O", "Ù": "U", "€": "EUR", "£": "GBP", "−": "-", "–": "-", "—": "-" };
  function zplText(value, maxLength) {
    let t = String(value == null ? "" : value).replace(/[àèéìòùÀÈÉÌÒÙ€£−–—]/g, (c) => ACCENTS[c])
      .replace(/[\^~\r\n\t]/g, " ").replace(/[^\x20-\x7E]/g, "").replace(/\s+/g, " ").trim();
    if (maxLength != null && t.length > maxLength) t = t.slice(0, maxLength).trimEnd();
    return t;
  }
  const clamp = (v, min, max) => Math.min(max, Math.max(min, v));
  const formatPrice = (cents) => (cents / 100).toFixed(2).replace(".", ",") + " €";

  // ---- EAN-13 -------------------------------------------------------------------------------
  const EAN_L = ["0001101", "0011001", "0010011", "0111101", "0100011", "0110001", "0101111", "0111011", "0110111", "0001011"];
  const EAN_G = ["0100111", "0110011", "0011011", "0100001", "0011101", "0111001", "0000101", "0010001", "0001001", "0010111"];
  const EAN_R = EAN_L.map((p) => p.replace(/[01]/g, (b) => (b === "0" ? "1" : "0")));
  const EAN_PARITY = ["LLLLLL", "LLGLGG", "LLGGLG", "LLGGGL", "LGLLGG", "LGGLLG", "LGGGLL", "LGLGLG", "LGLGGL", "LGGLGL"];

  function ean13CheckDigit(d12) {
    let sum = 0;
    for (let i = 0; i < 12; i++) sum += Number(d12[i]) * (i % 2 === 0 ? 1 : 3);
    return (10 - (sum % 10)) % 10;
  }
  // Accepts 12 data digits (check digit computed) or 13 digits with a correct check digit.
  function isEan13(v) {
    if (/^\d{12}$/.test(v)) return true;
    return /^\d{13}$/.test(v) && ean13CheckDigit(v) === Number(v[12]);
  }
  function ean13Bits(v) {
    const digits = v.length === 12 ? v + ean13CheckDigit(v) : v;
    const parity = EAN_PARITY[Number(digits[0])];
    let bits = "101";
    for (let i = 0; i < 6; i++) bits += (parity[i] === "L" ? EAN_L : EAN_G)[Number(digits[i + 1])];
    bits += "01010";
    for (let i = 7; i < 13; i++) bits += EAN_R[Number(digits[i])];
    return bits + "101";
  }

  // ---- Code 128 (subset B) ------------------------------------------------------------------
  const C128 = ("212222 222122 222221 121223 121322 131222 122213 122312 132212 221213 221312 231212 112232 122132 122231 113222 " +
    "123122 123221 223211 221132 221231 213212 223112 312131 311222 321122 321221 312212 322112 322211 212123 212321 232121 111323 " +
    "131123 131321 112313 132113 132311 211313 231113 231311 112133 112331 132131 113123 113321 133121 313121 211331 231131 213113 " +
    "213311 213131 311123 311321 331121 312113 312311 332111 314111 221411 431111 111224 111422 121124 121421 141122 141221 112214 " +
    "112412 122114 122411 142112 142211 241211 221114 413111 241112 134111 111242 121142 121241 114212 124112 124211 411212 421112 " +
    "421211 212141 214121 412121 111143 111341 131141 114113 114311 411113 411311 113141 114131 311141 411131 211412 211214 211232 2331112").split(" ");
  function code128Bits(v) {
    const codes = [104];
    for (const ch of v) {
      const c = ch.charCodeAt(0) - 32;
      if (c < 0 || c > 94) throw new Error(messages.badChar.replace("{c}", ch));
      codes.push(c);
    }
    let sum = codes[0];
    for (let i = 1; i < codes.length; i++) sum += codes[i] * i;
    codes.push(sum % 103, 106);
    let bits = "", bar = true;
    for (const c of codes) {
      for (const w of C128[c]) { bits += (bar ? "1" : "0").repeat(Number(w)); bar = !bar; }
      bar = true;
    }
    return bits;
  }

  const barcodeBits = (code) => (isEan13(code) ? ean13Bits(code) : code128Bits(code));
  const barcodeModules = (code) => (isEan13(code) ? 95 : code.length * 11 + 35);

  // ---- job validation -----------------------------------------------------------------------
  function validate(label, job) {
    if (!(job.widthMm >= 20 && job.widthMm <= 120)) throw new Error(messages.width);
    if (!(job.heightMm >= 15 && job.heightMm <= 200)) throw new Error(messages.height);
    if (!Number.isInteger(job.copies) || job.copies < 1 || job.copies > 100) throw new Error(messages.copies);
    if (!String(label.code || "").trim()) throw new Error(messages.noCode);
  }
  const detailsOf = (label) => [label.variant, label.size].map((s) => (s || "").trim()).filter(Boolean).join(" | ");

  // ---- ZPL / BPL-Z (port of LSMS LabelService.buildBplZ) ------------------------------------
  function qrModules(value) {
    const n = new TextEncoder().encode(value).length;
    return n <= 14 ? 21 : n <= 26 ? 25 : n <= 42 ? 29 : 33;
  }
  function buildZpl(label, job) {
    validate(label, job);
    const dpi = job.dpi || 203, scale = dpi / 203, mm = dpi / 25.4;
    const width = Math.round(job.widthMm * mm), height = Math.round(job.heightMm * mm);
    const sc = (v) => clamp(Math.round(v * scale), 1, 10000);
    const margin = clamp(Math.round(width * 0.055), clamp(Math.round(12 * scale), 1, width), Math.max(clamp(Math.round(12 * scale), 1, width), clamp(Math.round(36 * scale), 1, width)));
    const contentWidth = width - margin * 2;
    const maxChars = (dots, fw) => (dots <= 0 ? 1 : clamp(Math.floor(dots / (fw * 0.62)), 1, 80));
    const titleCw = sc(27), detailCw = sc(18);
    const code = zplText(label.code, 40);
    const ean = isEan13(code);
    const title = zplText(label.name, maxChars(contentWidth, titleCw));
    const details = zplText(detailsOf(label), maxChars(contentWidth, detailCw));
    const sku = zplText(label.sku, maxChars(Math.round(contentWidth * 0.55), detailCw));
    const price = label.priceCents == null ? "" : zplText(formatPrice(label.priceCents));

    const titleY = Math.round(height * 0.06), detailsY = Math.round(height * 0.21);
    const barcodeY = Math.round(height * (details ? 0.32 : 0.28));
    const barcodeH = clamp(Math.round(height * 0.30), sc(48), sc(120));
    const footerY = Math.round(height * 0.82);
    const titleFont = clamp(Math.round(height * 0.105), sc(22), sc(34));
    const detailsFont = clamp(Math.round(height * 0.07), sc(15), sc(22));
    const footerFont = clamp(Math.round(height * 0.075), sc(16), sc(24));
    const priceFont = clamp(Math.round(height * 0.11), sc(22), sc(34));

    const out = ["^XA", `^PW${width}`, `^LL${height}`, "^LH0,0", `^FO${margin},${titleY}^A0N,${titleFont},${titleFont}^FD${title}^FS`];
    if (details) out.push(`^FO${margin},${detailsY}^A0N,${detailsFont},${detailsFont}^FD${details}^FS`);

    let codeY;
    if (job.codeType === "qr") {
      const mods = qrModules(code);
      const target = Math.min(Math.round(width * 0.44), Math.round(height * 0.43));
      const mag = clamp(Math.floor(target / mods), 2, 10);
      const dots = mods * mag;
      const qrX = clamp(Math.round((width - dots) / 2), 0, width);
      const qrY = Math.round(height * (details ? 0.30 : 0.28));
      codeY = qrY + dots + sc(4);
      out.push(`^FO${qrX},${qrY}^BQN,2,${mag}^FDLA,${code}^FS`);
    } else {
      const modules = barcodeModules(code);
      const usable = clamp(width - sc(24), 1, width);
      const mw = clamp(Math.floor(usable / modules), 1, sc(3));
      const x = clamp(Math.round((width - modules * mw) / 2), 0, width);
      codeY = barcodeY + barcodeH + sc(8) + (ean ? mw * 6 : 0);
      out.push(`^BY${mw},2,${barcodeH}`);
      // ^BE takes the 12 data digits and computes the EAN-13 check digit itself.
      out.push(ean ? `^FO${x},${barcodeY}^BEN,${barcodeH},N,N^FD${code.slice(0, 12)}^FS`
                   : `^FO${x},${barcodeY}^BCN,${barcodeH},N,N,N,N^FD${code}^FS`);
    }
    out.push(`^FO${margin},${codeY}^A0N,${detailsFont},${detailsFont}^FB${contentWidth},1,0,C,0^FD${code}^FS`);
    out.push(`^FO${margin},${footerY}^A0N,${footerFont},${footerFont}^FD${sku}^FS`);
    if (price) out.push(`^FO${Math.round(width * 0.57)},${footerY}^A0N,${priceFont},${priceFont}^FD${price}^FS`);
    out.push(`^PQ${job.copies},0,1,N`, "^XZ");
    return out.join("\n") + "\n";
  }

  // ---- SVG label (preview and browser/system printing), units: millimetres ------------------
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  function rects(bits, x0, y, h, mw) {
    let out = "", i = 0;
    while (i < bits.length) {
      if (bits[i] === "1") {
        let j = i; while (j < bits.length && bits[j] === "1") j++;
        out += `<rect x="${(x0 + i * mw).toFixed(3)}" y="${y.toFixed(3)}" width="${((j - i) * mw).toFixed(3)}" height="${h.toFixed(3)}"/>`;
        i = j;
      } else i++;
    }
    return out;
  }
  // qrMatrix: array of arrays of booleans (optional, only used for QR labels).
  function labelSvg(label, job, qrMatrix) {
    const W = job.widthMm, H = job.heightMm, mx = W * 0.055;
    const code = String(label.code || "").trim();
    const details = detailsOf(label);
    const titleSize = clamp(H * 0.105, 7.5, 13.5) * 0.3528, smallSize = clamp(H * 0.065, 5.5, 9.5) * 0.3528;
    const priceSize = clamp(H * 0.12, 8.5, 15.5) * 0.3528, codeSize = clamp(H * 0.065, 5.5, 9) * 0.3528;
    const text = (x, y, size, str, o = {}) =>
      `<text x="${x.toFixed(3)}" y="${y.toFixed(3)}" font-size="${size.toFixed(3)}" font-family="Arial,Helvetica,sans-serif"` +
      `${o.bold ? ' font-weight="700"' : ""}${o.anchor ? ` text-anchor="${o.anchor}"` : ""}>${esc(str)}</text>`;
    let body = text(mx, H * 0.055 + titleSize, titleSize, label.name || "", { bold: true });
    if (details) body += text(mx, H * 0.20 + smallSize, smallSize, details);
    let codeBottom;
    if (job.codeType === "qr" && qrMatrix) {
      const n = qrMatrix.length, size = Math.min(W * 0.44, H * 0.43), cell = size / n;
      const x0 = (W - size) / 2, y0 = H * 0.29;
      for (let r = 0; r < n; r++) for (let c = 0; c < n; c++)
        if (qrMatrix[r][c]) body += `<rect x="${(x0 + c * cell).toFixed(3)}" y="${(y0 + r * cell).toFixed(3)}" width="${cell.toFixed(3)}" height="${cell.toFixed(3)}"/>`;
      codeBottom = y0 + size;
    } else {
      const bits = barcodeBits(code), usable = W - mx * 2, mw = usable / bits.length, y0 = H * 0.30;
      body += rects(bits, mx, y0, H * 0.37, mw);
      codeBottom = y0 + H * 0.37;
    }
    body += text(W / 2, Math.max(codeBottom, H * 0.67) + codeSize + 0.3, codeSize, code, { anchor: "middle" });
    body += text(mx, H * 0.80 + smallSize + 0.3, smallSize, label.sku || "", { bold: true });
    if (label.priceCents != null) body += text(W - mx, H * 0.80 + priceSize + 0.3, priceSize, formatPrice(label.priceCents), { bold: true, anchor: "end" });
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${W} ${H}" width="${W}mm" height="${H}mm" fill="#000">` +
      `<rect width="${W}" height="${H}" fill="#fff"/>${body}</svg>`;
  }

  return { isEan13, ean13Bits, code128Bits, buildZpl, labelSvg, validate, formatPrice, zplText, messages };
})();
