(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

  Hook.movementDialogs = function ({ endpoint, types, typePill, load }) {
    function openCreate() {
      const quantityId = ui.id('movement-quantity');
      const reasonId = ui.id('movement-reason');
      const serialPrefix = ui.id('movement-serial');
      const cur = { productId: null, type: null, serials: [], picked: new Set() };
      let product = null;
      let productRequest = 0;
      const m = ui.modal(`
        <div class="modal-card modal-card--lg modal-card--visible">
          <div class="modal-body">
            ${ui.modalHeader('Nuevo movimiento')}
            <div class="form-grid form-grid--roomy" data-form>
              ${ui.ddField({ label: 'Producto', id: 'ddProduct', required: true })}
              ${ui.ddField({ label: 'Tipo de movimiento', id: 'ddType', required: true })}
              <div class="field">
                <label for="${quantityId}" class="label-normal field__label">Cantidad <span class="req" aria-hidden="true">*</span></label>
                <input type="number" id="${quantityId}" name="quantity" step="1" value="" placeholder="0"
                       class="input input--strong" />
                <span data-hint class="label-small field__hint"></span>
              </div>
              <div class="field field--span" data-serial-box hidden></div>
              <div class="field">
                <span class="label-normal field__label">Stock</span>
                <div data-preview class="body-normal stock-preview">—</div>
              </div>
              <div class="field field--span">
                <label for="${reasonId}" class="label-normal field__label">Motivo (Opcional)</label>
                <textarea id="${reasonId}" name="reason" rows="2" maxlength="500" placeholder="Ej. Conteo físico, merma, devolución..."
                          class="textarea"></textarea>
              </div>
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cancelar</button>
            <button type="button" data-save disabled class="btn btn--primary">Crear movimiento</button>
          </div>
        </div>`);
      const form = m.el.querySelector('[data-form]');
      const save = m.el.querySelector('[data-save]');
      const qty = form.querySelector('[name=quantity]');
      const hint = form.querySelector('[data-hint]');
      const preview = form.querySelector('[data-preview]');

      const serialBox = form.querySelector('[data-serial-box]');
      // Producto serializado: la entrada captura un IMEI por pieza; la salida elige IMEI disponibles (KAN-137).
      function paintSerials() {
        const q = parseInt(qty.value, 10);
        serialBox.hidden = !(product && product.isSerialized && (cur.type === 'Entry' || cur.type === 'Exit'));
        if (serialBox.hidden) return;
        if (cur.type === 'Entry') {
          const n = !isNaN(q) && q > 0 ? Math.min(q, 200) : 0;
          cur.serials.length = n;
          for (let i = 0; i < n; i++) if (cur.serials[i] === undefined) cur.serials[i] = '';
          serialBox.innerHTML = `<div class="serial-box">
            <p class="label-small serial-box__title">${n ? `Captura ${ui.serialCount(n)} para la entrada:` : 'Escribe la cantidad para capturar los IMEI o números de serie.'}</p>
            <div class="serial-box__grid serial-box__grid--inputs">
              ${cur.serials.map((s, i) => `<div class="serial-box__unit">
                <label for="${serialPrefix}-${i}" class="label-small detail-label">Unidad ${i + 1}</label>
                <input id="${serialPrefix}-${i}" type="text" data-serial="${i}" value="${esc(s)}" maxlength="100" placeholder="IMEI o Serie" class="body-small serial-box__input" />
              </div>`).join('')}
            </div>
          </div>`;
        } else {
          const list = product.serialNumbers || [];
          serialBox.innerHTML = `<div class="serial-box">
            <p class="label-small serial-box__title">${list.length ? 'Selecciona un IMEI o número de serie por cada pieza que sale:' : 'Este producto no tiene IMEI ni números de serie disponibles.'}</p>
            <div class="serial-box__grid">
              ${list.map((s) => `<label class="check"><input type="checkbox" data-pick value="${esc(s)}" ${cur.picked.has(s) ? 'checked' : ''} /> <span>${esc(s)}</span></label>`).join('')}
            </div>
          </div>`;
        }
      }
      serialBox.addEventListener('input', (e) => {
        if (e.target.dataset.serial !== undefined) cur.serials[Number(e.target.dataset.serial)] = e.target.value;
        sync(false);
      });
      serialBox.addEventListener('change', (e) => {
        if (e.target.dataset.pick === undefined) return;
        if (e.target.checked) cur.picked.add(e.target.value);
        else cur.picked.delete(e.target.value);
        if (cur.type === 'Exit') qty.value = cur.picked.size || '';
        sync(false);
      });

      function sync(repaint = true) {
        const serialized = !!(product && product.isSerialized);
        qty.readOnly = serialized && cur.type === 'Exit';
        if (repaint) paintSerials();
        const q = parseInt(qty.value, 10);
        hint.textContent = cur.type === 'Adjustment' ? 'En ajustes usa negativo para restar (ej. -2).' : cur.type ? 'Debe ser mayor a cero.' : '';
        let ok = !!product && !!cur.type && !isNaN(q) && (cur.type === 'Adjustment' ? q !== 0 : q > 0);
        if (serialized && cur.type === 'Adjustment') {
          ok = false;
          hint.textContent = 'Los productos serializados no admiten ajustes: usa entrada o salida con IMEI.';
        } else if (serialized && cur.type === 'Entry') {
          const vals = cur.serials.map((v) => v.trim().toLowerCase());
          if (vals.some((v) => !v) || new Set(vals).size !== vals.length) ok = false;
        } else if (serialized && cur.type === 'Exit') {
          if (cur.picked.size === 0) ok = false;
        }
        if (product) {
          const delta = isNaN(q) ? 0 : cur.type === 'Exit' ? -q : q;
          const next = product.inStock + (cur.type ? delta : 0);
          preview.innerHTML = `${product.inStock} → <strong class="${next < 0 ? 'text-error' : 'text-strong'}">${next}</strong>`;
          if (next < 0) ok = false;
        } else {
          preview.textContent = '—';
        }
        save.disabled = !ok;
      }

      const productSelect = ui.dropdown(m.el.querySelector('#ddProduct'), {
        loadOptions: ui.productOptions,
        searchPlaceholder: 'Buscar por nombre, UPC o ID',
        placeholder: 'Seleccionar producto',
        onChange: async (id) => {
          const request = ++productRequest;
          product = null;
          cur.productId = id;
          cur.serials = [];
          cur.picked.clear();
          sync();
          try {
            const detail = await Hook.get(Hook.org('products/' + id));
            if (request !== productRequest || !m.el.isConnected) return;
            product = detail;
            sync();
          } catch (err) {
            if (request !== productRequest || !m.el.isConnected) return;
            productSelect.setValue(null);
            ui.error(err, 'No se pudo cargar el producto.');
          }
        },
      });
      ui.dropdown(m.el.querySelector('#ddType'), { items: types, onChange: (v) => ((cur.type = v), (cur.serials = []), cur.picked.clear(), sync()) });
      qty.addEventListener('input', sync);

      function serialsToSend() {
        if (!product || !product.isSerialized) return undefined;
        if (cur.type === 'Entry') return cur.serials.map((v) => v.trim());
        if (cur.type === 'Exit') return [...cur.picked];
        return undefined;
      }

      save.addEventListener('click', () =>
        ui.busy(save, async () => {
          try {
            await Hook.post(endpoint, {
              productId: cur.productId,
              type: cur.type,
              quantity: parseInt(qty.value, 10),
              serials: serialsToSend(),
              reason: form.querySelector('[name=reason]').value.trim() || null,
            });
            m.close();
            ui.toastSaved(false);
            load();
          } catch (err) {
            ui.error(err, 'Error al crear movimiento');
          }
        })
      );
    }

    function openDetails(mv) {
      const item = (label, value) => `<div><span class="label-small detail-label">${esc(label)}</span><span class="body-normal detail-value">${esc(value)}</span></div>`;
      ui.modal(`
        <div class="modal-card modal-card--lg modal-card--tall modal-card--clip">
          <div class="modal-top modal-top--bordered">
            <div class="modal-top__title"><h2 class="heading-5">Detalles del movimiento</h2>${typePill(mv.type)}</div>
            <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
          </div>
          <div class="modal-scroll modal-scroll--stack">
            <div>
              <h3 class="label-normal section-label section-label--spaced">Información Principal</h3>
              <div class="detail-grid detail-grid--2">
                ${item('ID', mv.id)}${item('Producto', mv.productName)}${item('Fecha', ui.dateTime(mv.createdAtUtc))}${item('Motivo', mv.reason || 'N/A')}${item('Registró', mv.createdBy || 'Sin dato')}
              </div>
            </div>
            <div>
              <h3 class="label-normal section-label section-label--spaced">Inventario</h3>
              <div class="detail-grid detail-grid--3">
                ${item('Cantidad', mv.quantity)}${item('Cantidad anterior', mv.previousStock)}${item('Cantidad nueva', mv.currentStock)}
              </div>
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cerrar</button>
          </div>
        </div>`);
    }

    return { openCreate, openDetails };
  };
})();
