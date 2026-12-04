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
})();
