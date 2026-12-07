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

  const editor = Hook.rolePermissions({ endpoint, canEditRole, canUpdate, reloadList: () => page.load() });

  // ── Lista de roles ──────────────────────────────────────────────────
  const page = ui.crudPage({
    endpoint,
    params: () => ({ active: true }),
    container: document.getElementById('rolesList'),
    labels: {
      loadError: 'No se pudieron cargar los roles.',
      empty: 'No se encontraron roles.',
      deleteTitle: 'Eliminar rol',
      deleteQuestion: '¿Está seguro de que desea eliminar el rol',
      deleted: 'Rol eliminado',
    },
    search: document.getElementById('searchRoles'),
    deletion: {
      toastBeforeReload: true,
      reload: editor.reloadAfterDelete,
    },
    rowHtml: (r) => `
      <div class="role-row">
        <div>
          <h2 class="label-normal role-row__name">${esc(r.name)}</h2>
          <p class="body-normal role-row__perms">${esc(editor.displayPerms(r.permissions))}</p>
        </div>
        ${ui.cardButtons({ canEdit: canEditRole(r), canDelete: canDelete && !isLocked(r) })}
      </div>`,
    onAction: (action, r) => (action === 'edit' ? editor.openRename(r) : null),
  });

  const addRoleBtn = document.getElementById('addRoleBtn');
  addRoleBtn.hidden = !canUpdate;
  if (canUpdate) addRoleBtn.addEventListener('click', editor.openAdd);
  editor.start();
})();
