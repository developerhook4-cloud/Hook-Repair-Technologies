const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = { Hook: {} };
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../../static/js/settings/audit-labels.js'), 'utf8'), { window });
const labels = window.Hook.auditLabels;
const detail = (value) => JSON.parse(JSON.stringify(labels.detail({ detail: value })));

test('traduce la acción, el tipo y el usuario', () => {
  const entry = { action: 'delete', entity: 'clients', userName: 'Ana' };
  assert.equal(labels.action(entry), 'Eliminó');
  assert.equal(labels.entity(entry), 'Cliente');
  assert.equal(labels.user(entry), 'Ana');
  assert.equal(labels.user({ userName: '' }), 'Sin sesión');
});

test('muestra el valor anterior y el nuevo', () => {
  assert.deepEqual(detail({ price: { from: 10, to: 12.5 }, active: { from: true, to: false }, website: { from: '', to: 'https://a.mx' } }), [
    { label: 'Costo', value: '10 → 12.5' },
    { label: 'Activo', value: 'Sí → No' },
    { label: 'Página web', value: 'Vacío → https://a.mx' },
  ]);
  assert.deepEqual(detail({ status: { from: 'Pending', to: 'Canceled' } }), [{ label: 'Estado', value: 'Pendiente → Cancelada' }]);
});

test('en los permisos dice cuáles se agregaron y cuáles se quitaron', () => {
  assert.deepEqual(detail({ permissions: { from: ['Pos.View', 'Users.View'], to: ['Pos.View', 'Pos.Update'] } }), [
    { label: 'Permisos', value: 'Se agregó: Pos.Update. Se quitó: Users.View' },
  ]);
});

test('no traduce el nombre de un estado de la República ni enseña contraseñas', () => {
  assert.deepEqual(detail({ state: 'Pending', password: true }), [
    { label: 'Estado', value: 'Pending' },
    { label: 'Contraseña', value: 'Se cambió' },
  ]);
  assert.deepEqual(detail(null), []);
});
