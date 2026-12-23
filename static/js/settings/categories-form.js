(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

  Hook.categoryForm = function (endpoint, load) {
    // ── Buscador de íconos (app-icon-search) ────────────────────────────
    let iconsCache = null;
    async function loadIcons() {
      if (!iconsCache) {
        const raw = await fetch('/static/data/icons.json').then((r) => r.json());
        iconsCache = raw.map(([name, style, terms]) => ({ name, style, terms: terms || [] }));
      }
      return iconsCache;
    }

    function iconPicker(container, inputId, initial, onPick) {
      const parts = (initial || '').split('fa-');
      container.innerHTML = `
        <div class="icon-picker" data-dd>
          <div class="icon-picker__row">
            <input id="${inputId}" type="text" autocomplete="off" placeholder="Buscar ícono (ej. user, home, trash)..." value="${esc(parts.length > 1 ? parts[1] : '')}"
                   class="form-field__input" />
            <span data-preview class="icon-picker__preview">${initial ? `<i class="${esc(initial)}"></i>` : ''}</span>
          </div>
          <div data-grid class="icon-picker__grid" hidden></div>
        </div>`;
      const input = container.querySelector('input');
      const grid = container.querySelector('[data-grid]');
      const preview = container.querySelector('[data-preview]');
      const wrap = container.firstElementChild;
      let search = 0;
      wrap._close = () => {
        search++;
        grid.hidden = true;
        wrap.removeAttribute('data-dd-open');
      };

      async function show(term) {
        const request = ++search;
        const icons = await loadIcons();
        if (request !== search || !container.isConnected) return;
        const t = term.trim().toLowerCase();
        const found = (t ? icons.filter((i) => i.name.includes(t) || i.terms.some((s) => String(s).includes(t))) : icons).slice(0, 40);
        grid.innerHTML = found
          .map(
            (i) => `<button type="button" data-icon="${i.style} fa-${i.name}" title="${esc(i.name)}"
                      class="icon-picker__option">
                      <i class="${i.style} fa-${i.name}"></i>
                      <span>${esc(i.name)}</span>
                    </button>`
          )
          .join('');
        grid.hidden = found.length === 0;
        wrap.toggleAttribute('data-dd-open', !grid.hidden);
      }
      wrap.addEventListener('focusout', (e) => {
        // Sin relatedTarget (clic en Safari, cambio de ventana) decide el clic de fuera.
        if (e.relatedTarget && !wrap.contains(e.relatedTarget)) wrap._close();
      });
      input.addEventListener('input', () => show(input.value));
      input.addEventListener('click', () => show(input.value));
      wrap.addEventListener('keydown', async (e) => {
        if (e.key === 'Escape' && !grid.hidden) {
          e.preventDefault();
          wrap._close();
          input.focus();
        } else if (e.target === input && e.key === 'ArrowDown') {
          e.preventDefault();
          if (grid.hidden) await show(input.value);
          if (!grid.hidden) grid.querySelector('button')?.focus();
        } else if (grid.contains(e.target) && ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
          e.preventDefault();
          const buttons = Array.from(grid.querySelectorAll('button'));
          const index = buttons.indexOf(e.target);
          const step = e.key === 'ArrowUp' || e.key === 'ArrowLeft' ? -1 : 1;
          buttons[index + step]?.focus();
        }
      });
      grid.addEventListener('click', (e) => {
        const b = e.target.closest('[data-icon]');
        if (!b) return;
        const cls = b.dataset.icon;
        input.value = cls.split('fa-')[1];
        preview.innerHTML = `<i class="${esc(cls)}"></i>`;
        wrap._close();
        input.focus();
        onPick(cls);
      });
    }

    // ── Modal crear / editar ───────────────────────────────────────────
    function openModal(category) {
      const editing = !!category;
      const nameId = ui.id('category-name');
      const iconId = ui.id('category-icon');
      let icon = editing ? category.icon : '';
      const m = ui.modal(`
        <div class="modal-card modal-card--2xl catalog-modal catalog-modal--visible">
          <div class="catalog-modal__body catalog-modal__body--roomy">
            ${ui.modalHeader(editing ? 'Editar categoría' : 'Agregar nueva categoría')}
            <div class="catalog-modal__field">
              <label for="${nameId}" class="label-normal field__label">Nombre de la categoría <span class="req" aria-hidden="true">*</span></label>
              <input id="${nameId}" type="text" name="name" aria-required="true" value="${esc(editing ? category.name : '')}" placeholder="Introduzca el nombre de la categoría" maxlength="150"
                     class="input catalog-modal__input" />
            </div>
            <div class="catalog-modal__field">
              <label for="${iconId}" class="label-normal field__label">Ícono para la categoría</label>
              <div data-icon-picker></div>
            </div>
          </div>
          <div class="modal-footer">
            <button type="button" data-close class="btn btn--soft">Cancelar</button>
            <button type="button" data-save disabled class="btn btn--primary">${editing ? 'Guardar cambios' : 'Agregar categoría'}</button>
          </div>
        </div>`);
      const name = m.el.querySelector('[name=name]');
      const save = m.el.querySelector('[data-save]');
      const sync = () => (save.disabled = !name.value.trim());
      name.addEventListener('input', sync);
      sync();
      iconPicker(m.el.querySelector('[data-icon-picker]'), iconId, icon, (cls) => (icon = cls));

      save.addEventListener('click', () =>
        ui.busy(save, async () => {
          const payload = { name: name.value.trim(), icon };
          try {
            if (editing) await Hook.put(`${endpoint}/${category.id}`, payload);
            else await Hook.post(endpoint, payload);
            m.close();
            ui.toast('Cambios guardados');
            load();
          } catch (err) {
            ui.error(err, editing ? 'Error al actualizar categoría' : 'Error al crear categoría');
          }
        })
      );
    }

    return openModal;
  };
})();
