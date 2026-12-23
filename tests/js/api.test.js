const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// Los objetos vienen de otro contexto de vm: se comparan por estructura JSON.
const deepEqual = (actual, expected, message) => assert.deepEqual(JSON.parse(JSON.stringify(actual)), expected, message);

const source = fs.readFileSync(path.join(__dirname, '..', '..', 'static', 'js', 'core', 'api.js'), 'utf8');
const productPanelsSource = fs.readFileSync(path.join(__dirname, '..', '..', 'static', 'js', 'inventory', 'product-panels.js'), 'utf8');

/** Respuesta mínima de fetch. */
function reply(status, body) {
  const text = body === undefined ? '' : typeof body === 'string' ? body : JSON.stringify(body);
  return { status, ok: status >= 200 && status < 300, text: async () => text };
}

/**
 * Carga api.js en un contexto limpio.
 *  session: contenido de <script id="hook-session"> (string) o undefined si no existe
 *  handler(path, init): respuesta de fetch (o lanza para simular red caída)
 */
function load({ session, handler = async () => reply(200, {}) } = {}) {
  const calls = [];
  const window = { location: { href: '/actual' } };
  const context = {
    window,
    URLSearchParams,
    JSON,
    document: {
      getElementById: (id) => (id === 'hook-session' && session !== undefined ? { textContent: session } : null),
    },
    fetch: async (url, init) => {
      calls.push({ url, init });
      return handler(url, init);
    },
  };
  vm.runInNewContext(source, context);
  return { Hook: window.Hook, window, calls };
}

const adminSession = JSON.stringify({
  user: { id: '1', organizationId: '7', isPlatform: false, permissions: ['Inventory.View', 'Users.*'] },
});

test('lee la sesión que manda el servidor', () => {
  const { Hook } = load({ session: adminSession });
  assert.equal(Hook.user.id, '1');
  assert.equal(Hook.orgId, '7');
  assert.equal(Hook.org('clients'), '/api/7/clients');
});

test('sin sesión o con JSON roto no hay usuario y org() falla', () => {
  for (const session of [undefined, 'null', '{no es json']) {
    const { Hook } = load({ session });
    assert.equal(Hook.user, null);
    assert.equal(Hook.orgId, null);
    assert.throws(() => Hook.org('clients'), /organización/);
    assert.equal(Hook.can('Inventory.View'), false);
  }
});

test('can() compara permisos sin distinguir mayúsculas y acepta el comodín', () => {
  const { Hook } = load({ session: adminSession });
  assert.equal(Hook.can('inventory.view'), true);
  assert.equal(Hook.can('Inventory.Update'), false);

  const root = load({ session: JSON.stringify({ user: { organizationId: '1', permissions: ['*'] } }) }).Hook;
  assert.equal(root.can('Inventory.Update'), true);
});

test('Organizations.* solo vale en la organización de plataforma', () => {
  const taller = load({ session: JSON.stringify({ user: { organizationId: '2', isPlatform: false, permissions: ['*'] } }) }).Hook;
  assert.equal(taller.can('Organizations.View'), false);
  const plataforma = load({ session: JSON.stringify({ user: { organizationId: '1', isPlatform: true, permissions: ['Organizations.View'] } }) }).Hook;
  assert.equal(plataforma.can('organizations.view'), true);
});

test('GET manda la cookie y no lleva cuerpo; devuelve el JSON', async () => {
  const { Hook, calls } = load({ session: adminSession, handler: async () => reply(200, { items: [1], total: 1 }) });
  const out = await Hook.get('/api/7/clients');
  deepEqual(out, { items: [1], total: 1 });
  assert.equal(calls[0].url, '/api/7/clients');
  assert.equal(calls[0].init.method, 'GET');
  assert.equal(calls[0].init.credentials, 'same-origin');
  assert.equal(calls[0].init.body, undefined);
  assert.equal(calls[0].init.headers['Content-Type'], undefined);
});

