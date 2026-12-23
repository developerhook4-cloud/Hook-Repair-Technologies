/* Configuración → Organización → Roles y permisos (/api/:org/roles). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui, rolePermissions } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('roles');
  const canUpdate = Hook.can('Roles.Update');
  const canDelete = Hook.can('Roles.Delete');

  const list = document.getElementById('rolesList');
  const add = document.getElementById('addRoleBtn');
  const form = document.getElementById('roleForm');
  const title = document.getElementById('roleEditorTitle');
  const note = document.getElementById('roleEditorNote');
  const name = document.getElementById('roleName');
  const searchPerms = document.getElementById('searchPerms');
  const permissionList = document.getElementById('permsList');
  const permissionStatus = document.getElementById('rolePermissionsStatus');
  const retry = document.getElementById('retryPermissions');
  const hint = document.getElementById('roleFormHint');
  const actions = document.getElementById('roleFormActions');
  const cancel = document.getElementById('cancelRole');
  const save = document.getElementById('saveRole');

  let selected = null;
  let creating = false;
  let saving = false;
  let modules = null;
  let fields = rolePermissions.draft(null);
  const original = () => creating ? null : selected;

  function lockReason(role) {
    if (!role) return '';
    if (role.protected) return 'Este rol está protegido. Sus permisos son de solo lectura.';
    if (role.id === Hook.user?.roleId) return 'Este es tu rol actual. Puedes consultar sus permisos.';
    if (role.permissions?.some((key) => rolePermissions.applies(key) && !Hook.can(key))) {
      return 'Este rol tiene permisos que tu cuenta no puede administrar.';
    }
    return '';
  }

  const editable = () => canUpdate && (creating || !!selected) && !lockReason(original());
  const currentPayload = () => rolePermissions.payload(fields, original());
  const searchText = (text) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

  function paintSelection() {
    list.querySelectorAll('[data-role-id]').forEach((button) => {
      const on = !creating && button.dataset.roleId === selected?.id;
      button.setAttribute('aria-pressed', String(on));
      button.closest('.role-row').classList.toggle('is-selected', on);
    });
    list.querySelectorAll('[data-action=delete]').forEach((button) => { button.disabled = saving; });
  }

  function syncActions() {
    const canEdit = editable();
    actions.hidden = !canEdit;
    name.readOnly = !canEdit;
    if (canEdit) name.setAttribute('aria-required', 'true');
    else name.removeAttribute('aria-required');
    name.disabled = saving;
    permissionList.disabled = saving || !canEdit;
    cancel.disabled = saving || (!creating && !rolePermissions.changed(fields, selected));
    save.disabled = saving || !canEdit || !currentPayload();
    save.textContent = saving ? 'Guardando…' : creating ? 'Crear rol' : 'Guardar cambios';
    if (add) add.disabled = saving;
    hint.hidden = !canEdit || !fields.name.trim() || fields.keys.size > 0;
    hint.textContent = hint.hidden ? '' : 'Selecciona al menos un permiso.';
  }

  function renderPermissions() {
    const term = searchText(searchPerms.value.trim());
    const visible = (modules || []).filter((module) => searchText(module.name).includes(term));
    permissionList.innerHTML = visible.map((module) => `
      <fieldset class="role-module">
        <legend class="sr-only">${esc(module.name)}</legend>
        <span class="label-normal role-module__name" aria-hidden="true">${esc(module.name)}</span>
        <div class="role-module__actions">
          ${module.actions.map(({ key, name: action }) => `
            <label class="check role-module__check">
              <input type="checkbox" value="${esc(key)}" aria-label="${esc(action)} ${esc(module.name)}"
                ${fields.keys.has('*') || fields.keys.has(rolePermissions.fold(key)) ? 'checked' : ''}
                ${Hook.can(key) ? '' : 'disabled'} />
              <span>${esc(action)}</span>
            </label>`).join('')}
        </div>
      </fieldset>`).join('');
    if (modules && !visible.length) {
      permissionList.innerHTML = '<p class="body-normal role-editor__status">No hay módulos que coincidan.</p>';
    }
  }

  function showEditor(focus = false) {
    form.hidden = !selected && !creating;
    title.textContent = creating ? 'Nuevo rol' : selected?.name || 'Selecciona un rol';
    note.textContent = form.hidden
      ? 'Elige un rol de la lista para consultar sus permisos.'
      : lockReason(original()) || (canUpdate ? '' : 'Tu cuenta puede consultar los permisos de este rol.');
    note.hidden = !note.textContent;
    name.value = fields.name;
    searchPerms.value = '';
    renderPermissions();
    syncActions();
    paintSelection();
    if (focus) {
      if (creating) name.focus();
      else title.focus();
    }
  }

  function select(role, focus = false) {
    selected = role || null;
    creating = false;
    fields = rolePermissions.draft(selected);
    showEditor(focus);
  }

  function leaveDraft(open) {
    if (saving) return;
    if (!rolePermissions.changed(fields, original())) {
      open();
      return;
    }
    const modal = ui.modal(`
      <div class="modal-card modal-card--sm">
        <div class="modal-body">
          ${ui.modalHeader('¿Descartar los cambios?')}
          <p class="body-normal">Tienes cambios en este rol sin guardar.</p>
        </div>
        <div class="modal-footer">
          <button type="button" data-close data-initial-focus class="btn btn--soft">Seguir editando</button>
          <button type="button" data-discard class="btn btn--primary">Descartar cambios</button>
        </div>
      </div>`);
    modal.el.querySelector('[data-discard]').addEventListener('click', () => {
      modal.close();
      open();
    });
  }

  const page = ui.crudPage({
    endpoint,
    perPage: 8,
    params: () => ({ active: true }),
    container: list,
    search: document.getElementById('searchRoles'),
    pagination: { layout: 'center', goTo: false },
    labels: {
      loadError: 'No se pudieron cargar los roles.',
      empty: 'No se encontraron roles.',
      deleteTitle: 'Eliminar rol',
      deleteQuestion: '¿Está seguro de que desea eliminar el rol',
      deleted: 'Rol eliminado',
    },
    deletion: {
      reload: async (role) => {
        if (selected?.id === role.id) {
          selected = null;
          if (!creating) select(null);
        }
        await page.load();
      },
    },
    rowHtml: (role) => `
      <div class="role-row">
        <button type="button" class="role-row__select" data-action="select" data-role-id="${esc(role.id)}"
                aria-controls="roleEditor" aria-pressed="false">
          <span class="label-normal role-row__name">${esc(role.name)}</span>
          <span class="label-small role-row__perms">${esc(rolePermissions.summary(role.permissions))}</span>
        </button>
        ${canDelete && !lockReason(role) ? ui.actionBtn('delete', 'trash-can', 'Eliminar rol ' + role.name) : ''}
      </div>`,
    onAction: (action, role) => {
      if (action === 'select' && (creating || selected?.id !== role.id)) leaveDraft(() => select(role, true));
    },
    afterRender() {
      if (!selected && !creating && page.state.pageRows.length) select(page.state.pageRows[0]);
      else paintSelection();
    },
  });

  async function loadPermissions() {
    retry.hidden = true;
    permissionStatus.hidden = false;
    permissionStatus.textContent = 'Cargando permisos…';
    try {
      modules = rolePermissions.group(await Hook.getAllPages(endpoint + '/permissions'));
      permissionStatus.hidden = true;
      renderPermissions();
    } catch (err) {
      permissionStatus.textContent = 'No se pudieron cargar los permisos.';
      retry.hidden = false;
      ui.error(err, 'No se pudieron cargar los permisos.');
    }
  }

  add?.addEventListener('click', () => {
    if (creating) {
      if (!saving) name.focus();
      return;
    }
    leaveDraft(() => {
      creating = true;
      fields = rolePermissions.draft(null);
      showEditor(true);
    });
  });
  retry.addEventListener('click', loadPermissions);
  name.addEventListener('input', () => {
    fields.name = name.value;
    syncActions();
  });
  searchPerms.addEventListener('input', renderPermissions);
  permissionList.addEventListener('change', (event) => {
    const input = event.target.closest('input[type=checkbox]');
    if (!input || !editable() || saving || !Hook.can(input.value)) return;
    const key = rolePermissions.fold(input.value);
    if (input.checked) fields.keys.set(key, input.value);
    else fields.keys.delete(key);
    syncActions();
  });
  cancel.addEventListener('click', () => select(selected || page.state.pageRows[0], true));

  window.addEventListener('beforeunload', (event) => {
    if (editable() && rolePermissions.changed(fields, original())) event.preventDefault();
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const payload = currentPayload();
    if (saving || !editable() || !payload) return;
    const isNew = creating;
    saving = true;
    syncActions();
    paintSelection();
    try {
      const result = isNew
        ? await Hook.post(endpoint, payload)
        : await Hook.put(endpoint + '/' + selected.id, payload);
      let saved = { ...(isNew ? null : selected), id: result.id, name: payload.name, permissions: [...fields.keys.values()] };
      let refreshed = true;
      try {
        saved = await Hook.get(endpoint + '/' + result.id);
      } catch (err) {
        refreshed = false;
        console.error(err);
      }
      select(saved, true);
      await page.load();
      if (refreshed) ui.toast(result.message || 'Cambios guardados');
      else ui.toast('El rol se guardó. No se pudo recargar el detalle.', 'error');
    } catch (err) {
      ui.error(err, isNew ? 'No se pudo crear el rol.' : 'No se pudo actualizar el rol.');
    } finally {
      saving = false;
      syncActions();
      paintSelection();
    }
  });

  page.load();
  loadPermissions();
})();
