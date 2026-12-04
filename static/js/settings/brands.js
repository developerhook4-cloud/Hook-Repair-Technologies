/* Configuración → Inventario → Marcas (/api/:org/brands). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('brands');
  const canEdit = Hook.can('Catalogs.Update');
  const canDelete = Hook.can('Catalogs.Delete');

  const { load } = ui.crudPage({
    endpoint,
    container: document.getElementById('list'),
    labels: {
      loadError: 'No se pudieron cargar las marcas.',
      empty: 'No se encontraron marcas.',
      deleteTitle: 'Eliminar marca',
      deleteQuestion: '¿Está seguro de que desea eliminar la marca',
      deleted: 'Marca eliminada.',
      deletePreviewError: 'No se pudo consultar cuántos modelos se eliminarán.',
    },
    deletion: {
      async prepare(path) {
        const { modelCount } = await Hook.get(path + '/delete-impact');
        const detail = modelCount === 1 ? 'Se eliminará 1 modelo asociado.' : 'Se eliminarán ' + modelCount + ' modelos asociados.';
        return { path: path + '?modelCount=' + modelCount, detail };
      },
    },
    rowHtml: (b) => `
      <div class="card-row">
        <div class="card-row__text">
          <h2 class="label-normal card-row__title">${esc(b.name)}</h2>
          ${ui.statusPill(b.active)}
        </div>
        ${ui.cardButtons({ canEdit, canDelete, active: b.active })}
      </div>`,
    onAction(action, b, button) {
      if (action === 'edit') openModal(b);
      if (action === 'status') ui.toggleCatalogStatus(endpoint, b, button, load);
    },
  });

  function openModal(brand) {
    const editing = !!brand;
    const nameId = ui.id('brand-name');
    const m = ui.modal(`
      <div class="modal-card modal-card--2xl catalog-modal">
        <div class="catalog-modal__body">
          ${ui.modalHeader(editing ? 'Editar marca' : 'Agregar nueva marca')}
          <div class="catalog-modal__field">
            <label for="${nameId}" class="label-normal field__label">Nombre de la marca <span class="req" aria-hidden="true">*</span></label>
            <input id="${nameId}" type="text" name="name" aria-required="true" value="${esc(editing ? brand.name : '')}" placeholder="Introduzca el nombre de la marca" maxlength="150"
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

  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.hidden = !canEdit;
  if (addBtn && canEdit) addBtn.addEventListener('click', () => openModal(null));
  load();
})();
