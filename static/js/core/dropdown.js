(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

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
    const o = Object.assign({ items: [], value: null, placeholder: 'Seleccionar', searchPlaceholder: 'Buscar opciones', none: null, up: false, variant: 'outline' }, opts);
    let selection = o.selection || null;
    let request = 0;
    let searchTimer;
    let nextPage = 0;
    let loading = false;
    let loadFailed = false;
    let activeIndex = -1;
    const buttonId = container.id ? `${container.id}-trigger` : ui.id('select-trigger');
    const listId = ui.id('listbox');
    const valueId = ui.id('select-value');
    container.classList.add('dd');
    container.setAttribute('data-dd', '');
    container.innerHTML = `
      <button type="button" id="${esc(buttonId)}" class="dd__button dd__button--${['filled', 'solid'].includes(o.variant) ? o.variant : 'outline'}" aria-haspopup="listbox" aria-expanded="false" aria-controls="${listId}">
        <span id="${valueId}" class="dd__label" data-label></span>
        ${ui.icon('chevron-down', 'dd__chevron')}
      </button>
      <div class="dd__panel${o.up ? ' dd__panel--up' : ''}" hidden>
        ${o.loadOptions ? `<input type="search" class="input input--tight dd__search" placeholder="${esc(o.searchPlaceholder)}" aria-label="${esc(o.searchPlaceholder)}" />` : ''}
        <ul id="${listId}" class="dd__list" role="listbox" tabindex="-1"></ul>
        <p class="dd__empty" role="status" hidden></p>
        ${o.loadOptions ? '<button type="button" class="dd__option dd__more" data-more hidden>Ver más resultados</button>' : ''}
      </div>`;
    const btn = container.querySelector('button');
    const label = container.querySelector('[data-label]');
    const panel = container.querySelector('div');
    const list = container.querySelector('ul');
    const message = panel.querySelector('[role=status]');
    const chevron = btn.querySelector('i');
    const search = panel.querySelector('input');
    const more = panel.querySelector('[data-more]');
    const fieldLabel = btn.labels[0];
    if (fieldLabel) {
      fieldLabel.id ||= ui.id('select-label');
      btn.setAttribute('aria-labelledby', `${fieldLabel.id} ${valueId}`);
      list.setAttribute('aria-labelledby', fieldLabel.id);
    } else {
      list.setAttribute('aria-label', o.label || o.placeholder);
      if (o.label) btn.setAttribute('aria-label', o.label);
    }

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
        if (btn.disabled && !panel.hidden) container._close();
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
      if (!fieldLabel && o.label) btn.setAttribute('aria-label', `${o.label}, ${label.textContent}`);
      const items = o.none === null ? o.items : [{ value: null, label: o.none }, ...o.items];
      list.innerHTML = items.map((item, index) => {
        const selected = String(item.value) === String(o.value);
        const classes = `dd__option${item.value === null ? ' dd__option--none' : ''}${selected ? ' is-selected' : ''}`;
        return `<li id="${listId}-${index}" data-v="${esc(item.value)}" role="option" aria-selected="${selected}" class="${classes}">${esc(item.label)}</li>`;
      }).join('');
      list.hidden = items.length === 0;
      message.hidden = items.length !== 0;
      message.textContent = message.hidden ? '' : loading ? 'Buscando…' : loadFailed ? 'No se pudieron cargar las opciones.' : 'Sin opciones';
      highlight(activeIndex);
      if (more) {
        more.hidden = !nextPage;
        more.setAttribute('aria-disabled', String(loading));
        more.textContent = loadFailed ? 'Reintentar' : 'Ver más resultados';
      }
    }
    function highlight(index, scroll = false) {
      activeIndex = Math.max(-1, Math.min(index, list.children.length - 1));
      list.querySelector('.is-highlighted')?.classList.remove('is-highlighted');
      const option = list.children[activeIndex];
      if (option) {
        list.setAttribute('aria-activedescendant', option.id);
        option.classList.add('is-highlighted');
        if (scroll) option.scrollIntoView({ block: 'nearest' });
      } else {
        list.removeAttribute('aria-activedescendant');
      }
    }
    function choose(option) {
      if (!option) return;
      const value = option.dataset.v === '' ? null : option.dataset.v;
      container._close(true);
      api.setValue(value, false);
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
    function open(fromEnd = false) {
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
      } else if (list.children.length) {
        const selected = Array.from(list.children).findIndex((option) => option.getAttribute('aria-selected') === 'true');
        highlight(selected >= 0 ? selected : fromEnd ? list.children.length - 1 : 0, true);
        list.focus({ preventScroll: true });
      }
    }
    container._close = function (returnFocus = false) {
      if (panel.hidden) return;
      panel.hidden = true;
      container.removeAttribute('data-dd-open');
      btn.setAttribute('aria-expanded', 'false');
      chevron.classList.remove('is-open');
      highlight(-1);
      request++;
      clearTimeout(searchTimer);
      if (returnFocus) btn.focus();
    };
    btn.addEventListener('click', () => (panel.hidden ? open() : container._close()));
    list.addEventListener('mousedown', (e) => {
      if (e.target.closest('li[data-v]')) e.preventDefault();
    });
    list.addEventListener('click', (e) => {
      choose(e.target.closest('li[data-v]'));
    });
    container.addEventListener('focusout', (e) => {
      // Sin relatedTarget (clic en Safari, cambio de ventana) decide el clic de fuera.
      if (e.relatedTarget && !container.contains(e.relatedTarget)) container._close();
    });
    container.addEventListener('keydown', (e) => {
      const arrow = e.key === 'ArrowDown' || e.key === 'ArrowUp';
      if (panel.hidden) {
        if (arrow && e.target === btn) {
          e.preventDefault();
          open(e.key === 'ArrowUp');
        }
        return;
      }
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        container._close(true);
      } else if (e.target === search && e.key === 'Enter') {
        e.preventDefault();
      } else if (e.target === list && (e.key === 'Enter' || e.key === ' ')) {
        e.preventDefault();
        choose(list.children[activeIndex]);
      } else if (arrow || (e.target === list && ['Home', 'End'].includes(e.key))) {
        e.preventDefault();
        if (!list.children.length) return;
        const last = list.children.length - 1;
        let next = activeIndex;
        if (e.key === 'Home') next = 0;
        else if (e.key === 'End') next = last;
        else if (e.target !== list || activeIndex < 0) next = e.key === 'ArrowDown' ? 0 : last;
        else next = Math.max(0, Math.min(last, activeIndex + (e.key === 'ArrowDown' ? 1 : -1)));
        highlight(next, true);
        list.focus({ preventScroll: true });
      }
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
      more.addEventListener('click', () => {
        if (!loading) loadOptions(nextPage);
      });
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
})();
