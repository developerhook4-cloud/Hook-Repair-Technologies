/*
  Hook Repair — núcleo del frontend.

  La sesión viene del servidor en <script id="hook-session"> y todas las
  llamadas a la API pasan por Hook.api(), que manda la cookie de sesión y,
  si la sesión ya no es válida (401), regresa al login.
*/
(function () {
  'use strict';

  const Hook = (window.Hook = window.Hook || {});

  // ── Sesión ──────────────────────────────────────────────────────────
  let session = null;
  const sessionEl = document.getElementById('hook-session');
  if (sessionEl) {
    try {
      session = JSON.parse(sessionEl.textContent || 'null');
    } catch (_) {
      session = null;
    }
  }

  Hook.session = session;
  Hook.user = session ? session.user : null;
  Hook.orgId = Hook.user ? Hook.user.organizationId : null;
  Hook.isOwnUser = (user) => !!Hook.user && user.id === Hook.user.id;

  /** ¿El usuario tiene este permiso? */
  Hook.can = function (permission) {
    // Organizations.* solo vale en la organización de plataforma (igual que en el servidor).
    if (/^organizations\./i.test(String(permission)) && !(Hook.user && Hook.user.isPlatform)) return false;
    const perms = (Hook.user && Hook.user.permissions) || [];
    return perms.some((p) => p === '*' || String(p).toLowerCase() === String(permission).toLowerCase());
  };

  /** Ruta de la API para un recurso de la organización: Hook.org('clients') → /api/<org>/clients */
  Hook.org = function (resource) {
    if (!Hook.orgId) throw new Error('Se requiere una organización con sesión.');
    return `/api/${Hook.orgId}/${resource}`;
  };

  // ── Llamadas a la API ───────────────────────────────────────────────
  class ApiError extends Error {
    constructor(status, message, body) {
      super(message);
      this.status = status;
      this.body = body;
    }
  }
  Hook.ApiError = ApiError;

  Hook.api = async function (method, path, body) {
    const headers = { Accept: 'application/json, application/problem+json' };
    const init = { method, headers, credentials: 'same-origin' };
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(body);
    }

    let res;
    try {
      res = await fetch(path, init);
    } catch (_) {
      throw new ApiError(0, 'No se pudo conectar con el servidor. Revisa tu conexión.');
    }

    const text = await res.text();
    let data = null;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch (_) {
        data = text;
      }
    }

    if (res.status === 401 && !path.startsWith('/api/auth/')) {
      window.location.href = '/login';
      throw new ApiError(401, 'Tu sesión terminó. Inicia sesión de nuevo.', data);
    }
    if (!res.ok) {
      const msg = data?.detail || `Ocurrió un error (${res.status}).`;
      throw new ApiError(res.status, msg, data);
    }
    return data;
  };

  Hook.get = (path) => Hook.api('GET', path);
  Hook.getPage = (path, params) => {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries(params)) {
      if (value !== '' && value != null) query.set(key, value);
    }
    return Hook.get(`${path}?${query}`);
  };

  Hook.getAllPages = async function (path, params = {}) {
    const pageSize = 200;
    const first = await Hook.getPage(path, { ...params, page: 1, pageSize });
    const items = first.items;
    for (let page = 2; (page - 1) * pageSize < first.total; page++) {
      const result = await Hook.getPage(path, { ...params, page, pageSize });
      if (!result.items.length) break;
      items.push(...result.items);
    }
    return items;
  };

  const catalogs = new Map();
  Hook.activeCatalog = function (path, { onForbidden } = {}) {
    if (!catalogs.has(path)) {
      catalogs.set(path, Hook.getAllPages(path, { active: true }).catch((err) => {
        catalogs.delete(path);
        throw err;
      }));
    }
    return catalogs.get(path).catch((err) => {
      if (err.status !== 403) throw err;
      onForbidden?.(err);
      return [];
    });
  };
  // Tras un cambio exitoso se descartan los catálogos cacheados cuya ruta es la
  // del cambio o un prefijo de ella (/api/7/brands para /api/7/brands/1/status).
  async function mutateCatalog(method, path, body) {
    const result = await Hook.api(method, path, body);
    for (const collection of [...catalogs.keys()]) {
      if (path === collection || path.startsWith(collection + '/')) catalogs.delete(collection);
    }
    return result;
  }
  Hook.post = (path, body) => mutateCatalog('POST', path, body === undefined ? {} : body);
  Hook.put = (path, body) => mutateCatalog('PUT', path, body);
  Hook.patch = (path, body) => mutateCatalog('PATCH', path, body);
  Hook.del = (path) => mutateCatalog('DELETE', path);

  /** Cerrar sesión y volver al login. */
  Hook.logout = async function () {
    try {
      await Hook.post('/api/auth/logout');
    } finally {
      window.location.href = '/login';
    }
  };
})();
