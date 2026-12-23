const { test } = require('node:test');
const assert = require('node:assert/strict');
const loadUI = require('./load-ui');

// Los objetos vienen de otro contexto de vm: se comparan por estructura JSON.
const deepEqual = (actual, expected, message) => assert.deepEqual(JSON.parse(JSON.stringify(actual)), expected, message);

// Helpers puros de ui.js que no dependen del DOM (los de listas y catálogos
// están en ui.test.js).
const logged = [];
const context = {
  window: {},
  setTimeout,
  clearTimeout,
  URL,
  console: { error: (...args) => logged.push(args) },
  document: { addEventListener: () => {} },
};
loadUI(context);
const ui = context.window.Hook.ui;

test('esc escapa HTML y tolera null y undefined', () => {
  assert.equal(ui.esc('<a href="x">O\'Neil & co</a>'), '&lt;a href=&quot;x&quot;&gt;O&#39;Neil &amp; co&lt;/a&gt;');
  assert.equal(ui.esc(null), '');
  assert.equal(ui.esc(undefined), '');
  assert.equal(ui.esc(0), '0');
});

test('money y number2 dan dos decimales con separador de miles', () => {
  assert.equal(ui.money(1234.5), '$1,234.50');
  assert.equal(ui.money(0), '$0.00');
  assert.equal(ui.money(null), '$0.00');
  assert.equal(ui.money('12'), '$12.00');
  assert.equal(ui.number2(1234567.891), '1,234,567.89');
  assert.equal(ui.number2(undefined), '0.00');
});

test('norm pasa a minúsculas y vacía null', () => {
  assert.equal(ui.norm('HoLa'), 'hola');
  assert.equal(ui.norm(null), '');
  assert.equal(ui.norm(undefined), '');
  assert.equal(ui.norm(42), '42');
});

test('norm empareja mayúsculas y acentos de nombres, también en Unicode descompuesto', () => {
  for (const [stored, query] of [['Güemes', 'guemes'], ['José', 'JOSE'], ['ÑANDÚ', 'nandu']]) {
    assert.equal(ui.norm(stored), ui.norm(query));
    assert.equal(ui.norm(stored.normalize('NFD')), ui.norm(query));
  }
  assert.equal(ui.norm('ÁÉÍÓÚ Ü Ñ - 42'), 'aeiou u n - 42');
});

test('icon arma el ícono de Font Awesome con su clase extra', () => {
  assert.equal(ui.icon('pen'), '<i class="fa-solid fa-pen " aria-hidden="true"></i>');
  assert.match(ui.icon('pen', 'x'), /fa-pen x"/);
});

test('statusPill y actionBtn arman el HTML esperado', () => {
  assert.match(ui.statusPill(true), /pill--success[^>]*>Activo</);
  assert.match(ui.statusPill(false), /pill--danger[^>]*>Inactivo</);
  const btn = ui.actionBtn('edit', 'pen', 'Editar "x"');
  assert.match(btn, /data-action="edit"/);
  assert.match(btn, /aria-label="Editar &quot;x&quot;"/);
  assert.match(btn, /title="Editar &quot;x&quot;"/);
});

test('cada campo enlaza su etiqueta y ayudas con un identificador propio', () => {
  const props = { label: 'Correo', name: 'email', required: true, hint: 'Usa tu correo de trabajo.' };
  const first = ui.field(props);
  const id = first.match(/<label for="([^"]+)"/)[1];
  assert.ok(first.includes(`<input id="${id}"`));
  assert.ok(first.includes(`aria-describedby="${id}-error ${id}-hint"`));
  assert.ok(first.includes('aria-required="true"'));
  assert.ok(first.includes(`id="${id}-error"`));
  assert.ok(first.includes(`id="${id}-hint"`));
  assert.ok(!ui.field(props).includes(`for="${id}"`));
  assert.match(ui.ddField({ label: 'Rol', id: 'ddRole' }), /<label for="ddRole-trigger"[^>]*>Rol<\/label>/);
});

