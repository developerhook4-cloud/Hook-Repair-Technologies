/* Segundo paso del login: escribir el código o, la primera vez, configurar la app.
   login.js llama a Hook.loginTwoFactor(paso) con "twoFactor" de la respuesta. */
(function () {
  'use strict';
  const Hook = window.Hook;

  const title = document.querySelector('.login-title');
  const subtitle = document.querySelector('.login-sub');
  const passwordForm = document.getElementById('loginForm');
  const codeForm = document.getElementById('codeForm');
  const codeInput = document.getElementById('code');
  const codeLabel = document.getElementById('codeLabel');
  const codeSubmit = document.getElementById('codeSubmit');
  const codeError = document.getElementById('codeError');
  const setupBox = document.getElementById('twoFactorSetup');
  const useBackup = document.getElementById('useBackupCode');
  const codesPanel = document.getElementById('backupCodes');
  const codesSaved = document.getElementById('codesSaved');
  const codesContinue = document.getElementById('codesContinue');

  const CODE_HELP = 'Escribe el código que muestra tu app';

  let step = 'code';
  let backup = false;

  const goToDashboard = () => (window.location.href = '/dashboard');
  const showError = (msg) => {
    codeError.textContent = msg;
    codeError.classList.toggle('show', !!msg);
  };
  const setTitle = (heading, text) => {
    title.textContent = heading;
    subtitle.textContent = text;
  };

  // El teclado numérico del celular no tiene letras y los códigos de respaldo sí.
  function setBackup(value) {
    backup = value;
    codeLabel.textContent = backup ? 'Código de respaldo' : 'Código de 6 dígitos';
    codeInput.inputMode = backup ? 'text' : 'numeric';
    useBackup.textContent = backup ? 'Usar el código de mi app' : 'Usar un código de respaldo';
    codeInput.value = '';
    showError('');
  }

  Hook.loginTwoFactor = async function (nextStep) {
    const setup = nextStep === 'setup' ? await Hook.post('/api/auth/2fa/setup') : null;
    step = nextStep;
    if (setup) {
      Hook.twoFactor.showSetup(setupBox, setup);
      setTitle('Protege tu cuenta', 'Tu cuenta necesita verificación en dos pasos');
    } else {
      setTitle('Verificación en dos pasos', CODE_HELP);
    }
    setBackup(false);
    useBackup.hidden = !!setup;
    passwordForm.hidden = true;
    codeForm.hidden = false;
    codeInput.focus();
  };

  function showBackupCodes(codes) {
    setTitle('Guarda tus códigos', 'La verificación en dos pasos quedó activada');
    Hook.twoFactor.showBackupCodes(document.getElementById('backupCodesList'), codes);
    codeForm.hidden = true;
    codesPanel.hidden = false;
    title.tabIndex = -1;
    title.focus();
  }

  codeInput.addEventListener('input', () => showError(''));
  useBackup.addEventListener('click', () => {
    setBackup(!backup);
    subtitle.textContent = backup ? 'Escribe uno de los códigos que guardaste' : CODE_HELP;
    codeInput.focus();
  });
  document.getElementById('codeBack').addEventListener('click', () => window.location.reload());

  codeForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    const code = codeInput.value.trim();
    if (!code) return showError('Escribe el código.');
    codeSubmit.disabled = true;
    try {
      if (step === 'setup') {
        const { backupCodes } = await Hook.post('/api/auth/2fa/confirm', { code });
        showBackupCodes(backupCodes);
      } else {
        await Hook.post('/api/auth/2fa/verify', { code });
        goToDashboard();
      }
    } catch (err) {
      showError(err.message);
      codeInput.select();
      codeSubmit.disabled = false;
    }
  });

  codesSaved.addEventListener('change', () => (codesContinue.disabled = !codesSaved.checked));
  codesContinue.addEventListener('click', goToDashboard);
})();
