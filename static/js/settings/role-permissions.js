(function () {
  'use strict';

  const labels = {
    Organizations: 'Organizaciones',
    Users: 'Usuarios',
    Roles: 'Roles',
    Pos: 'Punto de venta',
    Repairs: 'Reparaciones',
    Inventory: 'Inventario',
    Customers: 'Clientes',
    Suppliers: 'Proveedores',
    Catalogs: 'Catálogos',
    Devices: 'Dispositivos',
    Services: 'Servicios',
    RepairStatus: 'Estado de reparaciones',
    Reports: 'Reportes',
    Audit: 'Bitácora',
  };
  const actions = { View: 'Ver', Update: 'Editar', Delete: 'Eliminar' };
  const fold = (key) => key.toLowerCase();
  const moduleName = (key) => labels[key] || key;

  function group(catalog) {
    const modules = new Map();
    for (const key of catalog) {
      const [module, action] = key.split('.');
      if (!action || !actions[action]) continue;
      if (!modules.has(module)) modules.set(module, { key: module, name: moduleName(module), actions: [] });
      modules.get(module).actions.push({ key, name: actions[action] });
    }
    return Array.from(modules.values());
  }

  function summary(keys) {
    if (!keys?.length) return 'Sin permisos';
    if (keys.includes('*')) return 'Todos los permisos';
    return [...new Set(keys.map((key) => moduleName(key.split('.')[0])))].join(', ');
  }

  /** Fuera de la plataforma, Organizations.* no tiene efecto y el servidor lo rechaza al guardar. */
  const applies = (key) => !!window.Hook.user?.isPlatform || !fold(key).startsWith('organizations.');

  function draft(role) {
    const permissions = (role?.permissions || []).filter(applies);
    return { name: role?.name || '', keys: new Map(permissions.map((key) => [fold(key), key])) };
  }

  function changed(fields, role) {
    const original = draft(role);
    return fields.name.trim() !== original.name || fields.keys.size !== original.keys.size ||
      Array.from(fields.keys.keys()).some((key) => !original.keys.has(key));
  }

  function payload(fields, role) {
    const name = fields.name.trim();
    if (!name || !fields.keys.size || (role && !changed(fields, role))) return null;
    const original = draft(role).keys;
    const samePermissions = fields.keys.size === original.size &&
      Array.from(fields.keys.keys()).every((key) => original.has(key));
    return role && samePermissions ? { name } : { name, permissions: Array.from(fields.keys.values()) };
  }

  window.Hook.rolePermissions = { group, summary, applies, draft, changed, payload, fold };
})();
