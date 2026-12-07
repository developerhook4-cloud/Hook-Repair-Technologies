/* Inventario → Órdenes de compra (/api/:org/purchase-orders y /goods-receipts). */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const endpoint = Hook.org('purchase-orders');

  const STATUS = {
    pending: ['Pendiente', 'po-status--pending'],
    waiting: ['En espera', 'po-status--waiting'],
    inprogress: ['En progreso', 'po-status--progress'],
    receivedpartially: ['Recibido parcialmente', 'po-status--partial'],
    received: ['Recibido', 'po-status--received'],
    inrma: ['En devolución', 'po-status--rma'],
    canceled: ['Cancelado', 'po-status--canceled'],
    cancelled: ['Cancelado', 'po-status--canceled'],
  };
  const PAYMENT = { unpaid: 'Sin pagar', paid: 'Pagado' };
  const statusOf = (s) => STATUS[ui.norm(s)] || [s, 'po-status--pending'];
  const statusPill = (s) => {
    const [label, variant] = statusOf(s);
    return ui.pill(label, 'po-status ' + variant, { bold: true });
  };
  const paymentLabel = (p) => PAYMENT[ui.norm(p)] || p;

  const { load } = ui.crudPage({
    endpoint,
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudieron cargar las órdenes de compra.',
      empty: 'No se encontraron órdenes de compra.',
    },
    csv: {
      button: document.getElementById('exportBtn'),
      filename: 'ordenes-de-compra.csv',
      columns: [
        { label: 'ID', value: (o) => o.purchaseOrderNumber },
        { label: 'Fecha', value: (o) => ui.date(o.createdAtUtc) },
        { label: 'Proveedor', value: (o) => o.supplierName },
        { label: 'Usuario', value: (o) => o.userName },
        { label: 'Estado del pago', value: (o) => paymentLabel(o.paymentStatus) },
        { label: 'Estado de la orden', value: (o) => statusOf(o.status)[0] },
        { label: 'Total', value: (o) => o.total },
      ],
    },
    pagination: { layout: 'center', goTo: false },
    columns: [
      { key: 'purchaseOrderNumber', label: 'ID', width: 90, sort: 'id' },
      { key: 'createdAtUtc', label: 'Fecha de creación', width: 180, sort: 'date', render: (o) => esc(ui.date(o.createdAtUtc)), text: (o) => ui.date(o.createdAtUtc) },
      { key: 'supplierName', label: 'Proveedor', width: 180, sort: 'supplierName', title: (o) => o.supplierName },
      { key: 'userName', label: 'Usuario', width: 160, sort: 'user' },
      { key: 'paymentStatus', label: 'Estado del pago', width: 160, sort: 'paymentStatus', render: (o) => esc(paymentLabel(o.paymentStatus)) },
      { key: 'status', label: 'Estado de la orden', width: 200, render: (o) => statusPill(o.status), text: (o) => statusOf(o.status)[0] },
      { key: 'total', label: 'Total', width: 140, sort: 'total', render: (o) => ui.money(o.total), text: (o) => ui.money(o.total) },
    ],
    actions: () => ui.actionBtn('details', 'eye', 'Ver detalles'),
    onAction: (_, o) => dialogs.openDetails(o),
  });

  const dialogs = Hook.purchaseOrderDialogs({ endpoint, statusOf, statusPill, paymentLabel, load });
  const addBtn = document.getElementById('addBtn');
  if (addBtn) addBtn.addEventListener('click', dialogs.openCreate);
  load();
})();
