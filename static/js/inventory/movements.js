/* Inventario → Movimientos (/api/:org/inventory/movements). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('inventory/movements');

  const TYPES = [
    { value: 'Entry', label: 'Entrada' },
    { value: 'Exit', label: 'Salida' },
    { value: 'Adjustment', label: 'Ajuste' },
  ];
  const typeLabel = (t) => (TYPES.find((x) => x.value === t) || { label: t }).label;
  const typePill = (t) => {
    const cls = t === 'Entry' ? 'pill--success' : t === 'Exit' ? 'pill--danger' : 'pill--warning';
    return ui.pill(typeLabel(t), cls, { bold: true });
  };
  let productFilter = '';

  const { state, load } = ui.crudPage({
    endpoint,
    perPage: 10,
    params: () => ({ productId: productFilter }),
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudieron cargar los movimientos.',
      empty: 'No se encontraron movimientos.',
    },
    csv: {
      button: document.getElementById('exportBtn'),
      filename: 'movimientos.csv',
      columns: [
        { label: 'Fecha', value: (m) => ui.dateTime(m.createdAtUtc) },
        { label: 'Producto', value: (m) => m.productName },
        { label: 'Tipo', value: (m) => typeLabel(m.type) },
        { label: 'Cantidad', value: (m) => m.quantity },
        { label: 'Cantidad anterior', value: (m) => m.previousStock },
        { label: 'Nueva cantidad', value: (m) => m.currentStock },
        { label: 'Motivo', value: (m) => m.reason },
        { label: 'Registró', value: (m) => m.createdBy },
      ],
    },
    columns: [
      { key: 'productName', label: 'Producto', width: 220, sort: 'product', title: (m) => m.productName },
      { key: 'quantity', label: 'Cantidad', width: 110, sort: 'quantity' },
      { key: 'type', label: 'Tipo de movimiento', width: 170, sort: 'type', render: (m) => typePill(m.type), text: (m) => typeLabel(m.type) },
      { key: 'previousStock', label: 'Cantidad anterior', width: 160, sort: 'previousStock' },
      { key: 'currentStock', label: 'Nueva cantidad', width: 150, sort: 'currentStock' },
      { key: 'createdAtUtc', label: 'Fecha', width: 190, sort: 'date', render: (m) => esc(ui.dateTime(m.createdAtUtc)), text: (m) => ui.dateTime(m.createdAtUtc) },
      { key: 'createdBy', label: 'Registró', width: 180, sort: 'createdBy', title: (m) => m.createdBy },
    ],
    actions: () => ui.actionBtn('details', 'eye', 'Ver detalles'),
    onAction: (_, m) => dialogs.openDetails(m),
  });

  const dialogs = Hook.movementDialogs({ endpoint, types: TYPES, typePill, load });
  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.addEventListener('click', dialogs.openCreate);
  ui.dropdown(document.getElementById('productFilter'), {
    loadOptions: (q, page) => ui.productOptions(q, page, null),
    searchPlaceholder: 'Buscar por nombre, UPC o ID',
    label: 'Producto', placeholder: 'Todos los productos', none: 'Todos los productos',
    onChange: (id) => {
      productFilter = id || '';
      state.page = 1;
      state.refresh();
    },
  });
  load();
})();
