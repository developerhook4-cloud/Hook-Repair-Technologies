/* Configuración → Organización → Empleados (/api/:org/users). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const endpoint = Hook.org('users');
  const { load } = ui.crudPage({
    endpoint,
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudieron cargar los usuarios.',
      empty: 'No se encontraron usuarios.',
      deleteTitle: 'Eliminar usuario',
      deleteQuestion: '¿Está seguro de que desea eliminar al usuario',
      deleted: 'Usuario eliminado',
    },
    deletion: { toastBeforeReload: true },
    columns: [
      { key: 'name', label: 'Nombre', width: 220, sort: 'name', title: (u) => u.name },
      { key: 'email', label: 'Email', width: 280, sort: 'email', title: (u) => u.email },
      { key: 'roleName', label: 'Rol', width: 250 },
      { key: 'active', label: 'Estado', width: 150, render: (u) => ui.statusPill(u.active), text: (u) => (u.active ? 'Activo' : 'Inactivo') },
    ],
    actions: (u) => (Hook.can('Users.Update') ? ui.actionBtn('edit', 'pen', 'Editar') : '') + (Hook.can('Users.Delete') && !(Hook.user && u.id === Hook.user.id)? ui.actionBtn('delete', 'trash-can', 'Eliminar'): ''),
    onAction: (action, u) => (action === 'edit' ? openModal(u) : null),
  });

  const openModal = Hook.userForm(endpoint, load);
  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.hidden = !Hook.can('Users.Update');
  if (addBtn && !addBtn.hidden) addBtn.addEventListener('click', () => openModal(null));
  load();
})();
