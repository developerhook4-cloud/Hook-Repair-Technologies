/* Verificación en dos pasos: lo que comparten el login y Configuración → Perfil.
   No usa Hook.ui porque el login no lo carga. */
(function () {
  'use strict';
  const Hook = window.Hook;

  const el = (tag, className, text = '') => {
    const node = document.createElement(tag);
    node.className = className;
    node.textContent = text;
    return node;
  };

  /** Separa en grupos de 4 para leer o escribir a mano. */
  const grouped = (secret) => secret.match(/.{1,4}/g).join(' ');

  /** Botón que confirma en su propio texto y luego vuelve al original. */
  function actionButton(label, doneLabel, failLabel, action) {
    const button = el('button', 'two-factor__btn', label);
    button.type = 'button';
    button.addEventListener('click', async () => {
      try {
        await action();
        button.textContent = doneLabel;
      } catch (_) {
        button.textContent = failLabel;
      }
      setTimeout(() => (button.textContent = label), 2500);
    });
    return button;
  }

  function download(codes) {
    const text = `Códigos de respaldo de Hook Repair\r\nCada uno sirve una sola vez.\r\n\r\n${codes.join('\r\n')}\r\n`;
    const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
    const link = document.createElement('a');
    link.href = url;
    link.download = 'hook-repair-codigos-de-respaldo.txt';
    link.click();
    URL.revokeObjectURL(url);
  }

  Hook.twoFactor = {
    /** Llena `container` con el QR y la clave de POST /api/auth/2fa/setup. */
    showSetup(container, { qr, secret }) {
      const image = el('img', 'two-factor__qr');
      image.src = qr;
      image.alt = 'Código QR para tu app de códigos';
      container.replaceChildren(
        el('p', 'two-factor__text', 'Escanea el código con una app como Google Authenticator, Microsoft Authenticator o 1Password.'),
        image,
        el('p', 'two-factor__text', '¿No puedes escanearlo? Escribe esta clave en la app:'),
        el('code', 'two-factor__secret', grouped(secret))
      );
    },

    /** Llena `container` con los códigos de respaldo; no se pueden volver a ver. */
    showBackupCodes(container, codes) {
      const list = el('ul', 'two-factor__codes');
      list.append(...codes.map((code) => el('li', '', code)));
      const actions = el('div', 'two-factor__actions');
      actions.append(
        actionButton('Copiar', 'Copiados', 'No se pudo copiar', () => navigator.clipboard.writeText(codes.join('\n'))),
        actionButton('Descargar', 'Descargados', 'No se pudo descargar', () => download(codes))
      );
      container.replaceChildren(
        el('p', 'two-factor__text', 'Si pierdes tu teléfono, entras con uno de estos códigos. Cada uno sirve una sola vez y no los volverás a ver aquí.'),
        list,
        actions
      );
    },
  };
})();
