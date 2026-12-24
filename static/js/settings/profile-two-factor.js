/* Configuración → Perfil → Verificación en dos pasos. */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;

  const { twoFactor: enabled, twoFactorRequired: required } = Hook.user;
  const status = document.getElementById('twoFactorStatus');
  const actions = document.getElementById('twoFactorActions');

  const codeField = (label, hint = '') =>
    ui.field({ label, name: 'code', hint, extra: 'autocomplete="one-time-code" spellcheck="false" maxlength="40"' });

  /** Modal con un formulario; `onSubmit(valores)` lo cierra si no falla. */
  function formModal({ title, body, submitLabel, onSubmit }) {
    const m = ui.modal(`
      <form class="modal-card modal-card--sm" novalidate>
        <div class="modal-body">
          ${ui.modalHeader(title)}
          <div class="form-stack form-stack--roomy">${body}</div>
        </div>
        <div class="modal-footer modal-footer--soft">
          <button type="button" data-close class="btn btn--muted">Cancelar</button>
          <button type="submit" class="btn btn--primary">${submitLabel}</button>
        </div>
      </form>`);
    const form = m.el.querySelector('form');
    form.addEventListener('submit', (e) => {
      e.preventDefault();
      ui.busy(form.querySelector('[type=submit]'), async () => {
        try {
          const result = await onSubmit(ui.formValues(form));
          m.close();
          return result;
        } catch (err) {
          ui.error(err);
        }
      }).then((next) => next?.());
    });
    return m;
  }

  /** Pide la contraseña (y el código, si ya la usa) y manda la petición a `path`. */
  function confirmIdentity({ title, submitLabel, path, then }) {
    formModal({
      title,
      submitLabel,
      body:
        ui.field({ label: 'Contraseña actual', name: 'password', type: 'password', extra: 'autocomplete="current-password"' }) +
        (enabled ? codeField('Código de verificación', 'El de tu app o uno de respaldo.') : ''),
      onSubmit: async (values) => {
        const result = await Hook.post(path, values);
        return () => then(result);
      },
    });
  }

  function showBackupCodes({ backupCodes }) {
    const m = ui.modal(
      `<div class="modal-card modal-card--sm">
        <div class="modal-body">${ui.modalHeader('Guarda tus códigos de respaldo')}<div data-codes></div></div>
        <div class="modal-footer modal-footer--soft"><button type="button" data-close class="btn btn--primary">Ya los guardé</button></div>
      </div>`,
      // La página se recarga para mostrar el estado nuevo.
      { onClose: () => window.location.reload() }
    );
    Hook.twoFactor.showBackupCodes(m.el.querySelector('[data-codes]'), backupCodes);
  }

  function showSetup(setup) {
    const m = formModal({
      title: 'Configura tu app de códigos',
      submitLabel: 'Activar',
      body: `<div data-setup></div>${codeField('Código de 6 dígitos que muestra la app')}`,
      onSubmit: async ({ code }) => {
        const result = await Hook.post('/api/auth/2fa/confirm', { code });
        return () => showBackupCodes(result);
      },
    });
    Hook.twoFactor.showSetup(m.el.querySelector('[data-setup]'), setup);
  }

  const setup = () =>
    confirmIdentity({
      title: enabled ? 'Cambiar de teléfono' : 'Activar verificación en dos pasos',
      submitLabel: 'Continuar',
      path: '/api/auth/2fa/setup',
      then: showSetup,
    });
  const newCodes = () =>
    confirmIdentity({
      title: 'Generar códigos de respaldo',
      submitLabel: 'Generar',
      path: '/api/users/me/2fa/backup-codes',
      then: showBackupCodes,
    });
  const disable = () =>
    confirmIdentity({
      title: 'Desactivar verificación en dos pasos',
      submitLabel: 'Desactivar',
      path: '/api/users/me/2fa/disable',
      then: () => window.location.reload(),
    });

  function addAction(label, onClick, variant = 'btn--soft') {
    const button = ui.el(`<button type="button" class="btn ${variant}">${ui.esc(label)}</button>`);
    button.addEventListener('click', onClick);
    actions.append(button);
  }

  if (!enabled) {
    status.textContent = 'Desactivada. Al entrar te pediríamos, además de la contraseña, un código de tu teléfono.';
    addAction('Activar', setup, 'btn--primary');
    return;
  }
  status.textContent = required ? 'Activada. Es obligatoria para tu cuenta.' : 'Activada.';
  addAction('Cambiar de teléfono', setup);
  addAction('Generar códigos de respaldo', newCodes);
  if (!required) addAction('Desactivar', disable);
})();