test('POST, PUT, PATCH y DELETE serializan el cuerpo como JSON', async () => {
  const { Hook, calls } = load({ session: adminSession });
  await Hook.post('/p', { a: 1 });
  await Hook.put('/p/1', { b: 2 });
  await Hook.patch('/p/1/status', { active: false });
  await Hook.del('/p/1');
  deepEqual(
    calls.map((c) => [c.init.method, c.init.body]),
    [['POST', '{"a":1}'], ['PUT', '{"b":2}'], ['PATCH', '{"active":false}'], ['DELETE', null]],
  );
  assert.equal(calls[0].init.headers['Content-Type'], 'application/json');
});

test('post() sin cuerpo manda un objeto vacío', async () => {
  const { Hook, calls } = load({ session: adminSession });
  await Hook.post('/api/auth/logout');
  assert.equal(calls[0].init.body, '{}');
});

test('una respuesta vacía (204) devuelve null y el texto que no es JSON se devuelve tal cual', async () => {
  const empty = load({ handler: async () => reply(204) }).Hook;
  assert.equal(await empty.del('/x'), null);
  const plain = load({ handler: async () => reply(200, 'ok') }).Hook;
  assert.equal(await plain.get('/health'), 'ok');
});

test('un error de la API muestra detail y usa un mensaje genérico si falta', async () => {
  const cases = [
    [{ type: 'about:blank', title: 'Solicitud inválida', status: 400, detail: 'Detalle' }, 'Detalle'],
    [{ message: 'Mensaje', title: 'Título' }, 'Ocurrió un error (400).'],
    [{}, 'Ocurrió un error (400).'],
  ];
  for (const [body, message] of cases) {
    const { Hook } = load({ handler: async () => reply(400, body) });
    await assert.rejects(Hook.get('/x'), (err) => {
      assert.ok(err instanceof Hook.ApiError);
      assert.equal(err.status, 400);
      assert.equal(err.message, message);
      deepEqual(err.body, body);
      return true;
    });
  }
});

test('un error con cuerpo que no es JSON conserva el texto en body', async () => {
  const { Hook } = load({ handler: async () => reply(502, 'Bad Gateway') });
  await assert.rejects(Hook.get('/x'), (err) => err.status === 502 && err.body === 'Bad Gateway' && /502/.test(err.message));
});

test('si fetch falla, lanza ApiError con estado 0', async () => {
  const { Hook } = load({
    handler: async () => {
      throw new TypeError('network');
    },
  });
  await assert.rejects(Hook.get('/x'), (err) => err instanceof Hook.ApiError && err.status === 0 && /conexión/.test(err.message));
});

test('un 401 fuera de /api/auth/ manda al login', async () => {
  const { Hook, window } = load({ handler: async () => reply(401, { detail: 'x' }) });
  await assert.rejects(Hook.get('/api/7/clients'), (err) => err.status === 401 && /sesión/.test(err.message));
  assert.equal(window.location.href, '/login');
});

test('un 401 de /api/auth/* (credenciales malas) no redirige y muestra el detalle', async () => {
  const { Hook, window } = load({ handler: async () => reply(401, { detail: 'El email o la contraseña no son válidos.' }) });
  await assert.rejects(Hook.post('/api/auth/login', {}), (err) => err.status === 401 && /contraseña/.test(err.message));
  assert.equal(window.location.href, '/actual');
});

test('getPage arma la consulta y omite los valores vacíos', async () => {
  const { Hook, calls } = load();
  await Hook.getPage('/api/7/clients', { page: 2, pageSize: 5, q: '', sort: null, active: false, extra: undefined });
  assert.equal(calls[0].url, '/api/7/clients?page=2&pageSize=5&active=false');
});

