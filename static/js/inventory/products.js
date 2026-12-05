/* Inventario → Productos (/api/:org/products). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('products');
  const canEdit = Hook.can('Inventory.Update');
  const canDelete = Hook.can('Inventory.Delete');

  const statusPill = (status) => {
    const s = ui.norm(status);
    const cls = s === 'agotado' ? 'pill--danger' : s === 'bajo stock' ? 'pill--warning' : 'pill--success';
    return ui.pill(status, cls, { bold: true });
  };

  const actions = () =>
    (canEdit ? ui.actionBtn('edit', 'pen', 'Editar') : '') +
    (canDelete ? ui.actionBtn('delete', 'trash-can', 'Eliminar') : '') +
    ui.actionBtn('details', 'eye', 'Ver detalles');

  const panels = Hook.productPanels({ endpoint, statusPill });
  const page = ui.crudPage({
    endpoint,
    perPage: 10,
    params: panels.query,
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudieron cargar los productos.',
      empty: 'No se encontraron productos.',
      deleteTitle: 'Eliminar producto',
      deleteQuestion: '¿Está seguro de que desea eliminar el producto',
    },
    csv: {
      button: document.getElementById('exportBtn'),
      filename: 'productos.csv',
      columns: [
        { label: 'ID', value: (p) => p.productNumber },
        { label: 'UPC', value: (p) => p.upc },
        { label: 'Nombre', value: (p) => p.name },
        { label: 'Categoría', value: (p) => p.categoryName },
        { label: 'Marca', value: (p) => p.brandName },
        { label: 'Modelos', value: (p) => (p.modelNames || []).join(' / ') },
        { label: 'Proveedor', value: (p) => p.supplierName },
        { label: 'Condición', value: (p) => p.condition },
        { label: 'Estado', value: (p) => p.status },
        { label: 'En stock', value: (p) => p.inStock },
        { label: 'Costo', value: (p) => p.price },
        { label: 'Precio general', value: (p) => p.generalSalePrice },
        { label: 'Precio distribuidor', value: (p) => p.distributorSalePrice },
      ],
    },
    pagination: { layout: 'center' },
    onLoad: panels.loadStats,
    afterRender: panels.paintFilters,
    columns: [
      { key: 'productNumber', label: 'ID', width: 80, sort: 'id' },
      { key: 'upc', label: 'UPC', width: 170, sort: 'upc' },
      { key: 'categoryName', label: 'Categoría', width: 150, sort: 'category', render: (p) => esc(p.categoryName || '-') },
      { key: 'brandName', label: 'Marca', width: 130, sort: 'brand', render: (p) => esc(p.brandName || '-') },
      { key: 'modelName', label: 'Modelo', width: 130, sort: 'models', render: (p) => esc((p.modelNames || []).join(', ') || '-'), title: (p) => (p.modelNames || []).join(', ') },
      { key: 'name', label: 'Nombre', width: 220, sort: 'name', title: (p) => p.name },
      { key: 'status', label: 'Estado', width: 150, sort: 'status', render: (p) => statusPill(p.status) },
      { key: 'inStock', label: 'En stock', width: 120, sort: 'stock' },
    ],
    actions,
    onAction: (action, product) => panels.openProduct(action, product, page.load),
  });

  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.addEventListener('click', () => panels.openCreate(page.load));
  panels.bindFilters(page);
  page.load();
})();
