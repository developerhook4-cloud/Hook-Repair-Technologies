/* Configuración → Inventario → Categorías (/api/:org/categories). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('categories');
  const canEdit = Hook.can('Catalogs.Update');
  const canDelete = Hook.can('Catalogs.Delete');

  const { load } = ui.crudPage({
    endpoint,
    container: document.getElementById('list'),
    labels: {
      loadError: 'No se pudieron cargar las categorías.',
      empty: 'No se encontraron categorías.',
      deleteTitle: 'Eliminar categoría',
      deleteQuestion: '¿Está seguro de que desea eliminar la categoría',
    },
    rowHtml: (c) => `
      <div class="card-row">
        <div class="card-row__text">
          <div class="card-row__main">
            <h2 class="label-normal card-row__title">${esc(c.name)}</h2>
            ${c.icon ? `<i class="${esc(c.icon)} card-row__glyph"></i>` : ''}
          </div>
          ${ui.statusPill(c.active)}
        </div>
        ${ui.cardButtons({ canEdit, canDelete, active: c.active })}
      </div>`,
    onAction(action, c, button) {
      if (action === 'edit') openModal(c);
      if (action === 'status') ui.toggleCatalogStatus(endpoint, c, button, load);
    },
  });

  const openModal = Hook.categoryForm(endpoint, load);
  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.hidden = !canEdit;
  if (addBtn && canEdit) addBtn.addEventListener('click', () => openModal(null));
  load();
})();