test('getAllPages recorre todas las páginas de 200 en 200', async () => {
  const total = 450;
  const { Hook, calls } = load({
    handler: async (url) => {
      const params = new URLSearchParams(url.split('?')[1]);
      const page = Number(params.get('page'));
      const size = Number(params.get('pageSize'));
      const from = (page - 1) * size;
      const items = Array.from({ length: Math.max(0, Math.min(size, total - from)) }, (_, i) => from + i);
      return reply(200, { items, total });
    },
  });
  const items = await Hook.getAllPages('/api/7/products', { active: true });
  assert.equal(items.length, total);
  assert.equal(items[449], 449);
  assert.equal(calls.length, 3);
  assert.match(calls[0].url, /active=true/);
});

test('getAllPages se detiene si una página llega vacía', async () => {
  let n = 0;
  const { Hook, calls } = load({ handler: async () => reply(200, { items: n++ === 0 ? [1] : [], total: 999 }) });
  deepEqual(await Hook.getAllPages('/api/7/products'), [1]);
  assert.equal(calls.length, 2);
});

test('activeCatalog guarda la consulta en caché y devuelve [] si no hay permiso (403)', async () => {
  const ok = load({ handler: async () => reply(200, { items: ['a'], total: 1 }) });
  const first = ok.Hook.activeCatalog('/api/7/brands');
  const second = ok.Hook.activeCatalog('/api/7/brands');
  deepEqual(await Promise.all([first, second]), [['a'], ['a']]);
  assert.equal(ok.calls.length, 1);

  const denied = load({ handler: async () => reply(403, { detail: 'No' }) });
  let forbidden;
  deepEqual(await denied.Hook.activeCatalog('/api/7/brands', { onForbidden: (err) => { forbidden = err; } }), []);
  assert.equal(forbidden.status, 403);
});

test('activeCatalog propaga otros errores y no los deja en caché', async () => {
  let fail = true;
  const { Hook, calls } = load({ handler: async () => (fail ? reply(500, { detail: 'Caído' }) : reply(200, { items: ['b'], total: 1 })) });
  await assert.rejects(Hook.activeCatalog('/api/7/brands'), (err) => err.status === 500);
  fail = false;
  deepEqual(await Hook.activeCatalog('/api/7/brands'), ['b']);
  assert.equal(calls.length, 2);
});

function loadProductPanels(handler) {
  const { Hook, window } = load({ session: adminSession, handler });
  const errors = [];
  const forms = [];
  Hook.ui = { error: (err) => errors.push(err) };
  Hook.productForm = () => (_product, catalogs) => forms.push(catalogs);
  vm.runInNewContext(productPanelsSource, { window });
  return { panels: Hook.productPanels({ endpoint: Hook.org('products') }), errors, forms };
}

test('Productos muestra el error de catálogo y permite reintentar', async () => {
  let failed = true;
  const { panels, errors, forms } = loadProductPanels(async (url) => {
    if (failed && url.includes('/brands?')) return reply(500, { detail: 'Servicio no disponible.' });
    return reply(200, { items: [{ id: '1', name: 'Opción' }], total: 1 });
  });
  await panels.openCreate();
  assert.equal(errors.length, 1);
  assert.match(errors[0].message, /catálogos de productos.*Servicio no disponible/);
  assert.equal(forms.length, 0);

  failed = false;
  await panels.openCreate();
  assert.equal(forms.length, 1);
  assert.equal(forms[0].brands[0].name, 'Opción');
});

test('Productos avisa si faltan permisos y mantiene disponibles los demás catálogos', async () => {
  const { panels, errors, forms } = loadProductPanels(async (url) => {
    if (url.includes('/models?') || url.includes('/suppliers?')) return reply(403, { detail: 'Acceso denegado.' });
    return reply(200, { items: [{ id: '1', name: 'Opción' }], total: 1 });
  });
  await panels.openCreate();
  assert.equal(errors.length, 1);
  assert.match(errors[0].message, /permiso.*catálogos de productos/);
  assert.equal(forms.length, 1);
  assert.equal(forms[0].suppliers.length, 0);
  assert.equal(forms[0].brands[0].name, 'Opción');
});

