/* Configuración → Inventario → Marcas (/api/:org/brands). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('brands');
  const canEdit = Hook.can('Catalogs.Update');
  const canDelete = Hook.can('Catalogs.Delete');

  const state = ui.listState({
    perPage: 5,
    search: (r, t) => ui.norm(r.name).includes(t),
    render,
  });

  const list = ui.cardList(document.getElementById('list'), {
    emptyText: 'No se encontraron marcas.',
    rowHtml: (b) => `
      <div class="card-row">
        <div class="card-row__text">
          <h4 class="label-normal card-row__title">${esc(b.name)}</h4>
          ${ui.statusPill(b.active)}
        </div>
        ${ui.cardButtons({ canEdit, canDelete, active: b.active })}
      </div>`,
    onAction(action, b, button) {
      if (action === 'edit') openModal(b);
      if (action === 'delete') openDelete(b, button);
      if (action === 'status') ui.toggleCatalogStatus(endpoint, b, button, load);
    },
  });

  function render() {
    list.render(state.pageRows);
    ui.pagination(document.getElementById('pager'), { page: state.page, total: state.totalPages, onChange: (p) => state.goTo(p) });
  }

  async function load() {
    try {
      const rows = await Hook.get(endpoint);
      state.set(rows);
    } catch (err) {
      ui.error(err, 'No se pudieron cargar las marcas.');
    }
  }

  function openModal(brand) {
    const editing = !!brand;
    const m = ui.modal(`
      <div class="modal-card modal-card--2xl catalog-modal">
        <div class="catalog-modal__body">
          ${ui.modalHeader(editing ? 'Editar marca' : 'Agregar nueva marca')}
          <div class="catalog-modal__field">
            <label class="label-normal field__label">Nombre de la marca <span class="req">*</span></label>
            <input type="text" name="name" value="${esc(editing ? brand.name : '')}" placeholder="Introduzca el nombre de la marca" maxlength="150"
                   class="input catalog-modal__input" />
          </div>
        </div>
        <div class="modal-footer">
          <button type="button" data-close class="btn btn--soft">Cancelar</button>
          <button type="button" data-save disabled class="btn btn--primary">${editing ? 'Guardar cambios' : 'Crear marca'}</button>
        </div>
      </div>`);
    const name = m.el.querySelector('[name=name]');
    const save = m.el.querySelector('[data-save]');
    const sync = () => (save.disabled = !name.value.trim());
    name.addEventListener('input', sync);
    name.addEventListener('keydown', (e) => e.key === 'Enter' && !save.disabled && save.click());
    sync();

    save.addEventListener('click', () =>
      ui.busy(save, async () => {
        try {
          if (editing) await Hook.put(`${endpoint}/${brand.id}`, { name: name.value.trim() });
          else await Hook.post(endpoint, { name: name.value.trim() });
          m.close();
          ui.toast('Cambios guardados');
          load();
        } catch (err) {
          ui.error(err, editing ? 'Error al actualizar marca' : 'Error al crear marca');
        }
      })
    );
  }

  function openDelete(brand, button) {
    return ui.busy(button, async () => {
      const path = `${endpoint}/${brand.id}`;
      try {
        const { modelCount } = await Hook.get(`${path}/delete-impact`);
        const detail = modelCount === 1 ? 'Se eliminará 1 modelo asociado.' : `Se eliminarán ${modelCount} modelos asociados.`;
        ui.confirmDelete({
          title: 'Eliminar marca',
          message: '¿Está seguro de que desea eliminar la marca',
          name: brand.name,
          detail,
          onConfirm: async () => {
            await Hook.del(`${path}?modelCount=${modelCount}`);
            await load();
            ui.toast('Marca eliminada.');
          },
        });
      } catch (err) {
        ui.error(err, 'No se pudo consultar cuántos modelos se eliminarán.');
      }
    });
  }

  document.getElementById('addBtn')?.addEventListener('click', () => openModal(null));
  ui.bindSearch(document.getElementById('search'), state);
  load();
})();
