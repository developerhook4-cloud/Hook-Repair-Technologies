(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

  // ── Paginación ──────────────────────────────────────────────────────

  /**
   * Pinta la paginación en `container`.
   *  layout: 'end' (pegada a la derecha) | 'center' (centrada, "Ir a pág." a la derecha)
   *  goTo:   mostrar "Ir a pág."
   */
  ui.pagination = function (container, { page, total, onChange, layout = 'end', goTo = true }) {
    const focused = container.contains(document.activeElement) ? document.activeElement : null;
    const goToId = goTo ? ui.id('page-number') : '';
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
           <label for="${goToId}">Ir a pág.</label>
           <input id="${goToId}" type="number" min="1" max="${total}" value="${page}" data-goto class="no-spin pager__goto-input" />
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
    if (focused) {
      const target = focused.hasAttribute('data-goto') ? input : container.querySelector('[aria-current="page"]');
      target?.focus({ preventScroll: true });
    }
    if (input) {
      input.onchange = () => {
        const p = Number(input.value);
        if (p >= 1 && p <= total) onChange(p);
        else input.value = page;
      };
    }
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
      const sorted = c.sort && o.state?.sortKey === c.sort;
      const arrow = c.sort
        ? sorted
          ? ui.icon(o.state.sortDir === 'asc' ? 'arrow-up' : 'arrow-down', 'data-table__sort-icon is-active')
          : ui.icon('arrow-up', 'data-table__sort-icon')
        : '';
      const sort = sorted ? ` aria-sort="${o.state.sortDir === 'asc' ? 'ascending' : 'descending'}"` : '';
      const title = c.sort
        ? `<button type="button" class="data-table__head is-sortable" data-sort="${esc(c.sort)}">${esc(c.label)} ${arrow}</button>`
        : `<div class="data-table__head">${esc(c.label)}</div>`;
      return `
        <th scope="col" class="data-table__th"${sort}>
          ${title}
          <div class="data-table__resize" data-resize="${i}"></div>
        </th>`;
    }

    // Por JS y no en el HTML: la CSP bloquea los estilos en línea.
    function applyWidths(total) {
      container.querySelector('table').style.minWidth = `${total}px`;
      container.querySelectorAll('thead tr, tr[data-row]').forEach((row) => {
        widths.forEach((w, i) => {
          const { style } = row.cells[i];
          style.width = style.minWidth = `${w}px`;
          if (row.cells[i].tagName === 'TD') style.maxWidth = `${w}px`;
        });
      });
    }

    function render(rows) {
      const focused = container.contains(document.activeElement) ? document.activeElement.dataset.sort : null;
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
                  return `<td class="data-table__td${c.cellClass ? ' ' + c.cellClass : ''}"${title}>${content}</td>`;
                })
                .join('');
              const actions = o.actions ? `<td class="data-table__td data-table__td--actions"><div class="data-table__actions">${o.actions(r)}</div></td>` : '';
              return `<tr class="data-table__row" data-row="${ri}">${cells}${actions}</tr>`;
            })
            .join('')
        : `<tr><td colspan="${colspan}" class="body-normal data-table__empty">${esc(o.emptyText)}</td></tr>`;

      container.innerHTML = `
        <table class="data-table__table">
          <thead class="label-normal data-table__thead"><tr>${head}</tr></thead>
          <tbody class="body-normal data-table__tbody">${body}</tbody>
        </table>`;
      applyWidths(total);
      if (focused) {
        Array.from(container.querySelectorAll('button[data-sort]')).find((button) => button.dataset.sort === focused)?.focus({ preventScroll: true });
      }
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
    `<button type="button" data-action="${action}" aria-label="${esc(title)}" title="${esc(title)}" class="action-btn">${ui.icon(iconName)}</button>`;

  ui.pill = (label, variant, { bold = false } = {}) =>
    `<span class="label-small pill${bold ? ' pill--bold' : ''}${variant ? ' ' + esc(variant) : ''}">${esc(label)}</span>`;

  /** Píldora de estado Activo / Inactivo. */
  ui.statusPill = (active) => ui.pill(active ? 'Activo' : 'Inactivo', active ? 'pill--success' : 'pill--danger');
})();
