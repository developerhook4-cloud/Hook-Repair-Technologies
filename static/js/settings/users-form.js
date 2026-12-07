(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;

  Hook.userForm = function (endpoint, load) {
    const emailRe = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;

    const plain = (label, name, value, placeholder, type = 'text') => `
      <div class="field">
        <label class="label-normal field__label">${label}</label>
        <input type="${type}" name="${name}" value="${ui.esc(value || '')}" placeholder="${ui.esc(placeholder)}" autocomplete="off"
               class="input" />
      </div>`;

    async function openModal(user) {
      try {
        const roles = await Hook.activeCatalog(Hook.org('roles'));
        showModal(user, roles);
      } catch (err) {
        ui.error(err, 'No se pudieron cargar las opciones.');
      }
    }

    function showModal(user, roles) {
      const editing = !!user;
      const u = user || {};
      const cur = { roleId: editing ? u.roleId : null, active: editing ? u.active : true };
      const m = ui.modal(`
        <div class="modal-card modal-card--sm modal-card--visible">
          <div class="modal-body">
            ${ui.modalHeader(editing ? 'Editar empleado' : 'Crear empleado')}
            <div class="form-stack form-stack--roomy" data-form>
              ${plain('Nombre', 'name', u.name, 'Nombre del empleado')}
              ${plain('Email', 'email', u.email, 'email@empresa.com', 'email')}
              <div class="field">
                <label class="label-normal field__label">${editing ? 'Nueva contraseña (opcional)' : 'Contraseña'}</label>
                <input type="password" name="password" placeholder="${editing ? 'Déjala vacía para no cambiarla' : 'Introduzca una contraseña'}" autocomplete="new-password"
                       class="input" />
                <span data-pass-hint class="label-small field__hint">${ui.PASSWORD_HINT}</span>
              </div>
              <div class="field">
                <label class="label-normal field__label">Confirmar contraseña</label>
                <input type="password" name="confirmPassword" placeholder="Confirme la contraseña" autocomplete="new-password"
                       class="input" />
                <span data-mismatch class="label-small field__error" hidden>Las contraseñas no coinciden.</span>
              </div>
              ${ui.ddField({ label: 'Rol', id: 'ddRole' })}
              ${editing ? ui.ddField({ label: 'Estado', id: 'ddStatus' }) : ''}
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cancelar</button>
            <button type="button" data-save class="btn btn--primary">${editing ? 'Guardar cambios' : 'Crear empleado'}</button>
          </div>
        </div>`);
      const form = m.el.querySelector('[data-form]');
      const save = m.el.querySelector('[data-save]');

      const valid = () => {
        const f = ui.formValues(form);
        const mismatch = !!(f.password || f.confirmPassword) && f.confirmPassword !== '' && f.password !== f.confirmPassword;
        form.querySelector('[data-mismatch]').hidden = !mismatch;
        const passErr = f.password ? ui.passwordError(f.password) : '';
        const hint = form.querySelector('[data-pass-hint]');
        hint.textContent = passErr || ui.PASSWORD_HINT;
        hint.className = `label-small ${passErr ? 'field__error' : 'field__hint'}`;
        const passOk = editing && !f.password ? !f.confirmPassword : !!f.password && !passErr && f.password === f.confirmPassword;
        return f.name.trim() !== '' && emailRe.test(f.email.trim()) && !!cur.roleId && passOk;
      };
      const sync = () => (save.disabled = !valid());

      ui.dropdown(m.el.querySelector('#ddRole'), {
        items: roles.map((r) => ({ value: r.id, label: r.name })),
        value: cur.roleId,
        placeholder: 'Seleccionar rol',
        up: true,
        onChange: (v) => {
          cur.roleId = v;
          sync();
        },
      });
      if (editing) {
        ui.dropdown(m.el.querySelector('#ddStatus'), {
          items: [
            { value: 'Activo', label: 'Activo' },
            { value: 'Inactivo', label: 'Inactivo' },
          ],
          value: cur.active ? 'Activo' : 'Inactivo',
          up: true,
          onChange: (v) => (cur.active = v === 'Activo'),
        });
      }
      form.addEventListener('input', sync);
      sync();

      save.addEventListener('click', () =>
        ui.busy(save, async () => {
          const f = ui.formValues(form);
          const payload = { name: f.name.trim(), email: f.email.trim(), roleId: cur.roleId };
          try {
            if (editing) {
              if (f.password) payload.password = f.password;
              await Hook.put(`${endpoint}/${user.id}`, payload);
              if (cur.active !== user.active) await Hook.patch(`${endpoint}/${user.id}/status`, { active: cur.active });
            } else {
              await Hook.post(endpoint, Object.assign(payload, { password: f.password, active: true }));
            }
            m.close();
            ui.toastSaved(editing);
            load();
          } catch (err) {
            ui.error(err);
          }
        })
      );
    }

    return openModal;
  };
})();
