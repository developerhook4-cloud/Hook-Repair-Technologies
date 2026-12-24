(function () {
  'use strict';
  const { ui } = window.Hook;
  const esc = ui.esc;

  // ── Formularios ─────────────────────────────────────────────────────

  /** Lee los campos [name] de un contenedor como objeto. */
  ui.formValues = function (scope) {
    const out = {};
    scope.querySelectorAll('[name]').forEach((f) => {
      if (f.type === 'checkbox') out[f.name] = f.checked;
      else out[f.name] = f.value;
    });
    return out;
  };

  /** Campo de texto con etiqueta (estilo de los modales). */
  /** span: true → ocupa las dos columnas de .form-grid. */
  ui.field = function ({ label, name, value = '', type = 'text', placeholder = '', required = false, readonly = false, span = false, prefix = '', phone = false, hint = '', extra = '' }) {
    const id = ui.id('field');
    const description = `${id}-error${hint ? ` ${id}-hint` : ''}`;
    const input = `<input id="${id}" type="${type}" name="${name}" value="${esc(value)}" placeholder="${esc(placeholder)}" ${readonly ? 'readonly' : ''} ${phone ? 'data-phone' : ''} ${extra}
        aria-describedby="${description}"${required ? ' aria-required="true"' : ''}
        class="input${prefix ? ' input--prefixed' : ''}" ${type === 'number' ? 'step="any"' : ''}/>`;
    return `
      <div class="field${span ? ' field--span' : ''}">
        <label for="${id}" class="label-normal field__label">${esc(label)}${required ? ' <span class="req" aria-hidden="true">*</span>' : ''}</label>
        ${prefix ? `<div class="field__prefix-wrap"><span class="body-normal field__prefix">${esc(prefix)}</span>${input}</div>` : input}
        <small id="${id}-error" data-error-for="${name}" class="label-small field__error" hidden></small>${hint ? `<span id="${id}-hint" class="label-small field__hint">${esc(hint)}</span>` : ''}
      </div>`;
  };

  /** Etiqueta de un selector. ui.dropdown crea el botón indicado por for. */
  ui.ddLabel = (label, id, { required = false, className = 'label-normal field__label' } = {}) =>
    `<label for="${esc(id)}-trigger" class="${className}">${esc(label)}${required ? ' <span class="req" aria-hidden="true">*</span>' : ''}</label>`;

  /** Contenedor con etiqueta para un dropdown. */
  ui.ddField = ({ label, id, required = false, span = false, extra = '' }) => `
    <div class="field${span ? ' field--span' : ''}">
      <div class="field__label-row">${ui.ddLabel(label, id, { required })}${extra}</div>
      <div id="${id}"></div>
    </div>`;

  /** Botón de ojito para mostrar/ocultar contraseñas. */
  ui.passwordToggles = function (scope = document) {
    scope.querySelectorAll('[data-toggle-password]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const input = btn.parentElement.querySelector('input');
        const show = input.type === 'password';
        input.type = show ? 'text' : 'password';
        btn.setAttribute('aria-label', show ? 'Ocultar contraseña' : 'Mostrar contraseña');
        btn.innerHTML = ui.icon(show ? 'eye' : 'eye-slash');
      });
    });
  };

  /**
   * Validación de formularios (errores bajo cada campo cuando
   * ya se tocó). rules: { campo: [[fn(valor, valores) → bool, 'mensaje'], ...] }
   * onChange(valid) se llama cada vez que cambia algo (p. ej. para el botón).
   */
  ui.validator = function (form, rules, onChange) {
    const touched = {};
    const api = {
      values: () => ui.formValues(form),
      touch(name) {
        touched[name] = true;
      },
      errors() {
        const vals = api.values();
        const errs = {};
        Object.keys(rules).forEach((k) => {
          for (const [fn, msg] of rules[k]) {
            if (!fn((vals[k] || '').trim ? (vals[k] || '').trim() : vals[k], vals)) {
              errs[k] = msg;
              break;
            }
          }
        });
        return errs;
      },
      validate(showAll = false) {
        if (showAll) Object.keys(rules).forEach((k) => (touched[k] = true));
        const errs = api.errors();
        Object.keys(rules).forEach((k) => {
          const el = form.querySelector(`[data-error-for="${k}"]`);
          if (!el) return;
          const show = touched[k] && errs[k];
          el.hidden = !show;
          el.textContent = show ? errs[k] : '';
          const field = form.querySelector(`[name="${k}"]`);
          if (show) field?.setAttribute('aria-invalid', 'true');
          else field?.removeAttribute('aria-invalid');
        });
        const valid = Object.keys(errs).length === 0;
        if (onChange) onChange(valid);
        return valid;
      },
      touch(name) {
        touched[name] = true;
        api.validate();
      },
      reset() {
        Object.keys(touched).forEach((k) => delete touched[k]);
        api.validate();
      },
    };
    form.addEventListener('input', () => api.validate());
    form.addEventListener('focusout', (e) => {
      if (e.target.name && rules[e.target.name]) {
        api.touch(e.target.name);
      }
    });
    return api;
  };

  /** URL http(s) con host (vacía vale: el campo es opcional). */
  ui.isHttpUrl = (v) => {
    const t = String(v || '').trim();
    if (!t) return true;
    try {
      const u = new URL(t);
      return (u.protocol === 'http:' || u.protocol === 'https:') && !!u.hostname;
    } catch (e) {
      return false;
    }
  };

  /** Contraseña segura: 8+ caracteres, con al menos una letra y un número. */
  ui.passwordError = (v) => {
    const t = String(v || '');
    if (t.length < 8) return 'La contraseña debe tener al menos 8 caracteres.';
    if (!/[A-Za-zÁÉÍÓÚáéíóúÑñÜü]/.test(t) || !/[0-9]/.test(t)) return 'La contraseña debe tener al menos una letra y un número.';
    return '';
  };
  ui.PASSWORD_HINT = 'Mínimo 8 caracteres, con al menos una letra y un número.';

  /** RFC con formato del SAT: 12 (persona moral) o 13 (persona física) caracteres. */
  ui.isRFC = (v) => /^[A-ZÑ&]{3,4}[0-9]{6}[A-Z0-9]{3}$/.test(String(v || '').trim().toUpperCase());

  ui.rules = {
    required: [(v) => !!v, 'Este campo es obligatorio.'],
    organizationName: [(v) => !v || /^[\p{L}\p{M}\p{N}\s.,&/'’()-]+$/u.test(v),'Usa letras, números, espacios o signos comunes: . , & / \' ( ) -',],
    personName: [(v) => !v || /^[\p{L}\p{M}\s.'’-]+$/u.test(v),'Usa solo letras, espacios, puntos, apóstrofes o guiones.',],
    email: [(v) => !v || /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(v), 'El formato debe ser válido.'],
    pattern: (re) => [(v) => !v || re.test(v), 'El formato ingresado no es válido.'],
    url: [(v) => ui.isHttpUrl(v), 'Debe ser una URL http o https válida (ej. https://ejemplo.com).'],
    phone: [(v) => ui.isPhone(v), 'Debe tener exactamente 10 dígitos.'],
    password: [(v) => !v || !ui.passwordError(v), 'Mínimo 8 caracteres, con al menos una letra y un número.'],
  };
})();
