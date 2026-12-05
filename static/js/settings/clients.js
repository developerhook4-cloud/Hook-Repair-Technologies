/* Configuración → Terceros → Clientes (/api/:org/clients). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('clients');

  const typePill = (t) =>
    ui.pill(t === 1 ? 'Distribuidor' : 'Cliente', t === 1 ? 'client-type client-type--distributor' : 'client-type client-type--public');

  const { load } = ui.crudPage({
    endpoint,
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudieron cargar los clientes.',
      empty: 'No se encontraron clientes.',
      deleteTitle: 'Eliminar cliente',
      deleteQuestion: '¿Está seguro de que desea eliminar al cliente',
      deleted: 'Cliente eliminado',
    },
    deletion: { toastBeforeReload: true },
    pagination: { layout: 'center' },
    columns: [
      { key: 'id', label: 'ID', width: 80, sort: 'id', render: (c) => esc(c.id), title: (c) => c.id },
      { key: 'name', label: 'Nombre', width: 250, sort: 'name', title: (c) => c.name },
      { key: 'phone1', label: 'Teléfono', width: 180 },
      { key: 'customerType', label: 'Tipo de cliente', width: 180, sort: 'type', render: (c) => typePill(c.customerType), text: (c) => (c.customerType === 1 ? 'Distribuidor' : 'Cliente') },
      { key: 'active', label: 'Estado', width: 120, render: (c) => ui.statusPill(c.active), text: (c) => (c.active ? 'Activo' : 'Inactivo') },
    ],
    actions: () =>
      (Hook.can('Customers.Update') ? ui.actionBtn('edit', 'pen', 'Editar') : '') +
      (Hook.can('Customers.Delete') ? ui.actionBtn('delete', 'trash-can', 'Eliminar') : ''),
    onAction: (action, c) => (action === 'edit' ? openModal(c) : null),
  });

  const openModal = Hook.clientForm(endpoint, load);
  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.hidden = !Hook.can('Customers.Update');
  if (addBtn && !addBtn.hidden) addBtn.addEventListener('click', () => openModal(null));
  load();
})();
