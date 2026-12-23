(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

  Hook.productForm = function (endpoint) {
    const CONDITIONS = ['Nuevo', 'Reacondicionado', 'Usado'];

    const items = (arr) => arr.map((x) => ({ value: x.id, label: x.name }));

    // ── Crear / editar ──────────────────────────────────────────────────
    function openModal(product, { categories, brands, models, suppliers }, load) {
      const nameId = ui.id('product-name');
      const upcId = ui.id('product-upc');
      const compatibleId = ui.id('product-compatible');
      const serialPrefix = ui.id('product-serial');
      const editing = !!product;
      const p = product || {};
      const cur = {
        categoryId: p.categoryId || null,
        brandId: p.brandId || null,
        modelId: p.modelId || null,
        supplierId: p.supplierId || null,
        condition: p.condition || null,
        compatible: new Set((p.modelIds || []).filter((id) => id !== p.modelId)),
      };
      const num = (label, name, value, extra = '') => {
        const id = ui.id('product-number');
        return `
        <div class="field">
          <label for="${id}" class="label-normal field__label">${esc(label)}</label>
          <input id="${id}" type="number" name="${name}" value="${esc(value)}" step="any" min="0" ${extra}
                 class="input input--compact" />
        </div>`;
      };
      const ddf = (label, id, required, quick) => `
        <div class="field">
          <div class="field__label-row">
            ${ui.ddLabel(label, id, { required })}
            ${quick ? ui.quickAddBtn(quick[0], quick[1]) : ''}
          </div>
          <div id="${id}"></div>
        </div>`;
      const canCatalogs = Hook.can('Catalogs.Update');
      const canSuppliers = Hook.can('Suppliers.Update');

      const m = ui.modal(`
        <div class="modal-card modal-card--3xl modal-card--clip">
          <div class="modal-top modal-top--bordered">
            <h2 class="heading-5">${editing ? 'Editar producto' : 'Crear producto'}</h2>
            <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
          </div>
          <div class="modal-body" data-form>
            <div class="product-form">
              <div class="product-form__col">
                <h3 class="label-normal section-label">Información General</h3>
                <div class="field">
                  <label for="${nameId}" class="label-normal field__label">Nombre del producto <span class="req" aria-hidden="true">*</span></label>
                  <input type="text" id="${nameId}" name="name" maxlength="250" value="${esc(p.name || '')}" placeholder="Ej. Pantalla OLED iPhone 13"
                         class="input" />
                </div>
                <div class="form-grid form-grid--2-always">${ddf('Categoría', 'ddCat', true, canCatalogs && ['category', 'Nueva'])}${ddf('Marca', 'ddBrand', true, canCatalogs && ['brand', 'Nueva'])}</div>
                <div class="form-grid form-grid--2-always">${ddf('Dispositivo asociado', 'ddModel', false, canCatalogs && ['model', 'Nuevo'])}${ddf('Condición', 'ddCond')}</div>
                <div class="field">
                  <span id="${compatibleId}" class="label-normal field__label">Modelos compatibles</span>
                  <div data-compatible class="chip-box" role="group" aria-labelledby="${compatibleId}"></div>
                </div>
                <div class="form-grid form-grid--2-always">
                  ${ddf('Proveedor', 'ddSupplier', false, canSuppliers && ['supplier', 'Nuevo'])}
                  <div class="field">
                    <label for="${upcId}" class="label-normal field__label">UPC</label>
                    <input id="${upcId}" type="text" value="${esc(p.upc || '')}" placeholder="Se genera al guardar" readonly
                           class="input" />
                  </div>
                </div>
              </div>

              <div class="product-form__col product-form__col--side">
                <h3 class="label-normal section-label">Precios e Inventario</h3>
                <div class="product-form__trio">
                  ${num('Costo ($)', 'price', editing ? p.price : 0)}
                  ${num('P. General ($)', 'generalSalePrice', editing ? p.generalSalePrice : 0)}
                  ${num('P. Distrib. ($)', 'distributorSalePrice', editing ? p.distributorSalePrice : 0)}
                </div>
                <p data-price-warning class="label-small field__hint" role="status" hidden>Aviso: el precio de venta es menor al costo; se perderá dinero en cada venta.</p>
                <div class="product-form__trio">
                  ${num(editing ? 'Stock actual' : 'Stock Inicial', 'inStock', editing ? p.inStock : 0, editing ? 'disabled title="El stock cambia con los movimientos de inventario"' : 'max="1000000"')}
                  ${num('Stock mínimo', 'stockWarning', editing ? p.stockWarning : 0)}
                  ${num('Punto de reorden', 'minimumReorderPoint', editing ? p.minimumReorderPoint : 0)}
                </div>
                <div class="product-form__serial">
                  <label class="label-normal check${editing ? ' is-disabled' : ''}">
                    <input type="checkbox" name="isSerialized" ${p.isSerialized ? 'checked' : ''} ${editing ? 'disabled' : ''}
                           class="checkbox" />
                    Inventario Serializado (Requerir IMEI/Serie)
                  </label>
                  <div data-serials class="serial-box" hidden></div>
                </div>
                ${editing ? '<p class="label-small field__hint">El stock se ajusta desde Inventario → Movimientos.</p>' : ''}
              </div>
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cancelar</button>
            <button type="button" data-save disabled class="btn btn--primary">${editing ? 'Guardar cambios' : 'Crear producto'}</button>
          </div>
        </div>`);

      const form = m.el.querySelector('[data-form]');
      const save = m.el.querySelector('[data-save]');
      const serialBox = m.el.querySelector('[data-serials]');
      const compatBox = m.el.querySelector('[data-compatible]');
      let serials = (p.serialNumbers || []).slice();

      const valid = () => form.querySelector('[name=name]').value.trim() !== '' && !!cur.categoryId && !!cur.brandId;
      // Aviso no bloqueante: precio general o distribuidor por debajo del costo.
      const priceWarning = m.el.querySelector('[data-price-warning]');
      const paintPriceWarning = () => {
        const n = (name) => Number(form.querySelector(`[name=${name}]`).value);
        const cost = n('price');
        priceWarning.hidden = !(n('generalSalePrice') < cost || n('distributorSalePrice') < cost);
      };
      const sync = () => {
        save.disabled = !valid();
        paintPriceWarning();
      };

      const brandModels = () => models.filter((x) => !cur.brandId || x.brandId === cur.brandId);
      function paintCompatible() {
        const focused = compatBox.contains(document.activeElement) ? document.activeElement.dataset.model : null;
        const list = brandModels().filter((x) => x.id !== cur.modelId);
        compatBox.innerHTML = list.length
          ? list
              .map((x) => {
                const on = cur.compatible.has(x.id);
                return `<button type="button" data-model="${x.id}" aria-pressed="${on}" class="label-small chip${on ? ' is-on' : ''}">${esc(x.name)}</button>`;
              })
              .join('')
          : `<span class="body-normal chip-box__empty">${cur.brandId ? 'Esta marca no tiene más modelos.' : 'Selecciona una marca para ver sus modelos.'}</span>`;
        if (focused) Array.from(compatBox.querySelectorAll('[data-model]')).find((button) => button.dataset.model === focused)?.focus({ preventScroll: true });
      }
      compatBox.addEventListener('click', (e) => {
        const b = e.target.closest('[data-model]');
        if (!b) return;
        const id = b.dataset.model;
        cur.compatible.has(id) ? cur.compatible.delete(id) : cur.compatible.add(id);
        paintCompatible();
      });

      const ddCat = ui.dropdown(m.el.querySelector('#ddCat'), { items: items(categories), value: cur.categoryId, onChange: (v) => ((cur.categoryId = v), sync()) });
      const ddModel = ui.dropdown(m.el.querySelector('#ddModel'), {
        items: items(brandModels()),
        value: cur.modelId,
        none: 'Ninguno',
        onChange: (v) => {
          cur.modelId = v;
          cur.compatible.delete(v);
          paintCompatible();
        },
      });
      const ddBrand = ui.dropdown(m.el.querySelector('#ddBrand'), {
        items: items(brands),
        value: cur.brandId,
        onChange: (v) => {
          cur.brandId = v;
          if (cur.modelId && !brandModels().some((x) => x.id === cur.modelId)) cur.modelId = null;
          [...cur.compatible].forEach((id) => !brandModels().some((x) => x.id === id) && cur.compatible.delete(id));
          ddModel.setItems(items(brandModels()));
          ddModel.setValue(cur.modelId);
          paintCompatible();
          sync();
        },
      });
      ui.dropdown(m.el.querySelector('#ddCond'), { items: CONDITIONS.map((c) => ({ value: c, label: c })), value: cur.condition, none: 'Sin especificar', onChange: (v) => (cur.condition = v) });
      const ddSupplier = ui.dropdown(m.el.querySelector('#ddSupplier'), { items: items(suppliers), value: cur.supplierId, none: 'Ninguno', up: true, onChange: (v) => (cur.supplierId = v) });
      paintCompatible();

      // Alta rápida de categoría, marca, modelo y proveedor sin salir del formulario
      m.el.addEventListener('click', (e) => {
        const b = e.target.closest('[data-quick-add]');
        if (!b) return;
        const kind = b.dataset.quickAdd;
        if (kind === 'category') {
          ui.quickAdd({
            title: 'Nueva categoría',
            createLabel: 'Crear categoría',
            fields: [{ name: 'name', label: 'Nombre', placeholder: 'Ej. Pantallas', required: true }],
            save: async (v) => ({ id: (await Hook.post(Hook.org('categories'), { name: v.name, icon: '' })).id, name: v.name, active: true }),
            onCreated: (rec) => {
              categories.push(rec);
              ddCat.setItems(items(categories));
              ddCat.setValue(rec.id, false);
            },
          });
        } else if (kind === 'brand') {
          ui.quickAdd({
            title: 'Nueva marca',
            createLabel: 'Crear marca',
            fields: [{ name: 'name', label: 'Nombre', placeholder: 'Ej. Apple', required: true }],
            save: async (v) => ({ id: (await Hook.post(Hook.org('brands'), { name: v.name })).id, name: v.name, active: true }),
            onCreated: (rec) => {
              brands.push(rec);
              ddBrand.setItems(items(brands));
              ddBrand.setValue(rec.id, false);
            },
          });
        } else if (kind === 'model') {
          const brand = brands.find((x) => x.id === cur.brandId);
          if (!brand) return ui.toast('Primero selecciona la marca del dispositivo.', 'error');
          ui.quickAdd({
            title: 'Nuevo modelo',
            createLabel: 'Crear modelo',
            note: `Marca: ${brand.name}`,
            fields: [{ name: 'name', label: 'Modelo', placeholder: 'Ej. iPhone 16', required: true }],
            save: async (v) => ({
              id: (await Hook.post(Hook.org('models'), { name: v.name, brandId: brand.id })).id,
              name: v.name,
              brandId: brand.id,
              brandName: brand.name,
              active: true,
            }),
            onCreated: (rec) => {
              models.push(rec);
              ddModel.setItems(items(brandModels()));
              ddModel.setValue(rec.id, false);
            },
          });
        } else if (kind === 'supplier') {
          ui.quickAdd({
            title: 'Nuevo proveedor',
            createLabel: 'Crear proveedor',
            fields: [
              { name: 'name', label: 'Nombre', placeholder: 'Ej. Tech Source', required: true },
              { name: 'phone1', label: 'Teléfono', placeholder: '662 481 9204', required: true, phone: true },
              { name: 'email', label: 'Email', type: 'email', placeholder: 'ejemplo@proveedor.com', required: true },
            ],
            validate: (v) => (!ui.isPhone(v.phone1) ? 'El teléfono debe tener exactamente 10 dígitos.' : !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(v.email) ? 'El email no es válido.' : ''),
            save: async (v) => ({ id: (await Hook.post(Hook.org('suppliers'), v)).id, name: v.name, active: true }),
            onCreated: (rec) => {
              suppliers.push(rec);
              ddSupplier.setItems(items(suppliers));
              ddSupplier.setValue(rec.id, false);
            },
          });
        }
      });

      // IMEI / series: un campo por cada pieza del stock inicial
      function paintSerials() {
        const serialized = form.querySelector('[name=isSerialized]').checked;
        const stock = Math.max(0, parseInt(form.querySelector('[name=inStock]').value || '0', 10) || 0);
        if (editing) {
          serialBox.hidden = !(p.isSerialized && serials.length);
          serialBox.innerHTML = `<p class="label-small serial-box__title">IMEI y números de serie registrados:</p>
            <div class="body-small serial-box__grid">${serials.map((s, i) => `<div><span class="serial-num">#${i + 1}:</span> ${esc(s)}</div>`).join('')}</div>`;
          return;
        }
        // Recorta antes de salir: con stock 0 no debe quedar ningún IMEI capturado.
        serials = serials.slice(0, stock);
        serialBox.hidden = !(serialized && stock > 0);
        if (serialBox.hidden) return;
        while (serials.length < stock) serials.push('');
        serialBox.innerHTML = `
          <p class="label-small serial-box__title">Captura ${ui.serialCount(stock)} para el stock inicial:</p>
          <div class="serial-box__grid serial-box__grid--inputs">
            ${serials
              .map(
                (s, i) => `<div class="serial-box__unit">
                  <label for="${serialPrefix}-${i}" class="label-small detail-label">Unidad ${i + 1}</label>
                  <input id="${serialPrefix}-${i}" type="text" data-serial="${i}" value="${esc(s)}" placeholder="IMEI o Serie" class="body-small serial-box__input" />
                </div>`
              )
              .join('')}
          </div>`;
      }
      serialBox.addEventListener('input', (e) => {
        const i = e.target.dataset.serial;
        if (i !== undefined) serials[Number(i)] = e.target.value;
      });
      form.querySelector('[name=isSerialized]').addEventListener('change', paintSerials);
      form.querySelector('[name=inStock]').addEventListener('change', paintSerials);
      form.addEventListener('input', (e) => !e.target.dataset.serial && sync());
      paintSerials();
      sync();

      save.addEventListener('click', () =>
        ui.busy(save, async () => {
          const f = ui.formValues(form);
          const numOr0 = (v) => (v === '' || isNaN(Number(v)) ? 0 : Number(v));
          const payload = {
            name: f.name.trim(),
            categoryId: cur.categoryId,
            brandId: cur.brandId,
            modelId: cur.modelId,
            modelIds: [cur.modelId, ...cur.compatible].filter(Boolean),
            supplierId: cur.supplierId,
            condition: cur.condition,
            inStock: Math.trunc(numOr0(f.inStock)),
            stockWarning: Math.trunc(numOr0(f.stockWarning)),
            minimumReorderPoint: Math.trunc(numOr0(f.minimumReorderPoint)),
            price: Math.round(numOr0(f.price) * 100) / 100,
            generalSalePrice: Math.round(numOr0(f.generalSalePrice) * 100) / 100,
            distributorSalePrice: Math.round(numOr0(f.distributorSalePrice) * 100) / 100,
            isSerialized: editing ? p.isSerialized : f.isSerialized,
            // Un producto serializado lleva un IMEI por pieza del stock; si no es serializado o el stock es 0, ninguno.
            serialNumbers: editing || !f.isSerialized ? [] : serials.slice(0, Math.max(0, Math.trunc(numOr0(f.inStock)))).map((s) => s.trim()).filter(Boolean),
            active: true,
          };
          try {
            if (editing) await Hook.put(`${endpoint}/${p.id}`, payload);
            else await Hook.post(endpoint, payload);
            m.close();
            ui.toastSaved(editing);
            load();
          } catch (err) {
            ui.error(err, editing ? 'Error al editar producto' : 'Error al crear producto');
          }
        })
      );
    }

    return openModal;
  };
})();