test('cardButtons no muestra nada sin permisos y respeta cada permiso', () => {
  assert.equal(ui.cardButtons({ canEdit: false, canDelete: false }), '');
  const onlyEdit = ui.cardButtons({ canEdit: true, canDelete: false });
  assert.match(onlyEdit, /data-action="edit"/);
  assert.doesNotMatch(onlyEdit, /data-action="delete"/);
  assert.doesNotMatch(ui.cardButtons({ canEdit: true, canDelete: true }), /data-action="status"/);
});

test('ui.error registra el error y avisa con su mensaje o el de respaldo', () => {
  const original = ui.toast;
  const shown = [];
  ui.toast = (message, type) => shown.push([message, type]);
  try {
    ui.error(new Error('Falló algo'));
    ui.error(null, 'Respaldo');
    ui.error({});
    deepEqual(shown, [['Falló algo', 'error'], ['Respaldo', 'error'], ['Ocurrió un error.', 'error']]);
    assert.equal(logged.length, 3);
  } finally {
    ui.toast = original;
  }
});

test('passwordError pide 8 caracteres con letra y número', () => {
  assert.match(ui.passwordError('corta1'), /8 caracteres/);
  assert.match(ui.passwordError('sololetras'), /letra y un número/);
  assert.match(ui.passwordError('12345678'), /letra y un número/);
  assert.equal(ui.passwordError('Clave-1234'), '');
  assert.equal(ui.passwordError('Contraseña1'), '');
  assert.match(ui.passwordError(undefined), /8 caracteres/);
});

test('isRFC acepta persona moral y física, con o sin minúsculas', () => {
  assert.equal(ui.isRFC('ABC010101AB1'), true);
  assert.equal(ui.isRFC('abcd010101ab1'), true);
  assert.equal(ui.isRFC('ÑAB010101AB1'), true);
  assert.equal(ui.isRFC('AB010101AB1'), false);
  assert.equal(ui.isRFC('ABC01010AB1'), false);
  assert.equal(ui.isRFC(''), false);
  assert.equal(ui.isRFC(null), false);
});

test('phoneDigits quita lo que no es dígito y el 52 de la lada', () => {
  assert.equal(ui.phoneDigits('(662) 123-4567'), '6621234567');
  assert.equal(ui.phoneDigits('+52 662 123 4567'), '6621234567');
  assert.equal(ui.phoneDigits('526621234567'), '6621234567');
  assert.equal(ui.phoneDigits(null), '');
});

test('phoneKindLabel traduce el tipo y usa Fijo por omisión', () => {
  assert.equal(ui.phoneKindLabel('celular'), 'Celular');
  assert.equal(ui.phoneKindLabel('whatsapp'), 'WhatsApp');
  assert.equal(ui.phoneKindLabel('otro'), 'Fijo');
  assert.equal(ui.phoneKindLabel(undefined), 'Fijo');
});

test('phonesOf usa phones o, si no vienen, arma la lista con phone1 y phone2', () => {
  const phones = [{ kind: 'celular', number: '6621234567', isPrimary: true }];
  assert.equal(ui.phonesOf({ phones, phone1: 'x' }), phones);
  deepEqual(ui.phonesOf({ phone1: '111', phone2: '222' }), [
    { kind: 'fijo', number: '111', isPrimary: true },
    { kind: 'celular', number: '222', isPrimary: false },
  ]);
  deepEqual(ui.phonesOf({ phone2: '222' }), [{ kind: 'celular', number: '222', isPrimary: true }]);
  deepEqual(ui.phonesOf({ phone: '333' }), [{ kind: 'fijo', number: '333', isPrimary: true }]);
  deepEqual(ui.phonesOf({ phones: [] }), []);
  deepEqual(ui.phonesOf(null), []);
});

