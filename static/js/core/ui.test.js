const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'ui.js'), 'utf8');
const context = {
  window: {},
  document: {
    addEventListener: () => {},
  },
};

vm.runInNewContext(source, context);

const ui = context.window.Hook.ui;

test('muestra la acción para reactivar un catálogo a quien puede cambiar su estado', () => {
  assert.match(ui.cardButtons({ canEdit: false, canDelete: true, active: false }), />Reactivar</);
  assert.match(ui.cardButtons({ canEdit: true, canDelete: true, active: true }), />Desactivar</);
  assert.doesNotMatch(ui.cardButtons({ canEdit: true, canDelete: false, active: false }), /data-action="status"/);
});

test('reactiva el registro y vuelve a cargar su listado', async () => {
  const originalToast = ui.toast;
  const originalPatch = context.window.Hook.patch;
  const actions = [];
  context.window.Hook.patch = async (path, request) => actions.push([path, request.active]);
  ui.toast = (message) => actions.push(message);
  try {
    await ui.toggleCatalogStatus('/api/1/categories', { id: '3', active: false }, { dataset: {} },
      () => actions.push('recarga'));
    assert.deepEqual(actions, [['/api/1/categories/3/status', true], 'recarga', 'Registro reactivado.']);
  } finally {
    ui.toast = originalToast;
    context.window.Hook.patch = originalPatch;
  }
});

test('filtra organizaciones por nombre o correo', () => {
  const organizations = [
    { name: 'Taller Güemes', email: 'contacto@guemes.com' },
    { name: 'Reparaciones Norte', email: 'ventas@norte.com' },
  ];

  assert.equal(ui.filterOrganizations(organizations, 'GÜEMES').length, 1);
  assert.equal(ui.filterOrganizations(organizations, 'VENTAS@').length, 1);
  assert.equal(ui.filterOrganizations(organizations, 'inexistente').length, 0);
  assert.equal(ui.filterOrganizations(organizations, '  ').length, 2);
});

test('valida nombres de empresa con signos comunes', () => {
  const validate = ui.rules.organizationName[0];

  for (const name of [
    'Taller 24/7',
    'Reparaciones S.A. de C.V.',
    'Hook & Más',
    'Güemes',
  ]) {
    assert.equal(validate(name), true, `Debe aceptar: ${name}`);
  }

  assert.equal(validate('Taller @'), false);
});

test('valida nombres de personas con letras Unicode', () => {
  const validate = ui.rules.personName[0];

  assert.equal(validate('María Güemes'), true);
  assert.equal(validate("Anne O'Neil"), true);
  assert.equal(validate('Ana-María'), true);
  assert.equal(validate('Ana 123'), false);
});
