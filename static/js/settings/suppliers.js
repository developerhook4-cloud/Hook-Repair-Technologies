/* Configuración → Terceros → Proveedores (/api/:org/suppliers). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('suppliers');
  const { load } = ui.crudPage({
    endpoint,
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudieron cargar los proveedores.',
      empty: 'No se encontraron proveedores.',
      deleteTitle: 'Eliminar proveedor',
      deleteQuestion: '¿Está seguro de que desea eliminar el proveedor',
      deleted: 'Proveedor eliminado',
    },
    deletion: { toastBeforeReload: true },
    pagination: { layout: 'center' },
    columns: [
      { key: 'id', label: 'ID', width: 80, sort: 'id', render: (s) => esc(s.id), title: (s) => s.id },
      { key: 'name', label: 'Nombre', width: 220, sort: 'name', title: (s) => s.name },
      { key: 'phone1', label: 'Teléfono', width: 160 },
      { key: 'phone2', label: 'Teléfono Alternativo', width: 180, render: (s) => esc(s.phone2 || '') },
      { key: 'email', label: 'Email', width: 240, sort: 'email', title: (s) => s.email },
      { key: 'active', label: 'Estado', width: 120, render: (s) => ui.statusPill(s.active), text: (s) => (s.active ? 'Activo' : 'Inactivo') },
    ],
    actions: () =>
      (Hook.can('Suppliers.Update') ? ui.actionBtn('edit', 'pen', 'Editar') : '') +
      (Hook.can('Suppliers.Delete') ? ui.actionBtn('delete', 'trash-can', 'Eliminar') : ''),
    onAction: (action, s) => (action === 'edit' ? openModal(s) : null),
  });

  const openModal = Hook.supplierForm(endpoint, load);
  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.hidden = !Hook.can('Suppliers.Update');
  if (addBtn && !addBtn.hidden) addBtn.addEventListener('click', () => openModal(null));
  load();
})();
