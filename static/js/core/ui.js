/*
  Hook Repair — componentes de interfaz reutilizables (JS sin frameworks).

  Bloques que se repiten en todas las páginas:
  toast de "Cambios guardados", modales, modal de "Eliminar", selects
  personalizados (dropdowns), paginación y tablas con columnas ordenables
  y redimensionables. Cada página (static/js/<sección>/<página>.js) los arma.
*/
(function () {
  'use strict';

  const Hook = (window.Hook = window.Hook || {});
  const ui = (Hook.ui = {});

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

  /** Normaliza texto para búsquedas (sin mayúsculas). */
  ui.norm = (v) => (v === null || v === undefined ? '' : String(v).toLowerCase());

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

  /** Muestra el error de una llamada a la API. */
  ui.error = function (err, fallback = 'Ocurrió un error.') {
    console.error(err);
    ui.toast((err && err.message) || fallback, 'error');
  };

  // ── Modales ─────────────────────────────────────────────────────────

  const openModals = [];

  /**
   * Abre un modal. `content` es el HTML de la tarjeta interior.
   * opts.layer: 'top' para un modal encima de otro (alta rápida, recibir mercancía);
   * opts.overlay: clase extra para el fondo; opts.onClose se llama al cerrar.
   * Devuelve { el, card, close }.
   */
  ui.modal = function (content, opts = {}) {
    const overlay = ui.el(
      `<div class="modal-overlay${opts.layer === 'top' ? ' modal-overlay--top' : ''}${opts.overlay ? ' ' + opts.overlay : ''}" role="dialog" aria-modal="true"></div>`
    );
    overlay.innerHTML = content;
    document.body.appendChild(overlay);
    document.body.classList.add('has-modal');

    const api = {
      el: overlay,
      card: overlay.firstElementChild,
      close() {
        const i = openModals.indexOf(api);
        if (i >= 0) openModals.splice(i, 1);
        overlay.remove();
        if (!openModals.length) document.body.classList.remove('has-modal');
        if (opts.onClose) opts.onClose();
      },
    };
    openModals.push(api);
    overlay.addEventListener('click', (e) => {
      if (e.target.closest('[data-close]')) api.close();
    });
    const first = overlay.querySelector('input:not([readonly]):not([type=checkbox]), textarea');
    if (first && opts.autofocus !== false) setTimeout(() => first.focus(), 30);
    return api;
  };

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && openModals.length) {
      if (document.querySelector('[data-dd-open]')) return closeAllDropdowns();
      openModals[openModals.length - 1].close();
    }
  });

  /** Encabezado estándar de los modales (título + botón de cerrar). */
  ui.modalHeader = (title, extra = '') => `
    <div class="modal-header">
      <div class="modal-header__title"><h2 class="heading-5">${esc(title)}</h2>${extra}</div>
      <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
    </div>`;

  /**
   * Modal de "Eliminar …" (triángulo rojo, Cancelar / Sí, eliminar).
   * onConfirm puede ser async; si falla, el modal se queda abierto.
   */
  ui.confirmDelete = function ({ title, message, name, detail, confirmText = 'Sí, eliminar', onConfirm }) {
    const m = ui.modal(`
      <div class="modal-card modal-card--confirm">
        <div class="confirm__icon">${ui.icon('triangle-exclamation')}</div>
        <h3 class="heading-5 confirm__title">${esc(title)}</h3>
        <p class="body-normal confirm__text">
          ${esc(message)} <strong>“${esc(name)}”</strong>?
          ${detail ? `<strong class="confirm__detail">${esc(detail)}</strong>` : ''}
        </p>
        <div class="confirm__actions">
          <button type="button" data-close class="btn btn--soft confirm__btn">Cancelar</button>
          <button type="button" data-confirm class="btn btn--primary confirm__btn">${esc(confirmText)}</button>
        </div>
      </div>`);
    const btn = m.el.querySelector('[data-confirm]');
    btn.addEventListener('click', async () => {
      btn.disabled = true;
      try {
        await onConfirm();
        m.close();
      } catch (err) {
        btn.disabled = false;
        ui.error(err);
      }
    });
    return m;
  };

  /** Pone un botón en "cargando" mientras corre fn (evita dobles envíos). */
  ui.busy = async function (button, fn) {
    if (button.dataset.busy) return;
    button.dataset.busy = '1';
    const wasDisabled = button.disabled;
    button.disabled = true;
    try {
      return await fn();
    } finally {
      delete button.dataset.busy;
      button.disabled = wasDisabled;
    }
  };

  // ── Dropdown (select personalizado) ─────────────────────────────────

  function closeAllDropdowns(except) {
    document.querySelectorAll('[data-dd-open]').forEach((dd) => {
      if (dd !== except) dd._close();
    });
  }
  ui.closeAllDropdowns = closeAllDropdowns;

  document.addEventListener('click', (e) => {
    const dd = e.target.closest('[data-dd]');
    closeAllDropdowns(dd || undefined);
  });

  /**
   * Convierte `container` en un select personalizado.
   *  items:       [{ value, label }]
   *  value:       valor seleccionado
   *  placeholder: texto cuando no hay valor
   *  none:        texto de la opción "Ninguna" (null para no mostrarla)
   *  up:          abre la lista hacia arriba
   *  variant:     'outline' | 'filled' | 'solid'
   *  onChange(value, item)
   *  loadOptions(term, page): búsqueda remota con respuesta {items, total}
   * Devuelve { value, setValue, setItems, setDisabled }.
   */
  ui.dropdown = function (container, opts) {
    const o = Object.assign({ items: [], value: null, placeholder: 'Seleccionar', none: null, up: false, variant: 'outline' }, opts);
    let selection = o.selection || null;
    let request = 0;
    let searchTimer;
    let nextPage = 0;
    let loading = false;
    let loadFailed = false;
    container.classList.add('dd');
    container.setAttribute('data-dd', '');
    container.innerHTML = `
      <button type="button" class="dd__button dd__button--${['filled', 'solid'].includes(o.variant) ? o.variant : 'outline'}" aria-haspopup="listbox" aria-expanded="false">
        <span class="dd__label" data-label></span>
        ${ui.icon('chevron-down', 'dd__chevron')}
      </button>
      <div class="dd__panel${o.up ? ' dd__panel--up' : ''}" hidden>
        ${o.loadOptions ? '<input type="search" class="input input--tight dd__search" placeholder="Buscar…" aria-label="Buscar opciones" />' : ''}
        <ul class="dd__list" role="listbox"></ul>
        ${o.loadOptions ? '<button type="button" class="dd__option dd__more" data-more hidden>Ver más resultados</button>' : ''}
      </div>`;
    const btn = container.querySelector('button');
    const label = container.querySelector('[data-label]');
    const panel = container.querySelector('div');
    const list = container.querySelector('ul');
    const chevron = btn.querySelector('i');
    const search = panel.querySelector('input');
    const more = panel.querySelector('[data-more]');

    const api = {
      get value() {
        return o.value;
      },
      setValue(v, silent = true) {
        o.value = v === undefined ? null : v;
        if (search) selection = current();
        paint();
        if (!silent && o.onChange) o.onChange(o.value, current());
      },
      setItems(items) {
        o.items = items || [];
        paint();
      },
      setDisabled(d) {
        btn.disabled = !!d;
      },
      setPlaceholder(p) {
        o.placeholder = p;
        paint();
      },
    };

    function current() {
      return o.items.find((i) => String(i.value) === String(o.value)) ||
        (selection && String(selection.value) === String(o.value) ? selection : null);
    }
    function paint() {
      const c = current();
      label.textContent = c ? c.label : o.placeholder;
      label.classList.toggle('is-placeholder', !c);
      let html = '';
      if (o.none !== null) {
        html += `<li data-v="" class="dd__option dd__option--none">${esc(o.none)}</li>`;
      }
      html += o.items
        .map((i) => {
          const sel = String(i.value) === String(o.value);
          return `<li data-v="${esc(i.value)}" role="option" aria-selected="${sel}" class="dd__option${sel ? ' is-selected' : ''}">${esc(i.label)}</li>`;
        })
        .join('');
      if (!o.items.length && o.none === null) {
        const message = loading ? 'Buscando…' : loadFailed ? 'No se pudieron cargar las opciones.' : 'Sin opciones';
        html = `<li class="dd__empty" aria-live="polite">${message}</li>`;
      }
      list.innerHTML = html;
      if (more) {
        more.hidden = !nextPage;
        more.disabled = loading;
        more.textContent = loadFailed ? 'Reintentar' : 'Ver más resultados';
      }
    }
    async function loadOptions(page) {
      const id = ++request;
      loading = true;
      loadFailed = false;
      if (page === 1) o.items = [];
      paint();
      try {
        const result = await o.loadOptions(search.value.trim(), page);
        if (id !== request) return;
        o.items = o.items.concat(result.items);
        nextPage = o.items.length < result.total && result.items.length ? page + 1 : 0;
      } catch (_) {
        if (id !== request) return;
        loadFailed = true;
        nextPage = page;
      }
      loading = false;
      paint();
    }
    function open() {
      closeAllDropdowns(container);
      panel.hidden = false;
      container.setAttribute('data-dd-open', '');
      btn.setAttribute('aria-expanded', 'true');
      chevron.classList.add('is-open');
      if (search) {
        search.value = '';
        nextPage = 0;
        loadOptions(1);
        search.focus();
      }
    }
    container._close = function () {
      panel.hidden = true;
      container.removeAttribute('data-dd-open');
      btn.setAttribute('aria-expanded', 'false');
      chevron.classList.remove('is-open');
      request++;
      clearTimeout(searchTimer);
    };
    btn.addEventListener('click', () => (panel.hidden ? open() : container._close()));
    list.addEventListener('click', (e) => {
      const li = e.target.closest('li[data-v]');
      if (!li) return;
      const v = li.dataset.v === '' ? null : li.dataset.v;
      container._close();
      api.setValue(v, false);
    });
    if (search) {
      search.addEventListener('input', () => {
        request++;
        clearTimeout(searchTimer);
        loading = true;
        nextPage = 0;
        o.items = [];
        paint();
        searchTimer = setTimeout(() => loadOptions(1), 250);
      });
      search.addEventListener('keydown', (e) => {
        if (e.key === 'Enter') e.preventDefault();
      });
      more.addEventListener('click', () => loadOptions(nextPage));
    }

    paint();
    return api;
  };

  ui.productOptions = async function (q, page, active = true) {
    const result = await Hook.getPage(Hook.org('products/options'), { active, q, page, pageSize: 25 });
    return {
      total: result.total,
      items: result.items.map((p) => ({ value: p.id, label: p.name + (p.isSerialized ? ' · Serializado (IMEI)' : '') })),
    };
  };

  // ── Paginación ──────────────────────────────────────────────────────

  /**
   * Pinta la paginación en `container`.
   *  layout: 'end' (pegada a la derecha) | 'center' (centrada, "Ir a pág." a la derecha)
   *  goTo:   mostrar "Ir a pág."
   */
  ui.pagination = function (container, { page, total, onChange, layout = 'end', goTo = true }) {
    const visible = [...new Set([1, page - 2, page - 1, page, page + 1, page + 2, total])]
      .filter((p) => p >= 1 && p <= total);
    const pages = visible
      .map(
        (p, i) =>
          (i > 0 && p > visible[i - 1] + 1 ? '<span aria-hidden="true">…</span>' : '') +
          `<button type="button" data-page="${p}"${p === page ? ' aria-current="page"' : ''} class="label-normal pager__page${p === page ? ' is-current' : ''}">${p}</button>`
      )
      .join('');
    const pager = `
      <div class="pager__box">
        <button type="button" data-page="${page - 1}" ${page === 1 ? 'disabled' : ''} class="pager__arrow pager__arrow--prev" aria-label="Anterior">${ui.icon('chevron-left')}</button>
        <div class="pager__pages">${pages}</div>
        <button type="button" data-page="${page + 1}" ${page === total ? 'disabled' : ''} class="pager__arrow" aria-label="Siguiente">${ui.icon('chevron-right')}</button>
      </div>`;
    const goto = goTo
      ? `<div class="pager__goto">
           <span>Ir a pág.</span>
           <input type="number" min="1" max="${total}" value="${page}" data-goto class="no-spin pager__goto-input" />
         </div>`
      : '';
    container.className = `body-normal pager pager--${layout === 'center' ? 'center' : 'end'}`;
    container.innerHTML = pager + goto;
    container.onclick = (e) => {
      const b = e.target.closest('button[data-page]');
      if (!b || b.disabled) return;
      const p = Number(b.dataset.page);
      if (p >= 1 && p <= total) onChange(p);
    };
    const input = container.querySelector('[data-goto]');
    if (input) {
      input.onchange = () => {
        const p = Number(input.value);
        if (p >= 1 && p <= total) onChange(p);
        else input.value = page;
      };
    }
  };

  // ── Estado de listas (búsqueda + orden + páginas) ───────────────────

  ui.listState = function ({ endpoint, perPage = 5, params = () => ({}), render, error }) {
    let request = 0;
    let searchTimer;
    return {
      pageRows: [],
      total: 0,
      term: '',
      sortKey: '',
      sortDir: 'asc',
      page: 1,
      get totalPages() {
        return Math.ceil(this.total / perPage) || 1;
      },
      query() {
        return {
          ...params(),
          q: this.term,
          sort: this.sortKey && (this.sortDir === 'desc' ? '-' : '') + this.sortKey,
        };
      },
      setTerm(term) {
        this.term = term;
        this.page = 1;
        request++;
        clearTimeout(searchTimer);
        searchTimer = setTimeout(() => this.refresh(), 250);
      },
      sortBy(key) {
        this.sortDir = this.sortKey === key && this.sortDir === 'asc' ? 'desc' : 'asc';
        this.sortKey = key;
        this.page = 1;
        return this.refresh();
      },
      goTo(page) {
        if (!Number.isInteger(page) || page < 1 || page > this.totalPages) return;
        this.page = page;
        return this.refresh();
      },
      async refresh() {
        clearTimeout(searchTimer);
        const id = ++request;
        try {
          const result = await Hook.getPage(endpoint, { ...this.query(), page: this.page, pageSize: perPage });
          if (id !== request) return false;
          this.total = result.total;
          if (this.page > this.totalPages) {
            this.page = this.totalPages;
            return this.refresh();
          }
          this.pageRows = result.items;
          render(this);
          return true;
        } catch (err) {
          if (id === request) ui.error(err, error);
          return false;
        }
      },
      allRows() {
        return Hook.getAllPages(endpoint, this.query());
      },
    };
  };

  ui.bindSearch = function (input, state) {
    if (!input) return;
    input.addEventListener('input', () => state.setTerm(input.value.trim()));
  };

  ui.exportListCSV = function (button, filename, columns, state) {
    return ui.busy(button, async () => {
      try {
        ui.downloadCSV(filename, columns, await state.allRows());
      } catch (err) {
        ui.error(err, 'No se pudo exportar la lista.');
      }
    });
  };

  // ── Tabla con columnas ordenables y redimensionables ────────────────

  /**
   * Tabla de Servicios / Clientes / Productos.
   *  columns: [{ key, label, width, sort (clave o false), render(row) → HTML,
   *              cellClass, title(row) }]
   *  actions(row) → HTML de la columna Acciones (opcional)
   *  emptyText, minWidth (de cada columna al arrastrar)
   *  state: listState (para el ícono de orden)
   */
  ui.table = function (container, opts) {
    const o = Object.assign({ emptyText: 'No se encontraron registros.', minWidth: 60, actionsLabel: 'Acciones' }, opts);
    const widths = o.columns.map((c) => c.width || 150);
    let lastRows = [];

    container.className = 'data-table';

    function headerCell(c, i) {
      const sorted = o.state && o.state.sortKey === c.sort;
      const arrow = c.sort
        ? sorted
          ? ui.icon(o.state.sortDir === 'asc' ? 'arrow-up' : 'arrow-down', 'data-table__sort-icon is-active')
          : ui.icon('arrow-up', 'data-table__sort-icon')
        : '';
      return `
        <th class="data-table__th" style="width:${widths[i]}px;min-width:${widths[i]}px">
          <div class="data-table__head${c.sort ? ' is-sortable' : ''}" ${c.sort ? `data-sort="${c.sort}"` : ''}>
            ${esc(c.label)} ${arrow}
          </div>
          <div class="data-table__resize" data-resize="${i}"></div>
        </th>`;
    }

    function render(rows) {
      lastRows = rows;
      const total = widths.reduce((a, b) => a + b, 0) + (o.actions ? 120 : 0);
      const head = o.columns.map(headerCell).join('') + (o.actions ? `<th class="data-table__th data-table__th--actions">${esc(o.actionsLabel)}</th>` : '');
      const colspan = o.columns.length + (o.actions ? 1 : 0);
      const body = rows.length
        ? rows
            .map((r, ri) => {
              const cells = o.columns
                .map((c, i) => {
                  const content = c.render ? c.render(r) : esc(r[c.key]);
                  const title = c.title ? ` title="${esc(c.title(r))}"` : '';
                  return `<td class="data-table__td${c.cellClass ? ' ' + c.cellClass : ''}" style="width:${widths[i]}px;min-width:${widths[i]}px;max-width:${widths[i]}px"${title}>${content}</td>`;
                })
                .join('');
              const actions = o.actions ? `<td class="data-table__td data-table__td--actions"><div class="data-table__actions">${o.actions(r)}</div></td>` : '';
              return `<tr class="data-table__row" data-row="${ri}">${cells}${actions}</tr>`;
            })
            .join('')
        : `<tr><td colspan="${colspan}" class="body-normal data-table__empty">${esc(o.emptyText)}</td></tr>`;

      container.innerHTML = `
        <table class="data-table__table" style="min-width:${total}px">
          <thead class="label-normal data-table__thead"><tr>${head}</tr></thead>
          <tbody class="body-normal data-table__tbody">${body}</tbody>
        </table>`;
    }

    // Ordenar
    container.addEventListener('click', (e) => {
      const s = e.target.closest('[data-sort]');
      if (s && o.state) {
        o.state.sortBy(s.dataset.sort);
        return;
      }
      const btn = e.target.closest('[data-action]');
      if (btn && o.onAction) {
        const tr = btn.closest('tr[data-row]');
        if (tr) o.onAction(btn.dataset.action, lastRows[Number(tr.dataset.row)], btn);
      }
    });

    // Redimensionar (arrastrar el borde) y autoajustar (doble clic)
    container.addEventListener('mousedown', (e) => {
      const h = e.target.closest('[data-resize]');
      if (!h) return;
      e.preventDefault();
      e.stopPropagation();
      const i = Number(h.dataset.resize);
      const startX = e.pageX;
      const startW = widths[i];
      const move = (ev) => {
        const w = Math.max(o.minWidth, startW + (ev.pageX - startX));
        if (w !== widths[i]) {
          widths[i] = w;
          render(lastRows);
        }
      };
      const up = () => {
        document.removeEventListener('mousemove', move);
        document.removeEventListener('mouseup', up);
      };
      document.addEventListener('mousemove', move);
      document.addEventListener('mouseup', up);
    });
    container.addEventListener('dblclick', (e) => {
      const h = e.target.closest('[data-resize]');
      if (!h) return;
      const i = Number(h.dataset.resize);
      const c = o.columns[i];
      let max = String(c.label).length;
      lastRows.forEach((r) => {
        const v = c.text ? c.text(r) : r[c.key];
        const len = v === null || v === undefined ? 0 : String(v).length;
        if (len > max) max = len;
      });
      widths[i] = Math.max(80, max * 9 + 65);
      render(lastRows);
    });

    return { render };
  };

  /**
   * Lista de tarjetas (Categorías, Marcas, Modelos, Roles): pinta cada renglón
   * con rowHtml(row, isLast) y avisa los clics en [data-action] con onAction.
   */
  ui.cardList = function (container, { rowHtml, emptyText = 'No se encontraron registros.', onAction }) {
    let rows = [];
    container.addEventListener('click', (e) => {
      const btn = e.target.closest('[data-action]');
      const item = e.target.closest('[data-i]');
      if (btn && item && onAction) onAction(btn.dataset.action, rows[Number(item.dataset.i)], btn);
    });
    return {
      render(list) {
        rows = list;
        container.innerHTML = list.length
          ? list.map((r, i) => rowHtml(r, i === list.length - 1).replace('<div', `<div data-i="${i}"`)).join('')
          : `<div class="card-list__empty"><p class="body-normal">${esc(emptyText)}</p></div>`;
      },
    };
  };

  /** Acciones de los catálogos en las listas de tarjetas (el estado solo se muestra si se pasa `active`). */
  ui.cardButtons = ({ canEdit = true, canDelete = true, active } = {}) => {
    if (!canEdit && !canDelete) return '';

    return `
      <div class="card-actions">
        ${canDelete && active !== undefined ? `<button type="button" data-action="status" class="card-btn card-btn--status">${active ? 'Desactivar' : 'Reactivar'}</button>` : ''}
        ${canEdit ? `<button type="button" data-action="edit" aria-label="Editar" title="Editar" class="card-btn">${ui.icon('pen')}</button>` : ''}
        ${canDelete ? `<button type="button" data-action="delete" aria-label="Eliminar" title="Eliminar" class="card-btn card-btn--delete">${ui.icon('trash-can')}</button>` : ''}
      </div>`;
  };

  ui.toggleCatalogStatus = (endpoint, row, button, reload) =>
    ui.busy(button, async () => {
      const active = !row.active;
      try {
        await Hook.patch(`${endpoint}/${row.id}/status`, { active });
        await reload();
        ui.toast(active ? 'Registro reactivado.' : 'Registro desactivado.');
      } catch (err) {
        ui.error(err, 'No se pudo cambiar el estado.');
      }
    });

  /** Botones de acción de tabla (lápiz / basura / …). */
  ui.actionBtn = (action, iconName, title) =>
    `<button type="button" data-action="${action}" title="${esc(title)}" class="action-btn">${ui.icon(iconName)}</button>`;

  /** Píldora de estado Activo / Inactivo. */
  ui.statusPill = (active) =>
    `<span class="label-small pill ${active ? 'pill--success' : 'pill--danger'}">${active ? 'Activo' : 'Inactivo'}</span>`;

  // ── Formularios ─────────────────────────────────────────────────────

  /** Lee los campos [name] de un contenedor como objeto. */
  ui.formValues = function (scope) {
    const out = {};
    scope.querySelectorAll('[name]').forEach((f) => {
      if (f.type === 'checkbox') out[f.name] = f.checked;
      else out[f.name] = f.value;
    });
    return out;
  };

  /** Campo de texto con etiqueta (estilo de los modales). */
  /** span: true → ocupa las dos columnas de .form-grid. */
  ui.field = function ({ label, name, value = '', type = 'text', placeholder = '', required = false, readonly = false, span = false, prefix = '', phone = false, hint = '', extra = '' }) {
    const input = `<input type="${type}" name="${name}" value="${esc(value)}" placeholder="${esc(placeholder)}" ${readonly ? 'readonly' : ''} ${phone ? 'data-phone' : ''} ${extra}
        class="input${prefix ? ' input--prefixed' : ''}" ${type === 'number' ? 'step="any"' : ''}/>`;
    return `
      <div class="field${span ? ' field--span' : ''}">
        <label class="label-normal field__label">${esc(label)}${required ? ' <span class="req">*</span>' : ''}</label>
        ${prefix ? `<div class="field__prefix-wrap"><span class="body-normal field__prefix">${esc(prefix)}</span>${input}</div>` : input}
        <small data-error-for="${name}" class="label-small field__error" hidden></small>${hint ? `<span class="label-small field__hint">${esc(hint)}</span>` : ''}
      </div>`;
  };

  /** Contenedor con etiqueta para un dropdown. */
  ui.ddField = ({ label, id, required = false, span = false, extra = '' }) => `
    <div class="field${span ? ' field--span' : ''}">
      <div class="field__label-row"><label class="label-normal field__label">${esc(label)}${required ? ' <span class="req">*</span>' : ''}</label>${extra}</div>
      <div id="${id}"></div>
    </div>`;

  /** Botón de ojito para mostrar/ocultar contraseñas. */
  ui.passwordToggles = function (scope = document) {
    scope.querySelectorAll('[data-toggle-password]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const input = btn.parentElement.querySelector('input');
        const show = input.type === 'password';
        input.type = show ? 'text' : 'password';
        btn.innerHTML = ui.icon(show ? 'eye' : 'eye-slash');
      });
    });
  };

  /**
   * Validación de formularios (errores bajo cada campo cuando
   * ya se tocó). rules: { campo: [[fn(valor, valores) → bool, 'mensaje'], ...] }
   * onChange(valid) se llama cada vez que cambia algo (p. ej. para el botón).
   */
  ui.validator = function (form, rules, onChange) {
    const touched = {};
    const api = {
      values: () => ui.formValues(form),
      errors() {
        const vals = api.values();
        const errs = {};
        Object.keys(rules).forEach((k) => {
          for (const [fn, msg] of rules[k]) {
            if (!fn((vals[k] || '').trim ? (vals[k] || '').trim() : vals[k], vals)) {
              errs[k] = msg;
              break;
            }
          }
        });
        return errs;
      },
      validate(showAll = false) {
        if (showAll) Object.keys(rules).forEach((k) => (touched[k] = true));
        const errs = api.errors();
        Object.keys(rules).forEach((k) => {
          const el = form.querySelector(`[data-error-for="${k}"]`);
          if (!el) return;
          const show = touched[k] && errs[k];
          el.hidden = !show;
          el.textContent = show ? errs[k] : '';
        });
        const valid = Object.keys(errs).length === 0;
        if (onChange) onChange(valid);
        return valid;
      },
      reset() {
        Object.keys(touched).forEach((k) => delete touched[k]);
        api.validate();
      },
    };
    form.addEventListener('input', () => api.validate());
    form.addEventListener('focusout', (e) => {
      if (e.target.name && rules[e.target.name]) {
        touched[e.target.name] = true;
        api.validate();
      }
    });
    return api;
  };

  // ── Teléfonos, contraseñas y RFC (mismas reglas que el servidor) ──

  /**
   * Teléfono válido: exactamente 10 dígitos (+ solo al inicio, espacios, guiones,
   * paréntesis). Acepta el prefijo +52 / 52 (12 dígitos). El servidor lo guarda
   * con los 10 dígitos.
   */
  ui.phoneDigits = (v) => {
    const d = String(v || '').replace(/\D/g, '');
    return d.length === 12 && d.startsWith('52') ? d.slice(2) : d;
  };
  ui.isPhone = (v) => {
    const t = String(v || '').trim();
    if (!t) return true;
    return /^\+?[0-9\-\s().]+$/.test(t) && ui.phoneDigits(t).length === 10;
  };

  /** URL http(s) con host (vacía vale: el campo es opcional). */
  ui.isHttpUrl = (v) => {
    const t = String(v || '').trim();
    if (!t) return true;
    try {
      const u = new URL(t);
      return (u.protocol === 'http:' || u.protocol === 'https:') && !!u.hostname;
    } catch (e) {
      return false;
    }
  };

  /** Contraseña segura: 8+ caracteres, con al menos una letra y un número. */
  ui.passwordError = (v) => {
    const t = String(v || '');
    if (t.length < 8) return 'La contraseña debe tener al menos 8 caracteres.';
    if (!/[A-Za-zÁÉÍÓÚáéíóúÑñÜü]/.test(t) || !/[0-9]/.test(t)) return 'La contraseña debe tener al menos una letra y un número.';
    return '';
  };
  ui.PASSWORD_HINT = 'Mínimo 8 caracteres, con al menos una letra y un número.';

  /** RFC con formato del SAT: 12 (persona moral) o 13 (persona física) caracteres. */
  ui.isRFC = (v) => /^[A-ZÑ&]{3,4}[0-9]{6}[A-Z0-9]{3}$/.test(String(v || '').trim().toUpperCase());

  /**
   * Quita lo que no sea número en los campos de teléfono mientras se escribe.
   * Marca los inputs con data-phone (o pásalos directo).
   */
  ui.phoneInputs = function (scope = document) {
    scope.querySelectorAll('input[data-phone]').forEach((input) => {
      input.setAttribute('inputmode', 'tel');
      input.setAttribute('maxlength', '16');
      input.addEventListener('input', () => {
        const clean = input.value.replace(/[^0-9+\-\s().]/g, '');
        if (clean !== input.value) input.value = clean;
      });
    });
  };

  // ── Lista de teléfonos (KAN-101) ──

  const PHONE_KINDS = [
    { value: 'fijo', label: 'Fijo' },
    { value: 'celular', label: 'Celular' },
    { value: 'whatsapp', label: 'WhatsApp' },
  ];
  const PHONE_MAX = 10;
  ui.PHONE_KINDS = PHONE_KINDS;

  /** Texto de la etiqueta de un tipo de teléfono ("celular" → "Celular"). */
  ui.phoneKindLabel = (kind) => (PHONE_KINDS.find((k) => k.value === kind) || PHONE_KINDS[0]).label;

  /** Solo dígitos (y el + inicial): igual que normalizePhone del servidor. */
  const phoneDigits = (v) => ui.phoneDigits(v);

  /**
   * Teléfonos de un cliente, proveedor u organización: si el registro no trae
   * "phones" (respuesta antigua) se arman con phone1 / phone2.
   */
  ui.phonesOf = (rec) => {
    if (rec && Array.isArray(rec.phones) && rec.phones.length) return rec.phones;
    const out = [];
    if (rec && (rec.phone1 || rec.phone)) out.push({ kind: 'fijo', number: rec.phone1 || rec.phone, isPrimary: true });
    if (rec && rec.phone2) out.push({ kind: 'celular', number: rec.phone2, isPrimary: !out.length });
    return out;
  };

  /** HTML de solo lectura con todos los teléfonos y su tipo (vistas de detalle). */
  ui.phonesText = (rec) =>
    ui
      .phonesOf(rec)
      .map((p) => `${esc(p.number)} <span class="label-small phone-list__kind">(${esc(ui.phoneKindLabel(p.kind))}${p.isPrimary ? ', principal' : ''})</span>`)
      .join('<br>') || '—';

  /**
   * Lista editable de teléfonos: cada fila con tipo (Fijo/Celular/WhatsApp), número,
   * botón de principal y quitar; botón "Agregar teléfono" (máx. 10).
   *  container: elemento donde se dibuja
   *  phones: [{ kind, number, isPrimary }] iniciales
   *  opts.required: exige al menos un número (clientes y proveedores)
   * Los inputs no llevan [name] para no mezclarse con ui.formValues; cualquier
   * cambio dispara un evento "input" que sube al formulario (para revalidarlo).
   * Devuelve { get() → arreglo para el servidor, error() → mensaje o '' }.
   */
  ui.phoneList = function (container, phones, opts = {}) {
    const required = !!opts.required;
    const uid = 'pl' + Math.random().toString(36).slice(2, 8);
    let rows = (phones || []).map((p) => ({ kind: p.kind || 'fijo', number: p.number || '', isPrimary: !!p.isPrimary }));
    if (!rows.length && required) rows.push({ kind: 'fijo', number: '', isPrimary: true });
    if (rows.length && !rows.some((r) => r.isPrimary)) rows[0].isPrimary = true;
    let touched = false;

    const api = {
      /** Teléfonos con número, listos para mandar al servidor. */
      get() {
        const list = rows.filter((r) => r.number.trim());
        const primary = list.find((r) => r.isPrimary) || list[0];
        return list.map((r) => ({ kind: r.kind, number: r.number.trim(), isPrimary: r === primary }));
      },
      /** Mensaje de error en español ('' si todo está bien). */
      error() {
        const filled = rows.filter((r) => r.number.trim());
        if (required && !filled.length) return 'Agrega al menos un teléfono.';
        const seen = new Set();
        for (const r of filled) {
          if (!ui.isPhone(r.number)) return 'Cada teléfono debe tener exactamente 10 dígitos (se acepta +52).';
          const d = phoneDigits(r.number);
          if (seen.has(d)) return `El teléfono ${r.number.trim()} está repetido.`;
          seen.add(d);
        }
        return '';
      },
    };

    function draw() {
      const err = touched ? api.error() : '';
      container.innerHTML = `
        <div class="phone-list">
          ${rows
            .map(
              (r, i) => `
            <div class="phone-list__row" data-row="${i}">
              <select class="input phone-list__kind-select" data-kind aria-label="Tipo de teléfono">
                ${PHONE_KINDS.map((k) => `<option value="${k.value}" ${k.value === r.kind ? 'selected' : ''}>${k.label}</option>`).join('')}
              </select>
              <input type="text" class="input phone-list__number" data-phone data-number value="${esc(r.number)}" placeholder="662 123 4567" aria-label="Número de teléfono" autocomplete="off" />
              <label class="label-small phone-list__primary" title="Teléfono principal">
                <input type="radio" name="${uid}" data-primary ${r.isPrimary ? 'checked' : ''} /> Principal
              </label>
              <button type="button" class="action-btn phone-list__remove" data-remove title="Quitar teléfono" aria-label="Quitar teléfono" ${rows.length <= (required ? 1 : 0) ? 'disabled' : ''}>${ui.icon('trash-can')}</button>
            </div>`
            )
            .join('')}
          <small class="label-small field__error" data-phone-error ${err ? '' : 'hidden'}>${esc(err)}</small>
          <button type="button" class="quick-add phone-list__add" data-add ${rows.length >= PHONE_MAX ? 'disabled' : ''}>${ui.icon('plus')} Agregar teléfono</button>
        </div>`;
      ui.phoneInputs(container);
    }
    const changed = () => container.dispatchEvent(new Event('input', { bubbles: true }));
    const showError = () => {
      touched = true;
      const el = container.querySelector('[data-phone-error]');
      const err = api.error();
      el.hidden = !err;
      el.textContent = err;
    };

    // Los eventos del propio componente no deben llegar a validadores de campos
    // con nombre, pero sí avisar al formulario de que algo cambió.
    container.addEventListener('input', (e) => {
      const row = e.target.closest && e.target.closest('[data-row]');
      if (!row) return;
      const r = rows[Number(row.dataset.row)];
      if (e.target.matches('[data-number]')) r.number = e.target.value;
      else if (e.target.matches('[data-kind]')) r.kind = e.target.value;
      else if (e.target.matches('[data-primary]')) rows.forEach((x) => (x.isPrimary = x === r));
      if (touched) showError();
    });
    container.addEventListener('focusout', (e) => {
      if (e.target.matches && e.target.matches('[data-number]')) showError();
    });
    container.addEventListener('click', (e) => {
      const add = e.target.closest('[data-add]');
      const rem = e.target.closest('[data-remove]');
      if (add && rows.length < PHONE_MAX) {
        rows.push({ kind: 'celular', number: '', isPrimary: !rows.length });
        draw();
        container.querySelectorAll('[data-number]')[rows.length - 1].focus();
        changed();
      } else if (rem) {
        const i = Number(rem.closest('[data-row]').dataset.row);
        const [gone] = rows.splice(i, 1);
        if (gone.isPrimary && rows.length) rows[0].isPrimary = true;
        draw();
        showError();
        changed();
      }
    });
    draw();
    return api;
  };

  ui.rules = {
    required: [(v) => !!v, 'Este campo es obligatorio.'],
    organizationName: [(v) => !v || /^[\p{L}\p{M}\p{N}\s.,&/'’()-]+$/u.test(v),'Usa letras, números, espacios o signos comunes: . , & / \' ( ) -',],
    personName: [(v) => !v || /^[\p{L}\p{M}\s.'’-]+$/u.test(v),'Usa solo letras, espacios, puntos, apóstrofes o guiones.',],
    email: [(v) => !v || /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(v), 'El formato debe ser válido.'],
    pattern: (re) => [(v) => !v || re.test(v), 'El formato ingresado no es válido.'],
    url: [(v) => ui.isHttpUrl(v), 'Debe ser una URL http o https válida (ej. https://ejemplo.com).'],
    phone: [(v) => ui.isPhone(v), 'Debe tener exactamente 10 dígitos.'],
    password: [(v) => !v || !ui.passwordError(v), 'Mínimo 8 caracteres, con al menos una letra y un número.'],
  };

  // ── Autollenado de dirección por código postal (KAN-102) ────────────

  /**
   * Al escribir un código postal de 5 dígitos consulta GET /api/postal-codes/:cp
   * y llena estado, ciudad y país (siguen editables); además ofrece un select
   * con las colonias del CP más "Otra…" para escribirla a mano.
   *  scope: formulario o contenedor con inputs [name=postCode|state|city|country|neighborhood]
   *  opts.names:    nombres de los campos si son distintos { postCode, state, city, country, neighborhood }
   *  opts.setState: (estado) => void, para cuando el estado es un dropdown y no un input
   * Si el CP no existe avisa sin bloquear; si falla la red no hace nada.
   * Devuelve { destroy() }.
   */
  ui.addressAutofill = function (scope, opts = {}) {
    const names = Object.assign({ postCode: 'postCode', state: 'state', city: 'city', country: 'country', neighborhood: 'neighborhood' }, opts.names);
    const field = (k) => scope.querySelector(`[name="${names[k]}"]`);
    const cpInput = field('postCode');
    if (!cpInput) return { destroy() {} };

    let seq = 0; // descarta respuestas viejas si el usuario sigue escribiendo
    let select = null;
    let notice = null;

    const fire = (el) => el.dispatchEvent(new Event('input', { bubbles: true }));
    const setInput = (k, val) => {
      const el = field(k);
      if (!el || !val) return;
      el.value = val;
      fire(el);
    };

    function clearNotice() {
      if (notice) notice.remove();
      notice = null;
    }
    function showNotice(msg) {
      clearNotice();
      notice = document.createElement('small');
      notice.className = 'label-small field__hint';
      notice.setAttribute('role', 'status');
      notice.textContent = msg;
      cpInput.insertAdjacentElement('afterend', notice);
    }
    // Quita el select de colonias y vuelve a mostrar el input de texto.
    function clearColonias() {
      const nb = field('neighborhood');
      if (select) select.remove();
      select = null;
      if (nb) nb.hidden = false;
    }
    function showColonias(colonias) {
      const nb = field('neighborhood');
      if (!nb) return;
      clearColonias();
      const otra = '__otra__';
      select = document.createElement('select');
      select.className = nb.className;
      select.setAttribute('aria-label', 'Colonia');
      const opt = (value, text) => `<option value="${esc(value)}">${esc(text)}</option>`;
      select.innerHTML =
        opt('', 'Selecciona la colonia') + colonias.map((c) => opt(c.nombre, c.nombre)).join('') + opt(otra, 'Otra…');
      const actual = nb.value.trim();
      if (actual && colonias.some((c) => c.nombre === actual)) select.value = actual;
      else if (actual) {
        select.value = otra;
      }
      nb.insertAdjacentElement('beforebegin', select);
      const sync = () => {
        if (select.value === otra) {
          nb.hidden = false;
          if (colonias.some((c) => c.nombre === nb.value.trim())) nb.value = '';
          nb.focus();
        } else {
          nb.hidden = true;
          nb.value = select.value;
        }
        fire(nb);
      };
      select.addEventListener('change', sync);
      nb.hidden = select.value !== otra;
    }

    async function lookup(cp) {
      const mine = ++seq;
      let data;
      try {
        data = await Hook.get('/api/postal-codes/' + cp);
      } catch (err) {
        if (mine !== seq) return;
        // 404: CP que no existe → aviso; cualquier otro error (red, 503…) se ignora.
        if (err && err.status === 404) {
          clearColonias();
          showNotice('Código postal no encontrado, captura la dirección manualmente');
        }
        return;
      }
      if (mine !== seq || !data) return;
      clearNotice();
      if (opts.setState && data.estado) opts.setState(data.estado);
      else setInput('state', data.estado);
      setInput('city', data.ciudad || data.municipio);
      setInput('country', data.pais);
      if (data.colonias && data.colonias.length) showColonias(data.colonias);
      else clearColonias();
    }

    function onInput() {
      const cp = cpInput.value.trim();
      if (/^\d{5}$/.test(cp)) lookup(cp);
      else {
        seq++;
        clearNotice();
        clearColonias();
      }
    }
    cpInput.addEventListener('input', onInput);
    return {
      destroy() {
        cpInput.removeEventListener('input', onInput);
        clearNotice();
        clearColonias();
      },
    };
  };

  // ── Alta rápida desde otro formulario ───────────────────────────────

  /**
   * Botón "+ Nueva" para la etiqueta de un campo: crea el registro sin salir
   * del formulario actual (categoría, marca, modelo, proveedor…).
   */
  ui.quickAddBtn = (key, text = 'Nueva') =>
    `<button type="button" data-quick-add="${key}" class="label-small quick-add">${ui.icon('plus')} ${esc(text)}</button>`;

  /**
   * Modal pequeño encima del actual para dar de alta un registro.
   *  title, fields: [{ name, label, type, placeholder, required, phone }]
   *  note: texto opcional arriba de los campos
   *  validate(values) → '' o mensaje de error
   *  save(values) → Promise con el registro creado ({ id, name, ... })
   *  onCreated(record)
   */
  ui.quickAdd = function ({ title, fields, note = '', validate, save, onCreated }) {
    const m = ui.modal(
      `<div class="modal-card modal-card--sm">
        <div class="modal-body">
          ${ui.modalHeader(title)}
          ${note ? `<p class="body-normal modal-note">${esc(note)}</p>` : ''}
          <div class="form-stack" data-form>
            ${fields
              .map((f) =>
                ui.field({ label: f.label, name: f.name, type: f.type || 'text', placeholder: f.placeholder || '', required: f.required, phone: f.phone, extra: 'autocomplete="off"' })
              )
              .join('')}
            <small data-error class="label-small field__error" hidden></small>
          </div>
        </div>
        <div class="modal-footer">
          <button type="button" data-close class="btn btn--muted">Cancelar</button>
          <button type="button" data-save disabled class="btn btn--primary">Crear</button>
        </div>
      </div>`,
      { layer: 'top' }
    );
    const form = m.el.querySelector('[data-form]');
    const btn = m.el.querySelector('[data-save]');
    const errEl = m.el.querySelector('[data-error]');
    ui.phoneInputs(form);
    const values = () => {
      const v = ui.formValues(form);
      Object.keys(v).forEach((k) => (v[k] = String(v[k]).trim()));
      return v;
    };
    const check = () => {
      const v = values();
      const missing = fields.some((f) => f.required && !v[f.name]);
      const msg = missing ? '' : validate ? validate(v) : '';
      errEl.hidden = !msg;
      errEl.textContent = msg || '';
      btn.disabled = missing || !!msg;
    };
    form.addEventListener('input', check);
    form.addEventListener('keydown', (e) => e.key === 'Enter' && !btn.disabled && btn.click());
    check();
    btn.addEventListener('click', () =>
      ui.busy(btn, async () => {
        try {
          const rec = await save(values());
          m.close();
          ui.toast('Registro creado');
          if (onCreated) onCreated(rec);
        } catch (err) {
          ui.error(err, 'No se pudo crear el registro.');
        }
      })
    );
    return m;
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

  /** Fecha ISO → "04 nov 2026" (zona local). */
  ui.date = function (iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (isNaN(d)) return String(iso);
    return d.toLocaleDateString('es-MX', { day: '2-digit', month: 'short', year: 'numeric' });
  };

  /** Fecha y hora ISO → "04 nov 2026, 14:30". */
  ui.dateTime = function (iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (isNaN(d)) return String(iso);
    return d.toLocaleString('es-MX', { day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
  };
})();
