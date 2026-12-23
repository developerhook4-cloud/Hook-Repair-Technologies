(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;

  Hook.supplierForm = function (endpoint, load) {
    const emailRe = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;

    function openModal(supplier) {
      const phonesId = ui.id('supplier-phones');
      const editing = !!supplier;
      const s = supplier || {};
      let active = editing ? s.active : true;
      const m = ui.modal(`
        <div class="modal-card modal-card--sm modal-card--visible">
          <div class="modal-body">
            ${ui.modalHeader(editing ? 'Editar proveedor' : 'Nuevo proveedor')}
            <div class="form-stack form-stack--roomy" data-form>
              ${ui.field({ label: 'Nombre', name: 'name', value: s.name, placeholder: 'Ej. Tech Source', required: true })}
              <div class="field">
                <span id="${phonesId}" class="label-normal field__label">Teléfonos <span class="req" aria-hidden="true">*</span></span>
                <div data-phones role="group" aria-labelledby="${phonesId}"></div>
              </div>
              ${ui.field({ label: 'Email', name: 'email', type: 'email', value: s.email, placeholder: 'ejemplo@proveedor.com', required: true })}
              ${editing ? ui.ddField({ label: 'Estado', id: 'ddStatus' }) : ''}
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cancelar</button>
            <button type="button" data-save class="btn btn--primary">${editing ? 'Guardar cambios' : 'Crear proveedor'}</button>
          </div>
        </div>`);
      const form = m.el.querySelector('[data-form]');
      const save = m.el.querySelector('[data-save]');
      if (editing) {
        ui.dropdown(m.el.querySelector('#ddStatus'), {
          items: [
            { value: 'true', label: 'Activo' },
            { value: 'false', label: 'Inactivo' },
          ],
          value: String(active),
          up: true,
          onChange: (v) => (active = v === 'true'),
        });
      }
      ui.phoneInputs(form);
      const phoneList = ui.phoneList(m.el.querySelector('[data-phones]'), ui.phonesOf(s), { required: true });
      let formOk = false;
      const v = ui.validator(
        form,
        {
          name: [ui.rules.required],
          email: [ui.rules.required, [(x) => emailRe.test(x), 'El formato debe ser válido.']],
        },
        (ok) => {
          formOk = ok;
          save.disabled = !ok || !!phoneList.error();
        }
      );
      v.validate();
      // Cambios en la lista de teléfonos (el validador solo conoce los campos con nombre).
      form.addEventListener('input', () => (save.disabled = !formOk || !!phoneList.error()));

      save.addEventListener('click', () =>
        ui.busy(save, async () => {
          const f = ui.formValues(form);
          const payload = { name: f.name.trim(), phones: phoneList.get(), email: f.email.trim() };
          try {
            if (editing) {
              await Hook.put(`${endpoint}/${supplier.id}`, payload);
              if (active !== supplier.active) await Hook.patch(`${endpoint}/${supplier.id}/status`, { active });
            } else {
              await Hook.post(endpoint, payload);
            }
            m.close();
            ui.toastSaved(editing);
            load();
          } catch (err) {
            ui.error(err, editing ? 'Error al actualizar proveedor' : 'Error al crear proveedor');
          }
        })
      );
    }

    return openModal;
  };
})();
