/* Configuración → Reparaciones → Servicios (/api/:org/services). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('services');

  const deviceName = (s) => `${s.brandName || ''} ${s.modelName || ''}`.trim() || 'General';

  const { load } = ui.crudPage({
    endpoint,
    params: () => ({ active: true }),
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudieron cargar los servicios.',
      empty: 'No se encontraron servicios.',
      deleteTitle: 'Eliminar servicio',
      deleteQuestion: '¿Está seguro de que desea eliminar el servicio',
    },
    pagination: { layout: 'center' },
    minWidth: 80,
    columns: [
      { key: 'name', label: 'Nombre', width: 200, sort: 'name', title: (s) => s.name },
      { key: 'categoryName', label: 'Categoría', width: 150, sort: 'categoryName', render: (s) => esc(s.categoryName || '-') },
      { key: 'deviceName', label: 'Dispositivo', width: 180, sort: 'deviceName', render: (s) => esc(deviceName(s)), text: deviceName },
      { key: 'retailPrice', label: 'Precio', width: 120, sort: 'price', render: (s) => ui.money(s.retailPrice), text: (s) => ui.money(s.retailPrice) },
      { key: 'publicPrice', label: 'Precio Público', width: 140, sort: 'publicPrice', cellClass: 'data-table__td--price', render: (s) => ui.money(s.publicPrice), text: (s) => ui.money(s.publicPrice) },
      { key: 'distributorPrice', label: 'Precio Distribuidor', width: 160, sort: 'distributorPrice', render: (s) => ui.money(s.distributorPrice), text: (s) => ui.money(s.distributorPrice) },
    ],
    actions: () =>
      (Hook.can('Services.Update') ? ui.actionBtn('edit', 'pen', 'Editar') : '') +
      (Hook.can('Services.Delete') ? ui.actionBtn('delete', 'trash-can', 'Eliminar') : ''),
    onAction: (action, s) => (action === 'edit' ? openModal(s) : null),
  });

  const openModal = Hook.serviceForm(endpoint, load);
  const addBtn = document.getElementById('addBtn');
if (addBtn) addBtn.hidden = !Hook.can('Services.Update');
if (addBtn && !addBtn.hidden) addBtn.addEventListener('click', () => openModal(null));
  load();
})();
