/* Configuración → Organización → Roles y permisos (/api/:org/roles). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('roles');
  const canUpdate = Hook.can('Roles.Update');
  const canDelete = Hook.can('Roles.Delete');
  // El servidor no deja tocar un rol protegido ni el propio rol (KAN-157): no se ofrece la acción.
  const isLocked = (r) => !!r && (!!r.protected || (!!Hook.user && r.id === Hook.user.roleId));
  const canEditRole = (r) => canUpdate && !isLocked(r);

  const MODULES = {
    Organizations: 'Organizaciones',
    Users: 'Usuarios',
    Roles: 'Roles',
    Pos: 'Punto de venta',
    Repairs: 'Reparaciones',
    Inventory: 'Inventario',
    Customers: 'Clientes',
    Suppliers: 'Proveedores',
    Catalogs: 'Catálogos',
    Devices: 'Dispositivos',
    Services: 'Servicios',
    RepairStatus: 'Estado de reparaciones',
    Reports: 'Reportes',
  };

  let systemModules = [];
  let roles = [];
  let selectedRole = null;
  let currentPerms = [];
  let activeTab = 'roles';
  let ddRole = null;
  let permissionsRequest;
  let rolesRequest;


  // ── Permisos ⇄ filas de la interfaz ─────────────────────────────────
  const has = (perms, p) => (perms || []).some((x) => x.toLowerCase() === p.toLowerCase());
  const toRows = (perms) =>
    systemModules.map((m) => ({
      module: m,
      label: MODULES[m] || m,
      view: has(perms, `${m}.View`),
      update: has(perms, `${m}.Update`),
      delete: has(perms, `${m}.Delete`),
    }));
  const toPerms = (rows) =>
    rows.flatMap((r) => [r.view && `${r.module}.View`, r.update && `${r.module}.Update`, r.delete && `${r.module}.Delete`].filter(Boolean));
  const displayPerms = (perms) => {
    if (!perms || !perms.length) return 'Sin permisos';
    return [...new Set(perms.map((p) => MODULES[p.split('.')[0]] || p.split('.')[0]).filter(Boolean))].join(', ');
  };

  // ── Pestañas ────────────────────────────────────────────────────────
  function paintTabs() {
    document.querySelectorAll('[data-tab]').forEach((t) => {
      const on = t.dataset.tab === activeTab;
      t.classList.toggle('is-active', on);
    });
    document.getElementById('tabRoles').hidden = activeTab !== 'roles';
    document.getElementById('tabPerms').hidden = activeTab !== 'permisos';
  }
  document.querySelectorAll('[data-tab]').forEach((t) => {
    const go = () => {
      activeTab = t.dataset.tab;
      ui.closeAllDropdowns();
      paintTabs();
      if (activeTab === 'permisos' && !rolesRequest) loadRoleChoices();
    };
    t.addEventListener('click', go);
    t.addEventListener('keydown', (e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), go()));
  });

  // ── Lista de roles ──────────────────────────────────────────────────
  const state = ui.listState({
    endpoint,
    perPage: 5,
    error: 'No se pudieron cargar los roles.',
    params: () => ({ active: true }),
    render: renderRoles,
  });

  const list = ui.cardList(document.getElementById('rolesList'), {
    emptyText: 'No se encontraron roles.',
    rowHtml: (r, last) => `
      <div class="role-row">
        <div>
          <h4 class="label-normal role-row__name">${esc(r.name)}</h4>
          <p class="body-normal role-row__perms">${esc(displayPerms(r.permissions))}</p>
        </div>
        ${ui.cardButtons({ canEdit: canEditRole(r), canDelete: canDelete && !isLocked(r) })}
      </div>`,
    onAction: (action, r) => (action === 'edit' ? openRename(r) : action === 'delete' ? openDelete(r) : null),
  });

  function renderRoles() {
    list.render(state.pageRows);
    ui.pagination(document.getElementById('pager'), { page: state.page, total: state.totalPages, onChange: (p) => state.goTo(p) });
  }

  // ── Permisos del rol seleccionado ───────────────────────────────────
  function permRow(item, i, disabled = false) {
    const box = (key, label) => `
      <label class="check perm-row__check${disabled ? ' is-disabled' : ''}">
        <input type="checkbox" data-i="${i}" data-k="${key}" ${item[key] ? 'checked' : ''} ${disabled ? 'disabled' : ''} /> ${label}
      </label>`;
    return `
      <div class="perm-row">
        <h4 class="label-normal perm-row__name">${esc(item.label)}</h4>
        <div class="body-normal perm-row__checks">
          ${box('view', 'Ver')}${box('update', 'Editar')}${box('delete', 'Eliminar')}
        </div>
      </div>`;
  }

  function renderPerms() {
    const term = document.getElementById('searchPerms').value.trim().toLowerCase();
    const listEl = document.getElementById('permsList');
    const rows = currentPerms
      .map((r, i) => [r, i])
      .filter(([r]) => !term || r.label.toLowerCase().includes(term) || r.module.toLowerCase().includes(term));
    listEl.innerHTML = rows.length
      ? rows.map(([r, i]) => permRow(r, i, !canEditRole(selectedRole))).join('')
      : '<p class="body-normal perms-empty">No hay permisos que coincidan.</p>';
    syncPermsSave();
  }
  function syncPermsSave() {
    const editable = canEditRole(selectedRole);
    document.getElementById('savePerms').hidden = !editable;
    document.getElementById('cancelPerms').hidden = !editable;
    document.getElementById('savePerms').disabled = !selectedRole || toPerms(currentPerms).length === 0;
  }
  document.getElementById('permsList').addEventListener('change', (e) => {
    const cb = e.target.closest('input[data-i]');
    if (cb) currentPerms[Number(cb.dataset.i)][cb.dataset.k] = cb.checked;
    syncPermsSave();
  });
  document.getElementById('searchPerms').addEventListener('input', renderPerms);

  function selectRole(role) {
    selectedRole = role || null;
    currentPerms = toRows(role ? role.permissions : []);
    if (ddRole) ddRole.setValue(role ? role.id : null);
    renderPerms();
  }

  function scrollTop() {
    document.getElementById('scrollContainer').scrollTo({ top: 0, behavior: 'smooth' });
  }

  // ── Carga ───────────────────────────────────────────────────────────
  function loadPermissions() {
    permissionsRequest ||= Hook.get(`${endpoint}/permissions`).then((perms) => {
      systemModules = [...new Set(perms.map((p) => p.split('.')[0]).filter(Boolean))];
    }).catch((err) => {
      permissionsRequest = null;
      throw err;
    });
    return permissionsRequest;
  }

  async function loadRoleChoices(keepSelected = false) {
    const request = rolesRequest ||= Hook.getAllPages(endpoint, { active: true });
    try {
      const [items] = await Promise.all([request, loadPermissions()]);
      if (request !== rolesRequest) return;
      roles = items;
      const options = roles.map((r) => ({ value: r.id, label: r.name }));
      if (!ddRole) {
        ddRole = ui.dropdown(document.getElementById('ddRole'), {
          items: options,
          variant: 'solid',
          placeholder: 'Seleccionar rol',
          onChange: (v) => selectRole(roles.find((r) => r.id === v)),
        });
      } else {
        ddRole.setItems(options);
      }
      const keep = keepSelected && selectedRole && roles.find((r) => r.id === selectedRole.id);
      selectRole(keep || roles[0]);
    } catch (err) {
      if (request === rolesRequest) {
        rolesRequest = null;
        ui.error(err, 'Error cargando roles y permisos.');
      }
    }
  }

  function load(keepSelected) {
    const reloadChoices = !!rolesRequest || activeTab === 'permisos';
    rolesRequest = null;
    return Promise.all([state.refresh(), reloadChoices && loadRoleChoices(keepSelected)]);
  }

  document.getElementById('cancelPerms').addEventListener('click', () => {
    if (selectedRole) selectRole(selectedRole);
    scrollTop();
  });

  const saveBtn = document.getElementById('savePerms');
  saveBtn.hidden = !canUpdate;
  document.getElementById('cancelPerms').hidden = !canUpdate;
  saveBtn.addEventListener('click', () =>
    ui.busy(saveBtn, async () => {
      if (!selectedRole) return;
      try {
        await Hook.put(`${endpoint}/${selectedRole.id}`, { name: selectedRole.name, permissions: toPerms(currentPerms) });
        await load(true);
        scrollTop();
        ui.toast('Cambios guardados');
      } catch (err) {
        ui.error(err, 'Error al actualizar rol');
      }
    })
  );

  // ── Nuevo rol ───────────────────────────────────────────────────────
  async function openAdd() {
    try {
      await loadPermissions();
    } catch (err) {
      ui.error(err, 'Error cargando los permisos.');
      return;
    }
    const rows = toRows([]);
    const m = ui.modal(`
      <div class="modal-card modal-card--2xl role-modal">
        <div class="role-modal__head">
          ${ui.modalHeader('Agregar nuevo rol')}
          <div class="role-modal__name">
            <label class="label-normal field__label">Nombre del rol <span class="req">*</span></label>
            <input type="text" name="name" maxlength="100" placeholder="Introduzca el nombre del rol"
                   class="input role-modal__input" />
          </div>
          <div class="role-modal__perms-label"><label class="label-normal field__label">Permisos para el nuevo rol <span class="req">*</span></label>
            <small data-perm-hint class="label-small field__error" hidden>Selecciona al menos un permiso.</small></div>
        </div>
        <div class="role-modal__perms" data-perms></div>
        <div class="modal-footer">
          <button type="button" data-close class="btn btn--soft">Cancelar</button>
          <button type="button" data-save disabled class="btn btn--primary">Crear rol</button>
        </div>
      </div>`);
    const name = m.el.querySelector('[name=name]');
    const save = m.el.querySelector('[data-save]');
    const permsEl = m.el.querySelector('[data-perms]');
    const hint = m.el.querySelector('[data-perm-hint]');
    const syncSave = () => {
      const none = toPerms(rows).length === 0;
      save.disabled = !name.value.trim() || none;
      hint.hidden = !name.value.trim() || !none;
    };
    const paint = () => {
      const off = !name.value.trim();
      permsEl.innerHTML = rows.map((r, i) => permRow(r, i, off)).join('');
      syncSave();
    };
    permsEl.addEventListener('change', (e) => {
      const cb = e.target.closest('input[data-i]');
      if (cb) rows[Number(cb.dataset.i)][cb.dataset.k] = cb.checked;
      syncSave();
    });
    let wasEmpty = true;
    name.addEventListener('input', () => {
      const empty = !name.value.trim();
      if (empty !== wasEmpty) paint();
      else syncSave();
      wasEmpty = empty;
    });
    paint();

    save.addEventListener('click', () =>
      ui.busy(save, async () => {
        try {
          await Hook.post(endpoint, { name: name.value.trim(), permissions: toPerms(rows) });
          m.close();
          ui.toast('Cambios guardados');
          load(true);
        } catch (err) {
          ui.error(err, 'Error al crear rol');
        }
      })
    );
  }

  // Renombrar un rol (KAN-154): al omitir permisos, el servidor conserva los
  // actuales. Un rol protegido o el propio no se edita.
  function openRename(role) {
    if (!canEditRole(role)) return;
    const m = ui.modal(`
      <div class="modal-card modal-card--md">
        ${ui.modalHeader('Renombrar rol')}
        <div class="role-modal__name">
          <label class="label-normal field__label">Nombre del rol <span class="req">*</span></label>
          <input type="text" name="name" maxlength="100" value="${esc(role.name)}" class="input role-modal__input" />
        </div>
        <div class="modal-footer">
          <button type="button" data-close class="btn btn--soft">Cancelar</button>
          <button type="button" data-save class="btn btn--primary">Guardar</button>
        </div>
      </div>`);
    const name = m.el.querySelector('[name=name]');
    const save = m.el.querySelector('[data-save]');
    const sync = () => {
      const value = name.value.trim();
      save.disabled = !value || value === role.name;
    };
    name.addEventListener('input', sync);
    sync();
    save.addEventListener('click', () =>
      ui.busy(save, async () => {
        try {
          await Hook.put(`${endpoint}/${role.id}`, { name: name.value.trim() });
          m.close();
          ui.toast('Cambios guardados');
          load(true);
        } catch (err) {
          ui.error(err, 'Error al renombrar el rol');
        }
      })
    );
  }

  function openDelete(role) {
    ui.confirmDelete({
      title: 'Eliminar rol',
      message: '¿Está seguro de que desea eliminar el rol',
      name: role.name,
      onConfirm: async () => {
        await Hook.del(`${endpoint}/${role.id}`);
        ui.toast('Rol eliminado');
        load(selectedRole && selectedRole.id !== role.id);
      },
    });
  }

  const addRoleBtn = document.getElementById('addRoleBtn');
  addRoleBtn.hidden = !canUpdate;
  if (canUpdate) addRoleBtn.addEventListener('click', openAdd);
  ui.bindSearch(document.getElementById('searchRoles'), state);
  paintTabs();
  load(false);
})();