test('crear un elemento de catálogo invalida su caché', async () => {
  let value = 'antes';
  const { Hook, calls } = load({
    handler: async (url, init) => {
      if (init.method === 'POST') {
        value = 'después';
        return reply(201, { id: '2' });
      }
      return reply(200, { items: [value], total: 1 });
    },
  });
  deepEqual(await Hook.activeCatalog('/api/7/brands'), ['antes']);
  await Hook.post('/api/7/brands', { name: 'Nueva' });
  deepEqual(await Hook.activeCatalog('/api/7/brands'), ['después']);
  assert.equal(calls.length, 3);
});

test('editar un elemento de catálogo invalida su caché', async () => {
  let value = 'antes';
  const { Hook, calls } = load({
    handler: async (url, init) => {
      if (init.method === 'PUT') {
        value = 'después';
        return reply(200, { id: '1' });
      }
      return reply(200, { items: [value], total: 1 });
    },
  });
  deepEqual(await Hook.activeCatalog('/api/7/categories'), ['antes']);
  await Hook.put('/api/7/categories/1', { name: 'Editada' });
  deepEqual(await Hook.activeCatalog('/api/7/categories'), ['después']);
  assert.equal(calls.length, 3);
});

test('cambiar el estado o eliminar un elemento de catálogo invalida su caché', async () => {
  let value = 'antes';
  const { Hook, calls } = load({
    handler: async (url, init) => {
      if (init.method === 'PATCH' || init.method === 'DELETE') {
        value = 'después';
        return reply(200, {});
      }
      return reply(200, { items: [value], total: 1 });
    },
  });
  deepEqual(await Hook.activeCatalog('/api/7/brands'), ['antes']);
  await Hook.patch('/api/7/brands/1/status', { active: false });
  deepEqual(await Hook.activeCatalog('/api/7/brands'), ['después']);

  value = 'antes';
  await Hook.activeCatalog('/api/7/categories');
  await Hook.del('/api/7/categories/1');
  deepEqual(await Hook.activeCatalog('/api/7/categories'), ['después']);
  assert.equal(calls.length, 6);
});

test('un alta o edición fallida conserva la caché del catálogo', async () => {
  const { Hook, calls } = load({
    handler: async (url, init) => {
      if (init.method === 'POST' || init.method === 'PUT') return reply(409, { detail: 'Duplicado' });
      return reply(200, { items: ['original'], total: 1 });
    },
  });
  const first = Hook.activeCatalog('/api/7/brands');
  deepEqual(await first, ['original']);
  await assert.rejects(Hook.post('/api/7/brands', { name: 'Duplicada' }), (err) => err.status === 409);
  await assert.rejects(Hook.put('/api/7/brands/1', { name: 'Duplicada' }), (err) => err.status === 409);
  deepEqual(await Hook.activeCatalog('/api/7/brands'), ['original']);
  assert.equal(calls.length, 3);
});

test('logout manda al login aunque la llamada falle', async () => {
  const ok = load({ handler: async () => reply(204) });
  await ok.Hook.logout();
  assert.equal(ok.window.location.href, '/login');
  assert.equal(ok.calls[0].url, '/api/auth/logout');

  const down = load({
    handler: async () => {
      throw new TypeError('network');
    },
  });
  await assert.rejects(down.Hook.logout(), (err) => err.status === 0);
  assert.equal(down.window.location.href, '/login');
});

test('isOwnUser distingue al usuario con sesión', () => {
  const { Hook } = load({ session: adminSession });
  assert.equal(Hook.isOwnUser({ id: '1' }), true);
  assert.equal(Hook.isOwnUser({ id: '2' }), false);
  assert.equal(load().Hook.isOwnUser({ id: '1' }), false);
});
