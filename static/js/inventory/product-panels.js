(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

  Hook.productPanels = function ({ endpoint, statusPill }) {
    let filters = { name: '', category: '', brand: '', model: '', supplier: '' };
    let statusFilter = ''; // tarjetas "Bajo stock" / "Agotados"
    let statsRequest = 0;

    const openModal = Hook.productForm(endpoint);

    // ── Resumen (tarjetas de arriba) ────────────────────────────────────
    async function loadStats() {
      const id = ++statsRequest;
      try {
        const stats = await Hook.get(`${endpoint}/stats`);
        if (id !== statsRequest) return;
        document.getElementById('stProducts').textContent = stats.products.toLocaleString('es-MX');
        document.getElementById('stPieces').textContent = stats.pieces.toLocaleString('es-MX');
        document.getElementById('stValue').textContent = ui.money(stats.value);
        document.getElementById('stLow').textContent = stats.low;
        document.getElementById('stOut').textContent = stats.out;
      } catch (err) {
        if (id === statsRequest) ui.error(err, 'No se pudo cargar el resumen de productos.');
      }
    }
    function paintFilters() {
      document.querySelectorAll('#stats [data-status]').forEach((b) => b.classList.toggle('is-on', b.dataset.status === statusFilter));
      const n = Object.values(filters).filter(Boolean).length;
      const badge = document.getElementById('filterCount');
      badge.hidden = !n;
      badge.textContent = n;
    }

    async function withCatalogs(open, { includeModels = true } = {}) {
      let forbidden;
      const catalog = (name) => Hook.activeCatalog(Hook.org(name), {
        onForbidden: (err) => { forbidden ||= err; },
      });
      let catalogs;
      try {
        const [categories, brands, models, suppliers] = await Promise.all([
          catalog('categories'),
          catalog('brands'),
          includeModels ? catalog('models') : [],
          catalog('suppliers'),
        ]);
        catalogs = { categories, brands, models, suppliers };
      } catch (err) {
        ui.error(new Error(`No se pudieron cargar los catálogos de productos. ${err.message}`, { cause: err }));
        return;
      }
      if (forbidden) ui.error(new Error('No tienes permiso para consultar algunos catálogos de productos.', { cause: forbidden }));
      try {
        await open(catalogs);
      } catch (err) {
        ui.error(err, 'No se pudo abrir el formulario de productos.');
      }
    }

    async function openProduct(action, row, load) {
      try {
        const product = await Hook.get(`${endpoint}/${row.id}`);
        if (action === 'edit') await withCatalogs((catalogs) => openModal(product, catalogs, load));
        else openDetails(product);
      } catch (err) {
        ui.error(err, 'No se pudo cargar el producto.');
      }
    }

    const items = (arr) => arr.map((x) => ({ value: x.id, label: x.name }));

    // ── Filtros ─────────────────────────────────────────────────────────
    function openFilters({ categories, brands, suppliers }, { state, render }) {
      const temp = Object.assign({}, filters);
      const m = ui.modal(`
        <div class="modal-card modal-card--filters modal-card--visible">
          <div class="modal-top">
            <h2 class="heading-5">Filtros de inventario</h2>
            <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
          </div>
          <div class="modal-scroll modal-scroll--visible">
            <div class="form-grid form-grid--2-always" data-form>
              ${ui.field({ label: 'Nombre', name: 'name', value: temp.name, placeholder: 'Introducir nombre' })}
              ${ui.ddField({ label: 'Categoría', id: 'fCat' })}
              ${ui.ddField({ label: 'Marca', id: 'fBrand' })}
              ${ui.field({ label: 'Modelo', name: 'model', value: temp.model, placeholder: 'Buscar modelo' })}
              ${ui.ddField({ label: 'Distribuidor', id: 'fSup' })}
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-clear class="btn btn--muted">Limpiar</button>
            <button type="button" data-apply class="btn btn--primary">Aplicar filtros</button>
          </div>
        </div>`);
      const dCat = ui.dropdown(m.el.querySelector('#fCat'), { items: items(categories), value: temp.category || null, none: 'Todas', onChange: (v) => (temp.category = v || '') });
      const dBrand = ui.dropdown(m.el.querySelector('#fBrand'), { items: items(brands), value: temp.brand || null, none: 'Todas', placeholder: 'Seleccionar marca', onChange: (v) => (temp.brand = v || '') });
      const dSup = ui.dropdown(m.el.querySelector('#fSup'), { items: items(suppliers), value: temp.supplier || null, none: 'Todos', placeholder: 'Seleccionar distribuidor', up: true, onChange: (v) => (temp.supplier = v || '') });
      const form = m.el.querySelector('[data-form]');
      m.el.querySelector('[data-clear]').addEventListener('click', () => {
        Object.assign(temp, { name: '', category: '', brand: '', model: '', supplier: '' });
        form.querySelector('[name=name]').value = '';
        form.querySelector('[name=model]').value = '';
        [dCat, dBrand, dSup].forEach((d) => d.setValue(null));
      });
      m.el.querySelector('[data-apply]').addEventListener('click', () => {
        const f = ui.formValues(form);
        filters = Object.assign(temp, { name: f.name.trim(), model: f.model.trim() });
        state.page = 1;
        m.close();
        render();
      });
    }

    // ── Detalles ────────────────────────────────────────────────────────
    function openDetails(p) {
      const item = (label, value) =>
        `<div><span class="label-small detail-label">${esc(label)}</span><span class="body-normal detail-value">${esc(value)}</span></div>`;
      ui.modal(`
        <div class="modal-card modal-card--lg modal-card--tall modal-card--clip">
          <div class="modal-top modal-top--bordered">
            <div class="modal-top__title"><h2 class="heading-5">Detalles del producto</h2>${statusPill(p.status)}</div>
            <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
          </div>
          <div class="modal-scroll modal-scroll--stack">
            <div>
              <h3 class="label-normal section-label section-label--spaced">Información Principal</h3>
              <div class="detail-grid">
                ${item('ID', p.productNumber)}${item('UPC', p.upc || 'N/A')}${item('Nombre', p.name)}
                ${item('Categoría', p.categoryName || 'N/A')}${item('Marca', p.brandName || 'N/A')}${item('Modelos', (p.modelNames || []).join(', ') || 'N/A')}
                ${item('Proveedor', p.supplierName || 'N/A')}${item('Condición', p.condition || 'N/A')}${item('Dispositivo Asociado', p.modelName || 'N/A')}
              </div>
            </div>
            <div>
              <h3 class="label-normal section-label section-label--spaced">Inventario y Precios</h3>
              <div class="detail-grid">
                ${item('Stock actual', p.inStock)}${item('Stock mínimo', p.stockWarning)}${item('Punto de reorden', p.minimumReorderPoint)}
                ${item('Costo', ui.money(p.price))}${item('Precio General', ui.money(p.generalSalePrice))}${item('Precio Distribuidor', ui.money(p.distributorSalePrice))}
              </div>
            </div>
            ${
              p.isSerialized
                ? `<div>
                     <h3 class="label-normal section-label section-label--spaced">Números de Serie / IMEI</h3>
                     ${
                       (p.serialNumbers || []).length
                         ? `<div class="serial-box serial-box--detail"><div class="serial-box__grid">
                              ${p.serialNumbers.map((s, i) => `<div class="body-normal"><span class="label-small serial-num">#${i + 1}:</span> ${esc(s || 'Sin registrar')}</div>`).join('')}
                            </div></div>`
                         : '<p class="body-normal text-muted text-italic">No hay números de serie registrados para este producto.</p>'
                     }
                   </div>`
                : ''
            }
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cerrar</button>
          </div>
        </div>`);
    }

    function query() {
      return { active: true, name: filters.name, categoryId: filters.category, brandId: filters.brand,
        model: filters.model, supplierId: filters.supplier, status: statusFilter };
    }

    function bindFilters(page) {
      const { state } = page;
      document.querySelectorAll('#stats [data-status]').forEach((b) =>
        b.addEventListener('click', () => {
          statusFilter = statusFilter === b.dataset.status ? '' : b.dataset.status;
          state.page = 1;
          state.refresh();
        })
      );
      document.getElementById('filterBtn').addEventListener('click', () => withCatalogs((catalogs) => openFilters(catalogs, page), { includeModels: false }));
    }

    const openCreate = (load) => withCatalogs((catalogs) => openModal(null, catalogs, load));

    return { query, paintFilters, loadStats, bindFilters, openCreate, openProduct };
  };
})();
