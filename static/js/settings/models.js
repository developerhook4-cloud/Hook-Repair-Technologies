/* Configuración → Inventario → Modelos (dispositivos) (/api/:org/models). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('models');
  const canEdit = Hook.can('Catalogs.Update');
  const canDelete = Hook.can('Catalogs.Delete');

  const { load } = ui.crudPage({
    endpoint,
    container: document.getElementById('list'),
    labels: {
      loadError: 'No se pudieron cargar los modelos.',
      empty: 'No se encontraron modelos.',
      deleteTitle: 'Eliminar modelo',
      deleteQuestion: '¿Está seguro de que desea eliminar el modelo',
    },
    pagination: { layout: 'center' },
    rowHtml: (m) => `
      <div class="card-row">
        <div class="card-row__text">
          <h4 class="label-normal card-row__title">${esc(m.name)}</h4>
          <p class="body-normal card-row__sub">${esc(m.brandName || 'Sin Marca')}</p>
          ${ui.statusPill(m.active)}
        </div>
        ${ui.cardButtons({ canEdit, canDelete, active: m.active })}
      </div>`,
    onAction(action, m, button) {
      if (action === 'edit') openModal(m);
      if (action === 'status') ui.toggleCatalogStatus(endpoint, m, button, load);
    },
  });

  const openModal = Hook.deviceModelForm(endpoint, load);
  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.hidden = !canEdit;
  if (addBtn && canEdit) addBtn.addEventListener('click', () => openModal(null));
  load();
})();
