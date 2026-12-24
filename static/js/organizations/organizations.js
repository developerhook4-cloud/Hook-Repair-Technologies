/* Organizaciones (vista de plataforma): /api/organizations. */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = '/api/organizations';
  const canUpdate = Hook.can('Organizations.Update');
  const canDelete = Hook.can('Organizations.Delete');

  let selected = null;
  let userState = null;
  const state = ui.listState({ endpoint, render: renderList, error: 'Error al cargar organizaciones' });

  // ── Tabla genérica (app-table) ──────────────────────────────────────
  function appTable(columns, rows, { selectedId, onRow, onAction, sortState, compact = false } = {}) {
    const head = columns
      .map((c) => {
        const sorted = sortState && sortState.sortKey === c.key;
        const direction = sortState?.sortDir === 'desc' ? 'descending' : 'ascending';
        const label = sortState
          ? `<button type="button" class="org-table__sort" data-sort="${c.key}">${esc(c.label)} ${ui.icon(sorted && direction === 'descending' ? 'arrow-down' : 'arrow-up', 'data-table__sort-icon' + (sorted ? ' is-active' : ''))}</button>`
          : c.type === 'action' ? '<span class="sr-only">Acciones</span>' : esc(c.label);
        return `<th scope="col" ${sorted ? `aria-sort="${direction}"` : ''} class="org-table__th${c.type === 'action' ? ' is-right' : ''}">${label}</th>`;
      })
      .join('');
    const body = rows.length
      ? rows
          .map((r, i) => {
            const cells = columns
              .map((c) => {
                let v;
                if (c.type === 'badge') {
                  v = `<span class="${compact ? 'label-small' : 'label-normal'} org-badge ${r[c.key] ? 'org-badge--on' : 'org-badge--off'}">${r[c.key] ? 'Activo' : 'Inactivo'}</span>`;
                } else if (c.type === 'action') {
                  v = `<div class="org-table__actions">
                         ${canUpdate ? `<button type="button" data-act="edit" class="org-table__btn org-table__btn--edit" aria-label="Editar" title="Editar">${ui.icon('pencil')}</button>` : ''}
                         ${canDelete && !Hook.isOwnUser(r) ? `<button type="button" data-act="delete" class="org-table__btn org-table__btn--delete" aria-label="Eliminar" title="Eliminar">${ui.icon('trash-can')}</button>` : ''}
                       </div>`;
                } else if (onRow && c.key === 'name') {
                  v = `<button type="button" class="org-table__select" data-org-select="${esc(r.id)}" aria-controls="orgDetail" aria-expanded="${r.id === selectedId}">${esc(r.name)}</button>`;
                } else {
                  v = `<span>${esc(r[c.key])}</span>`;
                }
                return `<td class="body-small org-table__td${c.type === 'action' ? ' is-right' : ''}${c.type !== 'action' && c.type !== 'badge' ? ' is-text' : ''}">${v}</td>`;
              })
              .join('');
            return `<tr data-i="${i}" class="org-table__row${selectedId && selectedId === r.id ? ' is-selected' : ''}">${cells}</tr>`;
          })
          .join('')
      : `<tr><td colspan="${columns.length}" class="body-normal org-table__empty">No hay datos para mostrar</td></tr>`;
    const el = ui.el(`
      <div class="org-table${compact ? ' org-table--compact' : ''}">
        <table class="org-table__table">
          <thead class="heading-6 org-table__thead"><tr>${head}</tr></thead>
          <tbody class="org-table__tbody">${body}</tbody>
        </table>
      </div>`);
    el.addEventListener('click', (e) => {
      const sort = e.target.closest('[data-sort]');
      if (sort && sortState) return sortState.sortBy(sort.dataset.sort);
      const tr = e.target.closest('tr[data-i]');
      if (!tr) return;
      const row = rows[Number(tr.dataset.i)];
      const act = e.target.closest('[data-act]');
      if (act) {
        e.stopPropagation();
        if (onAction) onAction(act.dataset.act, row);
      } else if (onRow) onRow(row);
    });
    return el;
  }

  // ── Lista ───────────────────────────────────────────────────────────
  const orgColumns = [
    { key: 'name', label: 'Nombre' },
    { key: 'email', label: 'Email' },
    { key: 'phone1', label: 'Teléfono' },
    { key: 'employees', label: 'Empleados' },
    { key: 'active', label: 'Estado', type: 'badge' },
  ];

  function renderList() {
    const box = document.getElementById('orgTable');
    box.replaceChildren(appTable(orgColumns, state.pageRows, { selectedId: selected?.id, onRow: selectOrg, sortState: state }));
    ui.pagination(document.getElementById('orgPager'), { page: state.page, total: state.totalPages, onChange: (p) => state.goTo(p) });
  }

  async function load() {
    await state.refresh();
    if (selected) selected = state.pageRows.find((o) => o.id === selected.id) || selected;
    renderDetail();
  }

  // ── Detalle ─────────────────────────────────────────────────────────
  function selectOrg(org) {
    const previous = selected;
    selected = org;
    userState = org && ui.listState({
      endpoint: `${endpoint}/${org.id}/users`,
      error: 'Error al cargar usuarios',
      render: (loaded) => {
        if (userState === loaded) renderUsers();
      },
    });
    renderList();
    renderDetail();
    if (userState) {
      document.querySelector('[data-close-detail]').focus({ preventScroll: true });
      userState.refresh();
    } else if (previous) {
      Array.from(document.querySelectorAll('[data-org-select]')).find((button) => button.dataset.orgSelect === previous.id)?.focus();
    }
  }

  function renderDetail() {
    const panel = document.getElementById('orgDetail');
    const list = document.getElementById('orgListPanel');
    list.classList.toggle('has-detail', !!selected);
    panel.hidden = !selected;
    if (!selected) return;
    const o = selected;
    const a = o.address || {};
    panel.innerHTML = `
      <button type="button" data-close-detail class="org-detail__close" aria-label="Cerrar">${ui.icon('xmark')}</button>
      <div class="org-detail__head"><h2 class="org-detail__name">${esc(o.name)}</h2></div>
      <div class="org-detail__info">
        <div class="org-detail__group">
          <p class="label-normal">Contacto:</p>
          <div class="org-detail__line">${ui.icon('envelope', 'org-detail__icon')} ${esc(o.email)}</div>
          ${
            ui.phonesOf(o)
              .map((p) => `<div class="org-detail__line" title="${esc(ui.phoneKindLabel(p.kind))}">${ui.icon(p.kind === 'fijo' ? 'phone' : 'mobile-screen', 'org-detail__icon')} ${esc(p.number)} <span class="label-small phone-list__kind">(${esc(ui.phoneKindLabel(p.kind))}${p.isPrimary ? ', principal' : ''})</span></div>`)
              .join('') || `<div class="org-detail__line" title="Teléfono">${ui.icon('phone', 'org-detail__icon')} Teléfono no registrado</div>`
          }
          <div class="org-detail__line">${ui.icon('link', 'org-detail__icon')} ${esc(o.website || 'No registrado')}</div>
        </div>
        <div class="org-detail__group">
          <p class="label-normal">Ubicación:</p>
          <div class="org-detail__line org-detail__line--top">${ui.icon('location-dot', 'org-detail__icon')}
            <div>
              <p>${esc(a.address || 'No registrado')}</p>
              ${a.neighborhood ? `<p>Col. ${esc(a.neighborhood)}</p>` : ''}
              <p>${esc(a.city || 'No registrada')}, ${esc(a.state || 'No registrado')}</p>
              <p>C.P. ${esc(a.postCode || 'No registrado')}</p>
              <p>${esc(a.country || '')}</p>
            </div>
          </div>
        </div>
      </div>
      <div class="org-detail__users-head">
        <h3 class="org-detail__users-title">Usuarios</h3>
        ${canUpdate ? `<button type="button" data-add-user class="btn btn--primary-dark org-detail__add" aria-label="Crear usuario">${ui.icon('plus')}<span class="org-detail__add-text">Crear usuario</span></button>` : ''}
      </div>
      <div class="org-detail__users" data-users></div>
      <div data-users-pager></div>
      <div class="org-detail__footer">
        <div class="org-detail__actions">
          ${canUpdate ? `<button type="button" data-edit-org class="btn btn--light btn--lg btn--block">Modificar</button>` : ''}
          ${canDelete && !o.isPlatform ? `<button type="button" data-toggle-org class="btn btn--primary-dark btn--lg btn--block">${o.active ? 'Desactivar' : 'Activar'}</button>` : ''}
        </div>
      </div>`;
    renderUsers();
    panel.querySelector('[data-close-detail]').addEventListener('click', () => selectOrg(null));
    const addUser = panel.querySelector('[data-add-user]');
    if (addUser) addUser.addEventListener('click', () => openUserModal(null));
    const editOrg = panel.querySelector('[data-edit-org]');
    if (editOrg) editOrg.addEventListener('click', () => openOrgModal(o));
    const toggleOrg = panel.querySelector('[data-toggle-org]');
    if (toggleOrg) toggleOrg.addEventListener('click', () => openToggleOrg(o));
  }

  function renderUsers() {
    if (!userState) return;
    const panel = document.getElementById('orgDetail');
    const columns = [
      { key: 'name', label: 'Usuario' },
      { key: 'role', label: 'Rol' },
      { key: 'active', label: 'Estado', type: 'badge' },
    ];
    if (canUpdate || canDelete) columns.push({ key: 'actions', label: '', type: 'action' });
    panel.querySelector('[data-users]').replaceChildren(appTable(columns, userState.pageRows, { onAction: userAction, compact: true }));
    ui.pagination(panel.querySelector('[data-users-pager]'), {
      page: userState.page, total: userState.totalPages, onChange: (p) => userState.goTo(p), goTo: false,
    });
  }

  // ── Modales (app-modal) ─────────────────────────────────────────────
  function appModal(title, body, size = 'md') {
    return ui.modal(
      `<div class="modal-card ${size === 'sm' ? 'modal-card--sm' : 'modal-card--lg'} org-modal">
         <div class="org-modal__head">
           <h3 class="org-modal__title">${esc(title)}</h3>
           <button type="button" data-close class="org-modal__close" aria-label="Cerrar">${ui.icon('xmark')}</button>
         </div>
         <div class="org-modal__body">${body}</div>
       </div>`,
      { overlay: 'modal-overlay--dark' }
    );
  }

  const input = (label, name, value = '', type = 'text', extra = '') => {
    const id = ui.id('organization-field');
    return `
    <div class="form-field">
      <label for="${id}" class="label-normal form-field__label">${esc(label)}</label>
      <input id="${id}" type="${type}" name="${name}" value="${esc(value || '')}" ${type === 'password' ? 'autocomplete="new-password"' : ''} ${extra}
             aria-describedby="${id}-error"
             class="form-field__input" />
      <small id="${id}-error" data-error-for="${name}" class="label-small form-field__error" hidden></small>
    </div>`;
  };

  const buttons = (saveText) => `
    <div class="org-modal__buttons org-modal__buttons--bordered">
      <button type="button" data-close class="btn btn--light btn--lg">Cancelar</button>
      <button type="submit" data-save class="btn btn--success btn--lg">${esc(saveText)}</button>
    </div>`;

  function openOrgModal(org) {
    const editing = !!org;
    const phonesId = ui.id('organization-phones');
    const o = org || {};
    const a = o.address || {};
    const m = appModal(
      editing ? 'Editar Organización' : 'Nueva Organización',
      `<form class="org-modal__form" novalidate>
         <section><div class="form-grid form-grid--sm">
           ${input('Nombre *', 'name', o.name)}
           ${input('Email *', 'email', o.email, 'email')}
           <div class="span-all field"><span id="${phonesId}" class="label-normal field__label">Teléfonos</span><div data-phones role="group" aria-labelledby="${phonesId}"></div></div>
           <div class="span-all">${input('Página Web', 'website', o.website, 'text', 'placeholder="https://www.ejemplo.com"')}</div>
         </div></section>
         <div class="org-modal__divider"></div>
         <section><h4 class="heading-6 org-modal__section-title">Ubicación</h4><div class="form-grid form-grid--sm">
           <div class="span-all">${input('Dirección', 'address', a.address, 'text', 'placeholder="Calle y número"')}</div>
           ${input('Código Postal', 'postCode', a.postCode, 'text', 'inputmode="numeric" maxlength="10"')}${input('Colonia', 'neighborhood', a.neighborhood)}
           ${input('Ciudad', 'city', a.city)}${input('Estado', 'state', a.state)}
           ${input('País', 'country', a.country || (editing ? '' : 'México'))}
         </div></section>
         ${buttons(editing ? 'Guardar cambios' : 'Crear organización')}
       </form>`
    );
    const form = m.el.querySelector('form');
    const save = m.el.querySelector('[data-save]');
    ui.phoneInputs(form);
    const phoneList = ui.phoneList(m.el.querySelector('[data-phones]'), ui.phonesOf(o));
    let formOk = false;
    ui.addressAutofill(form);
    const v = ui.validator(
      form,
      {
        name: [ui.rules.required,ui.rules.organizationName],
        email: [ui.rules.required, ui.rules.email],
        postCode: [ui.rules.pattern(/^[0-9]+$/)],
        website: [ui.rules.url],
      },
      (ok) => {
        formOk = ok;
        save.disabled = !ok || !!phoneList.error();
      }
    );
    v.validate();
    // Cambios en la lista de teléfonos (el validador solo conoce los campos con nombre).
    form.addEventListener('input', () => (save.disabled = !formOk || !!phoneList.error()));
    form.addEventListener('submit', (e) => {
      e.preventDefault();
      if (!v.validate(true) || phoneList.error()) return;
      ui.busy(save, async () => {
        const f = ui.formValues(form);
        const payload = {
          name: f.name.trim(),
          email: f.email.trim(),
          phones: phoneList.get(),
          website: (f.website || '').trim(),
          address: {
            address: (f.address || '').trim(),
            neighborhood: (f.neighborhood || '').trim(),
            city: (f.city || '').trim(),
            state: (f.state || '').trim(),
            postCode: (f.postCode || '').trim(),
            country: (f.country || '').trim(),
          },
          active: editing ? o.active : true,
        };
        try {
          if (editing) await Hook.put(`${endpoint}/${o.id}`, payload);
          else await Hook.post(endpoint, payload);
          m.close();
          ui.toastSaved(editing);
        } catch (err) {
          ui.error(err, editing ? 'Error al actualizar organización' : 'Error al crear organización');
          return;
        }
        if (editing) {
          try {
            const updated = await Hook.get(`${endpoint}/${o.id}`);
            if (selected?.id === updated.id) selected = updated;
          } catch (err) {
            ui.error(err, 'No se pudo recargar la organización actualizada.');
          }
        }
        load();
      });
    });
  }

  async function openUserModal(user) {
    const org = selected;
    if (!org) return;
    const editing = !!user;
    let active = editing ? user.active : true;
    // Roles de esa organización: solo los activos (más el actual del usuario, si ya no lo está).
    let roles;
    try {
      roles = await Hook.activeCatalog(`${endpoint}/${org.id}/roles`);
    } catch (err) {
      return ui.error(err, 'Error al cargar los roles');
    }
    const roleItems = roles.slice();
    if (editing && !roleItems.some((r) => r.id === user.roleId)) {
      roleItems.push({ id: user.roleId, name: user.roleName });
    }
    // Preselecciona "Administrador" por comodidad; el servidor exige siempre un roleId.
    let roleId = editing
      ? user.roleId
      : (roleItems.find((r) => String(r.name).toLowerCase() === 'administrador') || roleItems[0] || {}).id;
    // El servidor solo acepta el correo y la contraseña propios desde Perfil.
    const own = editing && Hook.isOwnUser(user);
    const ownAttrs = 'readonly placeholder="Se cambia en Perfil"';
    const passwordAttrs = editing ? 'placeholder="Déjala vacía para no cambiarla"' : '';
    const m = appModal(
      editing ? 'Editar empleado' : 'Nuevo empleado',
      `<form class="form-stack" novalidate>
         <p class="org-modal__intro">${editing ? 'Editar un usuario' : 'Registrar un nuevo usuario'} de la organización <strong>${esc(org.name)}</strong>.</p>
         ${input('Nombre completo', 'name', editing ? user.name : '')}
         ${input('Email', 'email', editing ? user.email : '', 'email', own ? ownAttrs : '')}
         <div class="form-field">${ui.ddLabel('Rol', 'ddUserRole', { className: 'label-normal form-field__label' })}<div id="ddUserRole"></div></div>
         ${input(editing ? 'Nueva contraseña (opcional)' : 'Contraseña', 'password', '', 'password', own ? ownAttrs : passwordAttrs)}
         <span class="label-small field__hint org-modal__hint">${ui.PASSWORD_HINT}</span>
         ${input('Confirmar contraseña', 'confirmPassword', '', 'password', own ? ownAttrs : '')}
         ${editing ? `<div class="form-field">${ui.ddLabel('Estado', 'ddUserStatus', { className: 'label-normal form-field__label' })}<div id="ddUserStatus"></div></div>` : ''}
         ${editing && user.twoFactor && !own ? ui.twoFactorResetBtn() : ''}
         <div class="org-modal__buttons">
           <button type="button" data-close class="btn btn--light btn--lg">Cancelar</button>
           <button type="submit" data-save class="btn btn--success btn--lg">${editing ? 'Guardar cambios' : 'Crear empleado'}</button>
         </div>
       </form>`,
      'sm'
    );
    const form = m.el.querySelector('form');
    const save = m.el.querySelector('[data-save]');
    ui.dropdown(m.el.querySelector('#ddUserRole'), {
      items: roleItems.map((r) => ({ value: r.id, label: r.name })),
      value: roleId,
      placeholder: 'Seleccionar rol',
      onChange: (val) => (roleId = val),
    });
    if (editing) {
      ui.dropdown(m.el.querySelector('#ddUserStatus'), {
        items: [
          { value: 'true', label: 'Activo' },
          { value: 'false', label: 'Inactivo' },
        ],
        value: String(active),
        up: true,
        onChange: (val) => (active = val === 'true'),
      });
    }
    const rules = {
      name: [ui.rules.required],
      email: [ui.rules.required, ui.rules.email],
      password: editing ? [ui.rules.password] : [ui.rules.required, ui.rules.password],
      confirmPassword: [[(val, all) => !all.password || val === all.password, 'Las contraseñas no coinciden.']],
    };
    const v = ui.validator(form, rules, (ok) => (save.disabled = !ok));
    v.validate();
    ui.bindTwoFactorReset(form, {
      user,
      userPath: `${endpoint}/${org.id}/users/${user?.id}`,
      onDone: () => {
        m.close();
        if (selected?.id === org.id) userState.refresh();
      },
    });
    form.addEventListener('submit', (e) => {
      e.preventDefault();
      if (!v.validate(true)) return;
      ui.busy(save, async () => {
        const f = ui.formValues(form);
        const body = { name: f.name.trim(), email: f.email.trim(), password: f.password, roleId };
        try {
          if (editing) await Hook.put(`${endpoint}/${org.id}/users/${user.id}`, Object.assign(body, { active }));
          else await Hook.post(`${endpoint}/${org.id}/users`, body);
          m.close();
          ui.toastSaved(editing);
          if (selected?.id === org.id) userState.refresh();
          load();
        } catch (err) {
          ui.error(err, 'Error al guardar el usuario');
        }
      });
    });
  }

  function userAction(action, user) {
    if (action === 'edit') return openUserModal(user);
    const org = selected;
    ui.confirmDelete({
      title: 'Eliminar usuario',
      message: '¿Está seguro de que desea eliminar al usuario',
      name: user.name,
      onConfirm: async () => {
        await Hook.del(`${endpoint}/${org.id}/users/${user.id}`);
        ui.toast('Registro eliminado');
        if (selected?.id === org.id) userState.refresh();
        load();
      },
    });
  }

  function openToggleOrg(org) {
    const deactivating = org.active;
    const m = appModal(
      deactivating ? 'Desactivar organización' : 'Activar organización',
      `<div class="org-toggle">
         <div class="org-toggle__icon">${ui.icon('triangle-exclamation')}</div>
         <div><p class="label-normal">¿Está seguro de que desea ${deactivating ? 'desactivar' : 'activar'} la organización <strong>${esc(org.name)}</strong>?</p></div>
         <div class="org-toggle__buttons">
           <button type="button" data-close class="btn btn--light btn--lg btn--block">Cancelar</button>
           <button type="button" data-confirm class="btn btn--primary-dark btn--lg btn--block">Sí, ${deactivating ? 'desactivar' : 'activar'}</button>
         </div>
       </div>`,
      'sm'
    );
    const btn = m.el.querySelector('[data-confirm]');
    btn.addEventListener('click', () =>
      ui.busy(btn, async () => {
        try {
          await Hook.patch(`${endpoint}/${org.id}/status`, { active: !org.active });
          m.close();
          selectOrg(null);
          ui.toast('Cambios guardados');
          load();
        } catch (err) {
          ui.error(err, 'Error al cambiar estado');
        }
      })
    );
  }

  const addBtn = document.getElementById('addOrgBtn');
  if (addBtn) addBtn.addEventListener('click', () => openOrgModal(null));
  ui.bindSearch(document.getElementById('search'), state);
  load();
})();
