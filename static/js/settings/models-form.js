(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;

  Hook.deviceModelForm = function (endpoint, load) {
    async function openModal(model) {
      try {
        const brands = await Hook.activeCatalog(Hook.org('brands'));
        showModal(model, brands);
      } catch (err) {
        ui.error(err, 'No se pudieron cargar las opciones.');
      }
    }

    function showModal(model, brands) {
      const editing = !!model;
      let brandId = editing ? model.brandId : null;
      const m = ui.modal(`
        <div class="modal-card modal-card--sm catalog-modal--visible">
          <div class="modal-body">
            ${ui.modalHeader(editing ? 'Editar dispositivo' : 'Agregar dispositivo')}
            <div class="form-stack">
              ${ui.field({ label: 'Nombre', name: 'name', value: editing ? model.name : '', placeholder: 'Ej. iPhone 16', required: true })}
              ${ui.ddField({ label: 'Marca', id: 'ddBrand', required: true })}
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cancelar</button>
            <button type="button" data-save disabled class="btn btn--primary">${editing ? 'Guardar cambios' : 'Crear modelo'}</button>
          </div>
        </div>`);
      const name = m.el.querySelector('[name=name]');
      const save = m.el.querySelector('[data-save]');
      const sync = () => (save.disabled = !name.value.trim() || !brandId);
      const currentBrandMissing = editing && !brands.some((b) => b.id === model.brandId);
      const brandChoices = currentBrandMissing
        ? [...brands, { id: model.brandId, name: `${model.brandName} (inactiva)` }]
        : brands;
      ui.dropdown(m.el.querySelector('#ddBrand'), {
        items: brandChoices.map((b) => ({ value: b.id, label: b.name })),
        value: brandId,
        placeholder: 'Seleccionar marca',
        up: true,
        onChange: (v) => {
          brandId = v;
          sync();
        },
      });
      name.addEventListener('input', sync);
      sync();

      save.addEventListener('click', () =>
        ui.busy(save, async () => {
          const payload = { name: name.value.trim(), brandId };
          try {
            if (editing) await Hook.put(`${endpoint}/${model.id}`, payload);
            else await Hook.post(endpoint, payload);
            m.close();
            ui.toastSaved(editing);
            load();
          } catch (err) {
            ui.error(err, editing ? 'Error al actualizar modelo' : 'Error al crear modelo');
          }
        })
      );
    }

    return openModal;
  };
})();
