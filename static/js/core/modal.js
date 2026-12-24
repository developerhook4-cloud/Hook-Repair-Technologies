(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

  // ── Modales ─────────────────────────────────────────────────────────

  const openModals = [];
  const background = new Set();
  const focusSelector = 'a[href], button, input:not([type=hidden]), select, textarea, [tabindex]';
  let lastTrigger;
  const topModal = () => openModals.at(-1);
  const focusable = (modal) => Array.from(modal.el.querySelectorAll(focusSelector))
    .filter((el) => el.tabIndex >= 0 && !el.matches(':disabled') && el.getClientRects().length);
  document.addEventListener('click', (e) => {
    lastTrigger = e.target.closest('button, a[href]');
  }, true);

  function syncModalBackground() {
    const top = topModal();
    for (const el of background) el.inert = false;
    background.clear();
    if (!top) return;
    for (const el of document.body.children) {
      if (el === top.el || el.inert || el.matches('script, style, #hook-toast')) continue;
      el.inert = true;
      background.add(el);
    }
  }

  function focusModal(modal) {
    const controls = focusable(modal);
    const preferred = controls.find((el) => el.matches('[data-initial-focus]')) ||
      controls.find((el) => el.matches('input:not([readonly]):not([type=checkbox]):not([type=radio]), textarea:not([readonly])'));
    const target = modal.autofocus ? preferred || controls[0] : modal.heading;
    (target || modal.el).focus({ preventScroll: true });
  }

  /**
   * Abre un modal. `content` es el HTML de la tarjeta interior.
   * opts.layer: 'top' para un modal encima de otro (alta rápida, recibir mercancía);
   * opts.overlay: clase extra para el fondo; opts.onClose se llama al cerrar.
   * Devuelve { el, card, close }.
   */
  ui.modal = function (content, opts = {}) {
    const focused = document.activeElement;
    const opener = opts.returnFocus || (focused === document.body ? lastTrigger : focused);
    const overlay = ui.el(
      `<div class="modal-overlay${opts.layer === 'top' ? ' modal-overlay--top' : ''}${opts.overlay ? ' ' + opts.overlay : ''}" role="dialog" aria-modal="true" tabindex="-1"></div>`
    );
    overlay.innerHTML = content;
    const heading = overlay.querySelector('h1, h2, h3, h4, h5, h6');
    if (heading) {
      heading.id ||= ui.id('dialog-title');
      heading.tabIndex = -1;
      overlay.setAttribute('aria-labelledby', heading.id);
    } else {
      overlay.setAttribute('aria-label', opts.label || 'Diálogo');
    }
    document.body.appendChild(overlay);
    document.body.classList.add('has-modal');

    const api = {
      el: overlay,
      card: overlay.firstElementChild,
      heading,
      autofocus: opts.autofocus !== false,
      close() {
        const i = openModals.indexOf(api);
        if (i < 0) return;
        const wasTop = api === topModal();
        openModals.splice(i, 1);
        overlay.remove();
        syncModalBackground();
        if (!openModals.length) document.body.classList.remove('has-modal');
        if (opts.onClose) opts.onClose();
        if (!wasTop) return;
        if (opener?.isConnected && !opener.matches(':disabled') && !opener.closest('[inert]')) {
          opener.focus({ preventScroll: true });
        } else if (topModal()) {
          focusModal(topModal());
        } else {
          document.querySelector('main[tabindex="-1"]')?.focus({ preventScroll: true });
        }
      },
    };
    openModals.push(api);
    syncModalBackground();
    overlay.addEventListener('click', (e) => {
      if (e.target.closest('[data-close]')) api.close();
    });
    queueMicrotask(() => {
      if (api === topModal() && !overlay.contains(document.activeElement)) focusModal(api);
    });
    return api;
  };

  document.addEventListener('keydown', (e) => {
    const modal = topModal();
    if (!modal || e.defaultPrevented) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      modal.close();
    } else if (e.key === 'Tab') {
      const controls = focusable(modal);
      const focused = document.activeElement;
      const direction = e.shiftKey ? Node.DOCUMENT_POSITION_PRECEDING : Node.DOCUMENT_POSITION_FOLLOWING;
      if (!modal.el.contains(focused) || !controls.some((el) => focused.compareDocumentPosition(el) & direction)) {
        e.preventDefault();
        (controls[e.shiftKey ? controls.length - 1 : 0] || modal.el).focus();
      }
    }
  });

  /** Encabezado estándar de los modales (título + botón de cerrar). */
  ui.modalHeader = (title, extra = '') => `
    <div class="modal-header">
      <div class="modal-header__title"><h2 class="heading-5">${esc(title)}</h2>${extra}</div>
      <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
    </div>`;

  /**
   * Modal de "Eliminar …" (triángulo rojo, Cancelar / Sí, eliminar).
   * onConfirm puede ser async; si falla, el modal se queda abierto.
   */
  ui.confirmDelete = function ({ title, message, name, detail, confirmText = 'Sí, eliminar', onConfirm, returnFocus }) {
    const m = ui.modal(`
      <div class="modal-card modal-card--confirm">
        <div class="confirm__icon">${ui.icon('triangle-exclamation')}</div>
        <h3 class="heading-5 confirm__title">${esc(title)}</h3>
        <p class="body-normal confirm__text">
          ${esc(message)} <strong>“${esc(name)}”</strong>?
          ${detail ? `<strong class="confirm__detail">${esc(detail)}</strong>` : ''}
        </p>
        <div class="confirm__actions">
          <button type="button" data-close class="btn btn--soft confirm__btn">Cancelar</button>
          <button type="button" data-confirm class="btn btn--primary confirm__btn">${esc(confirmText)}</button>
        </div>
    </div>`, { returnFocus });
    const btn = m.el.querySelector('[data-confirm]');
    btn.addEventListener('click', async () => {
      btn.disabled = true;
      try {
        await onConfirm();
        m.close();
      } catch (err) {
        btn.disabled = false;
        ui.error(err);
      }
    });
    return m;
  };

  /** Botón para quitar la verificación en dos pasos a quien perdió su teléfono. */
  ui.twoFactorResetBtn = () =>
    '<button type="button" data-reset-2fa class="btn btn--soft">Restablecer verificación en dos pasos</button>';

  /** Conecta ese botón (si está en `scope`) con DELETE {userPath}/2fa. */
  ui.bindTwoFactorReset = function (scope, { user, userPath, onDone }) {
    scope.querySelector('[data-reset-2fa]')?.addEventListener('click', () =>
      ui.confirmDelete({
        title: 'Restablecer verificación en dos pasos',
        message: '¿Quieres quitar la verificación en dos pasos de',
        name: user.name,
        detail: 'Se cerrarán sus sesiones. Hazlo solo si confirmaste que te lo pide esa persona.',
        confirmText: 'Sí, restablecer',
        onConfirm: async () => {
          await Hook.del(`${userPath}/2fa`);
          ui.toast('Verificación en dos pasos restablecida');
          onDone();
        },
      })
    );
  };

  /** Pone un botón en "cargando" mientras corre fn (evita dobles envíos). */
  ui.busy = async function (button, fn) {
    if (button.dataset.busy) return;
    button.dataset.busy = '1';
    const wasDisabled = button.disabled;
    button.disabled = true;
    try {
      return await fn();
    } finally {
      delete button.dataset.busy;
      button.disabled = wasDisabled;
    }
  };

  // ── Alta rápida desde otro formulario ───────────────────────────────

  /**
   * Botón "+ Nueva" para la etiqueta de un campo: crea el registro sin salir
   * del formulario actual (categoría, marca, modelo, proveedor…).
   */
  ui.quickAddBtn = (key, text = 'Nueva') =>
    `<button type="button" data-quick-add="${key}" class="label-small quick-add">${ui.icon('plus')} ${esc(text)}</button>`;

  /**
   * Modal pequeño encima del actual para dar de alta un registro.
   *  title, createLabel, fields: [{ name, label, type, placeholder, required, phone }]
   *  note: texto opcional arriba de los campos
   *  validate(values) → '' o mensaje de error
   *  save(values) → Promise con el registro creado ({ id, name, ... })
   *  onCreated(record)
   */
  ui.quickAdd = function ({ title, createLabel, fields, note = '', validate, save, onCreated }) {
    const m = ui.modal(
      `<div class="modal-card modal-card--sm">
        <div class="modal-body">
          ${ui.modalHeader(title)}
          ${note ? `<p class="body-normal modal-note">${esc(note)}</p>` : ''}
          <div class="form-stack" data-form>
            ${fields
              .map((f) =>
                ui.field({ label: f.label, name: f.name, type: f.type || 'text', placeholder: f.placeholder || '', required: f.required, phone: f.phone, extra: 'autocomplete="off"' })
              )
              .join('')}
            <small data-error class="label-small field__error" hidden></small>
          </div>
        </div>
        <div class="modal-footer">
          <button type="button" data-close class="btn btn--muted">Cancelar</button>
          <button type="button" data-save disabled class="btn btn--primary">${esc(createLabel)}</button>
        </div>
      </div>`,
      { layer: 'top' }
    );
    const form = m.el.querySelector('[data-form]');
    const btn = m.el.querySelector('[data-save]');
    const errEl = m.el.querySelector('[data-error]');
    ui.phoneInputs(form);
    const values = () => {
      const v = ui.formValues(form);
      Object.keys(v).forEach((k) => (v[k] = String(v[k]).trim()));
      return v;
    };
    const check = () => {
      const v = values();
      const missing = fields.some((f) => f.required && !v[f.name]);
      const msg = missing ? '' : validate ? validate(v) : '';
      errEl.hidden = !msg;
      errEl.textContent = msg || '';
      btn.disabled = missing || !!msg;
    };
    form.addEventListener('input', check);
    form.addEventListener('keydown', (e) => e.key === 'Enter' && !btn.disabled && btn.click());
    check();
    btn.addEventListener('click', () =>
      ui.busy(btn, async () => {
        try {
          const rec = await save(values());
          m.close();
          ui.toast('Registro creado');
          if (onCreated) onCreated(rec);
        } catch (err) {
          ui.error(err, 'No se pudo crear el registro.');
        }
      })
    );
    return m;
  };
})();
