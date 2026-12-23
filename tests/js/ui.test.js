const { test } = require('node:test');
const assert = require('node:assert/strict');
const loadUI = require('./load-ui');

const context = {
  window: {},
  setTimeout,
  clearTimeout,
  URL,
  document: {
    addEventListener: () => {},
  },
};

loadUI(context);

const ui = context.window.Hook.ui;

test('crudPage exporta con los filtros y confirma el borrado con el impacto del servidor', async () => {
  const browser = { window: {}, setTimeout, clearTimeout, document: { addEventListener() {} } };
  loadUI(browser);
  const Hook = browser.window.Hook;
  const { ui } = Hook;
  const requests = [];
  const row = { id: '3', name: 'Marca de prueba' };
  let view, pager, confirm, clickExport, exported;
  Hook.getPage = async (path, query) => {
    requests.push({ path, ...query });
    return { items: [row], total: 11 };
  };
  Hook.getAllPages = async (path, query) => {
    requests.push({ path, ...query });
    return [row];
  };
  Hook.del = async (path) => requests.push(path);
  ui.cardList = (_, options) => {
    view = options;
    return { render(rows) { assert.deepEqual(rows, [row]); } };
  };
  ui.pagination = (_, options) => { pager = options; };
  ui.confirmDelete = (options) => { confirm = options; };
  ui.toast = (message) => requests.push(message);
  ui.downloadCSV = (name, _, rows) => { exported = [name, rows]; };
  const exportButton = { dataset: {}, addEventListener(_, fn) { clickExport = fn; } };

  const page = ui.crudPage({
    endpoint: '/api/1/brands',
    container: {},
    search: null,
    pager: {},
    labels: { deleteTitle: 'Eliminar marca' },
    params: () => ({ active: true }),
    rowHtml: () => '',
    csv: { button: exportButton, filename: 'marcas.csv', columns: [] },
    deletion: { prepare: async (path) => ({ path: path + '?modelCount=2', detail: 'Se eliminarán 2 modelos asociados.' }) },
  });
  await page.load();
  assert.equal(pager.total, 3);
  await pager.onChange(2);
  assert.equal(requests.at(-1).page, 2);
  await page.state.sortBy('name');
  clickExport({ currentTarget: exportButton });
  await new Promise(setImmediate);
  assert.deepEqual(requests.at(-1), { path: '/api/1/brands', active: true, q: '', sort: 'name' });
  assert.deepEqual(exported, ['marcas.csv', [row]]);

  await view.onAction('delete', row, { dataset: {} });
  assert.equal(confirm.detail, 'Se eliminarán 2 modelos asociados.');
  await confirm.onConfirm();
  assert.equal(requests.at(-3), '/api/1/brands/3?modelCount=2');
  assert.equal(requests.at(-2).page, 1);
  assert.equal(requests.at(-1), 'Registro eliminado');

  ui.toastSaved(false);
  ui.toastSaved(true);
  assert.deepEqual(requests.slice(-2), ['Registro creado', 'Cambios guardados']);
});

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

test('solicita páginas al servidor y descarta respuestas anteriores', async () => {
  const requests = [];
  context.window.Hook.getPage = (path, params) => new Promise((resolve) => requests.push({ path, ...params, resolve }));
  const state = ui.listState({ endpoint: '/api/organizations', perPage: 2, render() {} });
  const initial = state.refresh();
  assert.equal(requests[0].path, '/api/organizations');
  assert.equal(requests[0].pageSize, 2);
  requests[0].resolve({ items: ['A', 'B'], total: 5 });
  await initial;
  assert.equal(state.totalPages, 3);

  const old = state.goTo(2);
  state.setTerm('Güemes');
  const sorted = state.sortBy('name');
  assert.equal(requests[1].page, 2);
  assert.equal(requests[2].page, 1);
  assert.equal(requests[2].q, 'Güemes');
  assert.equal(requests[2].sort, 'name');
  requests[2].resolve({ items: ['Taller Güemes'], total: 1 });
  await sorted;
  requests[1].resolve({ items: ['C', 'D'], total: 5 });
  await old;
  assert.deepEqual(state.pageRows, ['Taller Güemes']);
  assert.equal(state.totalPages, 1);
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
  assert.equal(validate('Juan Jr.'), true);
  assert.equal(validate('Ana 123'), false);
});

test('rechaza nombres de personas con marcado HTML', () => {
  const validate = ui.rules.personName[0];

  assert.equal(validate('<b>Ana</b>'), false);
  assert.equal(validate('Ana <script>'), false);
  assert.equal(validate('Ana@'), false);
});

test('el teléfono acepta 10 dígitos o +52 y rechaza 9 u 11', () => {
  assert.equal(ui.isPhone('6621234567'), true);
  assert.equal(ui.isPhone('(662) 123-4567'), true);
  assert.equal(ui.isPhone('+52 662 123 4567'), true);
  assert.equal(ui.isPhone('526621234567'), true);
  assert.equal(ui.isPhone(''), true);
  assert.equal(ui.isPhone('662123456'), false);
  assert.equal(ui.isPhone('66212345678'), false);
  assert.equal(ui.isPhone('+1 662 123 4567'), false);
  assert.equal(ui.isPhone('662abc4567'), false);
});

test('la página web acepta solo URL http o https con host', () => {
  assert.equal(ui.isHttpUrl(''), true);
  assert.equal(ui.isHttpUrl('https://www.ejemplo.com/ruta'), true);
  assert.equal(ui.isHttpUrl('ejemplo.com'), false);
  assert.equal(ui.isHttpUrl('javascript:alert(1)'), false);
  assert.equal(ui.isHttpUrl('ftp://ejemplo.com'), false);
});

test('escapa fórmulas al exportar CSV', () => {
  // Excel/Sheets ejecutan celdas que empiezan con = + - @ tab o CR (KAN-166).
  assert.equal(ui.csvCell('=SUM(A1)'), "'=SUM(A1)");
  assert.equal(ui.csvCell('+1'), "'+1");
  assert.equal(ui.csvCell('-1+1'), "'-1+1");
  // Un número negativo no es fórmula: queda como número (H-10).
  assert.equal(ui.csvCell('-1'), '-1');
  assert.equal(ui.csvCell('@x'), "'@x");
  assert.equal(ui.csvCell('\tx'), "'\tx");
  assert.equal(ui.csvCell('\rx'), '"\'\rx"');
  // Se combina con el entrecomillado normal.
  assert.equal(ui.csvCell('=1,2'), '"\'=1,2"');
  // Texto normal, vacíos y números quedan igual.
  assert.equal(ui.csvCell('Ana 123'), 'Ana 123');
  assert.equal(ui.csvCell(''), '');
  assert.equal(ui.csvCell(null), '');
  assert.equal(ui.csvCell(undefined), '');
  assert.equal(ui.csvCell(42), '42');
  assert.equal(ui.csvCell('a "b"'), '"a ""b"""');
});
