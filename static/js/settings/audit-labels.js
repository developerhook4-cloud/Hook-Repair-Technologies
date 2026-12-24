/* Textos de la bitácora: traduce acciones, tipos de registro y detalle. */
(function () {
  'use strict';
  const { Hook } = window;

  const actions = {
    login: 'Inició sesión',
    login_failed: 'Intento de entrar fallido',
    logout: 'Cerró sesión',
    wrong_password: 'Contraseña actual incorrecta',
    create: 'Creó',
    update: 'Editó',
    activate: 'Activó',
    deactivate: 'Desactivó',
    delete: 'Eliminó',
    '2fa_on': 'Activó dos pasos',
    '2fa_off': 'Desactivó dos pasos',
    '2fa_reset': 'Restableció dos pasos',
    '2fa_codes': 'Cambió respaldos',
    '2fa_failed': 'Código incorrecto',
  };
  const entities = {
    users: 'Usuario',
    roles: 'Rol',
    organizations: 'Organización',
    products: 'Producto',
    movements: 'Movimiento',
    'purchase-orders': 'Orden de compra',
    'goods-receipts': 'Recepción',
    categories: 'Categoría',
    brands: 'Marca',
    models: 'Modelo',
    services: 'Servicio',
    clients: 'Cliente',
    suppliers: 'Proveedor',
  };
  const fields = {
    name: 'Nombre', email: 'Correo', role: 'Rol', active: 'Activo', password: 'Contraseña', permissions: 'Permisos',
    website: 'Página web', phone1: 'Teléfono', phone2: 'Segundo teléfono', address: 'Dirección', neighborhood: 'Colonia',
    city: 'Ciudad', state: 'Estado', postCode: 'Código postal', country: 'País', category: 'Categoría', brand: 'Marca',
    supplier: 'Proveedor', condition: 'Condición', models: 'Modelos', price: 'Costo', generalSalePrice: 'Precio general',
    distributorSalePrice: 'Precio distribuidor', stockWarning: 'Aviso de stock', minimumReorderPoint: 'Punto de reorden',
    stock: 'Stock', type: 'Tipo', quantity: 'Cantidad', order: 'Orden', products: 'Productos', total: 'Total',
    status: 'Estado', paymentStatus: 'Pago', backupCode: 'Usó un código de respaldo',
  };
  const values = {
    Entry: 'Entrada', Exit: 'Salida', Adjustment: 'Ajuste', Pending: 'Pendiente', Waiting: 'En espera', InProgress: 'En proceso',
    ReceivedPartially: 'Recibida parcialmente', Received: 'Recibida', InRma: 'En devolución', Canceled: 'Cancelada',
    Unpaid: 'Sin pagar', Paid: 'Pagada',
  };
  const translated = ['type', 'status', 'paymentStatus'];

  function text(field, value) {
    if (value === true) return 'Sí';
    if (value === false) return 'No';
    if (value === null || value === undefined || value === '') return 'Vacío';
    if (Array.isArray(value)) return value.join(', ');
    return translated.includes(field) ? values[value] || value : String(value);
  }

  function change(field, { from, to }) {
    if (!Array.isArray(to)) return `${text(field, from)} → ${text(field, to)}`;
    const before = from || [];
    const added = to.filter((item) => !before.includes(item));
    const removed = before.filter((item) => !to.includes(item));
    return [added.length && `Se agregó: ${added.join(', ')}`, removed.length && `Se quitó: ${removed.join(', ')}`].filter(Boolean).join('. ');
  }

  /** Detalle de una fila como lista de { label, value }. */
  function detail(entry) {
    return Object.entries(entry.detail || {}).map(([field, value]) => {
      const isChange = value && typeof value === 'object' && !Array.isArray(value);
      const shown = field === 'password' ? 'Se cambió' : isChange ? change(field, value) : text(field, value);
      return { label: fields[field] || field, value: shown };
    });
  }

  Hook.auditLabels = {
    entities,
    detail,
    action: (entry) => actions[entry.action] || entry.action,
    entity: (entry) => entities[entry.entity] || entry.entity,
    user: (entry) => entry.userName || 'Sin sesión',
  };
})();
