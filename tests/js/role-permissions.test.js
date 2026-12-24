const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = { Hook: {} };
const source = fs.readFileSync(path.join(__dirname, '../../static/js/settings/role-permissions.js'), 'utf8');
vm.runInNewContext(source, { window });
const roles = window.Hook.rolePermissions;
const json = (value) => JSON.parse(JSON.stringify(value));

test('agrupa y traduce los permisos que ofrece el servidor', () => {
  const groups = roles.group(['Inventory.View', 'Inventory.Update', 'Users.Delete']);
  assert.deepEqual(json(groups), [
    { key: 'Inventory', name: 'Inventario', actions: [
      { key: 'Inventory.View', name: 'Ver' },
      { key: 'Inventory.Update', name: 'Editar' },
    ] },
    { key: 'Users', name: 'Usuarios', actions: [{ key: 'Users.Delete', name: 'Eliminar' }] },
  ]);
  assert.equal(roles.summary(['Inventory.View', 'Inventory.Update', 'Users.Delete']), 'Inventario, Usuarios');
});

test('exige nombre y al menos un permiso para crear un rol', () => {
  const fields = roles.draft(null);
  fields.name = '  Recepción  ';
  assert.equal(roles.payload(fields, null), null);
  fields.keys.set('inventory.view', 'Inventory.View');
  assert.deepEqual(json(roles.payload(fields, null)), { name: 'Recepción', permissions: ['Inventory.View'] });
});

test('al renombrar omite los permisos y al cambiarlos envía el conjunto completo', () => {
  const role = { name: 'Recepción', permissions: ['Inventory.View', 'Suppliers.View'] };
  const fields = roles.draft(role);
  assert.equal(roles.payload(fields, role), null);
  fields.name = 'Recepción de taller';
  assert.deepEqual(json(roles.payload(fields, role)), { name: 'Recepción de taller' });
  fields.keys.set('inventory.update', 'Inventory.Update');
  assert.deepEqual(json(roles.payload(fields, role)), {
    name: 'Recepción de taller', permissions: ['Inventory.View', 'Suppliers.View', 'Inventory.Update'],
  });
  assert.deepEqual(role.permissions, ['Inventory.View', 'Suppliers.View']);
});

test('fuera de la plataforma no reenvía los permisos de organizaciones heredados', () => {
  const role = { name: 'Gerente', permissions: ['Organizations.View', 'Inventory.View'] };
  const edit = () => {
    const fields = roles.draft(role);
    assert.equal(roles.changed(fields, role), false);
    fields.keys.set('inventory.update', 'Inventory.Update');
    return json(roles.payload(fields, role)).permissions;
  };
  try {
    window.Hook.user = { isPlatform: false };
    assert.deepEqual(edit(), ['Inventory.View', 'Inventory.Update']);
    window.Hook.user = { isPlatform: true };
    assert.deepEqual(edit(), ['Organizations.View', 'Inventory.View', 'Inventory.Update']);
  } finally {
    delete window.Hook.user;
  }
});