test('phonesText escapa el número y marca el principal; sin teléfonos da un guion', () => {
  const html = ui.phonesText({ phones: [{ kind: 'celular', number: '<b>1</b>', isPrimary: true }, { kind: 'fijo', number: '2', isPrimary: false }] });
  assert.match(html, /&lt;b&gt;1&lt;\/b&gt; <span[^>]*>\(Celular, principal\)</);
  assert.match(html, /<br>2 <span[^>]*>\(Fijo\)</);
  assert.equal(ui.phonesText({}), '—');
});

test('las reglas de validación aceptan lo vacío y rechazan lo mal formado', () => {
  const [email] = ui.rules.email;
  assert.equal(email(''), true);
  assert.equal(email('a@b.co'), true);
  assert.equal(email('a@b'), false);
  assert.equal(email('a b@c.d'), false);

  const [required] = ui.rules.required;
  assert.equal(required('x'), true);
  assert.equal(required(''), false);

  const [phone] = ui.rules.phone;
  assert.equal(phone('6621234567'), true);
  assert.equal(phone('123'), false);

  const [url] = ui.rules.url;
  assert.equal(url('https://a.mx'), true);
  assert.equal(url('a.mx'), false);

  const [password] = ui.rules.password;
  assert.equal(password(''), true);
  assert.equal(password('Clave-1234'), true);
  assert.equal(password('corta'), false);

  const [pattern, message] = ui.rules.pattern(/^\d{5}$/);
  assert.equal(pattern(''), true);
  assert.equal(pattern('83000'), true);
  assert.equal(pattern('8300'), false);
  assert.match(message, /no es válido/);
});

test('csvCell entrecomilla comas, saltos de línea y punto y coma', () => {
  assert.equal(ui.csvCell('a,b'), '"a,b"');
  assert.equal(ui.csvCell('a;b'), '"a;b"');
  assert.equal(ui.csvCell('a\nb'), '"a\nb"');
});

test('csvCell deja los números negativos como número y protege las fórmulas', () => {
  assert.equal(ui.csvCell(-5), '-5');
  assert.equal(ui.csvCell('-12.50'), '-12.50');
  assert.equal(ui.csvCell('-1+2'), "'-1+2");
  assert.equal(ui.csvCell('-cmd|calc'), "'-cmd|calc");
  assert.equal(ui.csvCell('=SUMA(A1)'), "'=SUMA(A1)");
  assert.equal(ui.csvCell('+5'), "'+5");
});

test('date y dateTime devuelven vacío sin valor y el texto original si no es fecha', () => {
  assert.equal(ui.date(''), '');
  assert.equal(ui.date(null), '');
  assert.equal(ui.date('no-es-fecha'), 'no-es-fecha');
  assert.equal(ui.dateTime(undefined), '');
  assert.equal(ui.dateTime('tampoco'), 'tampoco');
  assert.equal(ui.date('2026-11-04T12:00:00'), '04/11/2026');
  assert.equal(ui.date(new Date(2026, 0, 2, 12)), '02/01/2026');
  assert.equal(ui.date('2026-11-04'), '04/11/2026');
  assert.equal(ui.dateTime('2026-11-04T09:05:00'), '04/11/2026 09:05');
  assert.equal(ui.dateTime(new Date(2026, 0, 2, 23, 59)), '02/01/2026 23:59');
});

test('usa singular y plural al pedir IMEI o números de serie', () => {
  assert.equal(ui.serialCount(1), '1 IMEI o número de serie');
  assert.equal(ui.serialCount(2), '2 IMEI o números de serie');
});

test('formValues lee los campos con name: texto, casillas y números', () => {
  const field = (props) => props;
  const scope = {
    querySelectorAll: () => [
      field({ name: 'name', type: 'text', value: ' Ana ' }),
      field({ name: 'active', type: 'checkbox', checked: true }),
    ],
  };
  const values = ui.formValues(scope);
  assert.equal(values.active, true);
  assert.ok('name' in values);
});
