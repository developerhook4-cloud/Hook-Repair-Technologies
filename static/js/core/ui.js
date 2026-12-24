/* Hook Repair — utilidades y avisos de la interfaz. */
(function () {
  'use strict';

  const Hook = (window.Hook = window.Hook || {});
  const ui = (Hook.ui = {});
  let lastId = 0;
  ui.id = (prefix) => `hook-${prefix}-${++lastId}`;

  // ── Utilidades ─────────────────────────────────────────────────────

  /** Escapa texto para meterlo en HTML. */
  ui.esc = function (v) {
    if (v === null || v === undefined) return '';
    return String(v)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  };
  const esc = ui.esc;

  /** Ícono de Font Awesome (sólido por defecto). */
  ui.icon = (name, cls = '') => `<i class="fa-solid fa-${name} ${cls}" aria-hidden="true"></i>`;

  /** Formato de moneda: $1,234.50 */
  ui.money = function (n) {
    const v = Number(n || 0);
    return '$' + v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  };

  /** Número con 2 decimales (pipe number: '1.2-2'). */
  ui.number2 = (n) => Number(n || 0).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

  /** Busca un elemento: ui.$('#id') / ui.$('.x', scope). */
  ui.$ = (sel, scope = document) => scope.querySelector(sel);
  ui.$$ = (sel, scope = document) => Array.from(scope.querySelectorAll(sel));

  /** Crea un elemento a partir de HTML. */
  ui.el = function (html) {
    const t = document.createElement('template');
    t.innerHTML = html.trim();
    return t.content.firstElementChild;
  };

  /** Normaliza texto para buscar sin distinguir mayúsculas ni acentos. */
  ui.norm = (v) => String(v ?? '').normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase();

  // ── Toast ───────────────────────────────────────────────────────────

  let toastTimer = null;
  /** Aviso flotante abajo al centro ("Cambios guardados"). */
  ui.toast = function (message = 'Cambios guardados', type = 'success') {
    let t = document.getElementById('hook-toast');
    if (!t) {
      t = ui.el(`<div id="hook-toast" role="status" aria-live="polite" class="toast"></div>`);
      document.body.appendChild(t);
    }
    t.classList.toggle('toast--error', type === 'error');
    t.innerHTML = `${type === 'error' ? ui.icon('circle-exclamation') : ''}<span class="label-normal toast__text">${esc(message)}</span>`;
    requestAnimationFrame(() => t.classList.add('is-visible'));
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => t.classList.remove('is-visible'), type === 'error' ? 4500 : 3000);
  };

  ui.toastSaved = (editing) => ui.toast(editing ? 'Cambios guardados' : 'Registro creado');

  ui.serialCount = (quantity) => `${quantity} IMEI o ${quantity === 1 ? 'número de serie' : 'números de serie'}`;

  /** Muestra el error de una llamada a la API. */
  ui.error = function (err, fallback = 'Ocurrió un error.') {
    console.error(err);
    ui.toast((err && err.message) || fallback, 'error');
  };

  /**
   * Celda de CSV segura (KAN-166): si empieza con = + - @ tab o CR, Excel y
   * Sheets la toman como fórmula; se antepone ' para que sea texto. Un número
   * (incluso negativo) no es fórmula y se deja tal cual.
   */
  ui.csvCell = function (v) {
    let s = v === null || v === undefined ? '' : String(v);
    if (/^[=+\-@\t\r]/.test(s) && !/^-?\d+(\.\d+)?$/.test(s)) s = "'" + s;
    return /[",\n\r;]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
  };

  /**
   * Descarga un CSV (se abre bien en Excel: UTF-8 con BOM).
   * columns: [{ label, value(row) }]
   */
  ui.downloadCSV = function (filename, columns, rows) {
    const cell = ui.csvCell;
    const lines = [columns.map((c) => cell(c.label)).join(',')].concat(rows.map((r) => columns.map((c) => cell(c.value(r))).join(',')));
    const blob = new Blob(['﻿' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    setTimeout(() => {
      URL.revokeObjectURL(a.href);
      a.remove();
    }, 0);
  };

  const twoDigits = (n) => String(n).padStart(2, '0');

  /** Una fecha sin hora ("2026-11-04") es ese día local; new Date la tomaría como UTC. */
  const parseDate = (value) => new Date(/^\d{4}-\d{2}-\d{2}$/.test(value) ? `${value}T00:00:00` : value);

  /** Fecha → "04/11/2026" (zona local). */
  ui.date = function (value) {
    if (!value) return '';
    const date = parseDate(value);
    if (isNaN(date)) return String(value);
    return `${twoDigits(date.getDate())}/${twoDigits(date.getMonth() + 1)}/${String(date.getFullYear()).padStart(4, '0')}`;
  };

  /** Fecha y hora → "04/11/2026 14:30" (zona local). */
  ui.dateTime = function (value) {
    if (!value) return '';
    const date = parseDate(value);
    if (isNaN(date)) return String(value);
    return `${ui.date(date)} ${twoDigits(date.getHours())}:${twoDigits(date.getMinutes())}`;
  };
})();
