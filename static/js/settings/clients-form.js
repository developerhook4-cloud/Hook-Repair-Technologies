(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;
  const MAX_CLIENT_NAME = 150;

  Hook.clientForm = function (endpoint, load) {
    const CUSTOMER_TYPES = [
      { value: '0', label: 'Cliente' },
      { value: '1', label: 'Distribuidor' },
    ];
    // Los 32 estados con el nombre oficial del catálogo SEPOMEX (así el autollenado por código postal los selecciona).
    const STATES = [
      'Aguascalientes', 'Baja California', 'Baja California Sur', 'Campeche', 'Chiapas', 'Chihuahua',
      'Ciudad de México', 'Coahuila de Zaragoza', 'Colima', 'Durango', 'Guanajuato', 'Guerrero', 'Hidalgo',
      'Jalisco', 'México', 'Michoacán de Ocampo', 'Morelos', 'Nayarit', 'Nuevo León', 'Oaxaca', 'Puebla',
      'Querétaro', 'Quintana Roo', 'San Luis Potosí', 'Sinaloa', 'Sonora', 'Tabasco', 'Tamaulipas', 'Tlaxcala',
      'Veracruz de Ignacio de la Llave', 'Yucatán', 'Zacatecas',
    ];
    // Catálogos del SAT (CFDI 4.0)
    const TAX_REGIMES = [
      '601 - General de Ley Personas Morales',
      '603 - Personas Morales con Fines no Lucrativos',
      '605 - Sueldos y Salarios e Ingresos Asimilados a Salarios',
      '606 - Arrendamiento',
      '608 - Demás ingresos',
      '612 - Personas Físicas con Actividades Empresariales y Profesionales',
      '616 - Sin obligaciones fiscales',
      '621 - Incorporación Fiscal',
      '625 - Actividades Empresariales con ingresos a través de Plataformas Tecnológicas',
      '626 - Régimen Simplificado de Confianza (RESICO)',
    ];
    const EXPENSE_TYPES = [
      'G01 - Adquisición de mercancías',
      'G02 - Devoluciones, descuentos o bonificaciones',
      'G03 - Gastos en general',
      'I04 - Equipo de cómputo y accesorios',
      'I08 - Otra maquinaria y equipo',
      'S01 - Sin efectos fiscales',
      'CP01 - Pagos',
    ];
    const toItems = (arr, current) => (current && !arr.includes(current) ? [current, ...arr] : arr).map((v) => ({ value: v, label: v }));

    const input = (label, name, value, placeholder, { required = false, small = false, type = 'text', phone = false, maxLength } = {}) => {
      const id = ui.id('client-field');
      return `
      <div class="field">
        <label for="${id}" class="${small ? 'label-small field__label--small' : 'label-normal field__label'}">${esc(label)}${required ? ' <span class="req" aria-hidden="true">*</span>' : ''}</label>
        <input id="${id}" type="${type}" name="${name}" value="${esc(value || '')}" placeholder="${esc(placeholder)}" ${phone ? 'data-phone' : ''}
               aria-describedby="${id}-error"${required ? ' aria-required="true"' : ''}${maxLength ? ` maxlength="${maxLength}"` : ''}
               class="input" />
        <small id="${id}-error" data-error-for="${name}" class="label-small field__error" hidden></small>
      </div>`;
    };

    const dd = (label, id, small = false) => `
      <div class="field">
        ${ui.ddLabel(label, id, { className: small ? 'label-small field__label--small' : 'label-normal field__label' })}
        <div id="${id}"></div>
      </div>`;

    function openModal(client) {
      const editing = !!client;
      const phonesId = ui.id('client-phones');
      const rfcId = ui.id('client-rfc');
      const c = client || {};
      const addr = c.address || { country: 'México' };
      const cur = {
        type: editing ? c.customerType : 0,
        taxRegime: c.taxRegime || null,
        expenseType: c.expenseType || null,
        state: addr.state || null,
        active: editing ? c.active : true,
      };

      const m = ui.modal(`
        <div data-card class="modal-card modal-card--tall modal-card--clip client-modal">
          <div class="modal-top">
            <h2 class="heading-5">${editing ? 'Editar cliente' : 'Agregar nuevo cliente'}</h2>
            <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
          </div>
          <div class="modal-scroll" data-form>
            <div class="client-modal__cols">
              <div class="form-stack form-stack--roomy client-modal__col">
                ${input('Nombre', 'name', c.name, 'Introduzca el nombre del cliente', { required: true, maxLength: MAX_CLIENT_NAME })}
                <div class="field">
                  <span id="${phonesId}" class="label-normal field__label">Teléfonos <span class="req" aria-hidden="true">*</span></span>
                  <div data-phones role="group" aria-labelledby="${phonesId}"></div>
                </div>
                <div class="field">
                  ${ui.ddLabel('Tipo de cliente', 'ddType', { required: true })}
                  <div id="ddType"></div>
                </div>
                <div class="client-modal__invoice">
                  <label class="label-normal check">
                    <input type="checkbox" name="requiresInvoice" ${c.rfc || c.taxRegime ? 'checked' : ''} class="checkbox" />
                    Requiere facturar
                  </label>
                  <div data-invoice class="form-stack" ${c.rfc || c.taxRegime ? '' : 'hidden'}>
                    <div class="field">
                      <label for="${rfcId}" class="label-normal field__label">RFC <span class="req" aria-hidden="true">*</span></label>
                      <input id="${rfcId}" type="text" name="rfc" maxlength="13" aria-required="true" aria-describedby="${rfcId}-hint ${rfcId}-error"
                             value="${esc(c.rfc || '')}" placeholder="Ej. XAXX010101000" class="input input--upper" />
                      <small id="${rfcId}-error" data-error-for="rfc" class="label-small field__error" hidden></small>
                      <span id="${rfcId}-hint" class="label-small field__hint">12 caracteres (persona moral) o 13 (persona física).</span>
                    </div>
                    ${dd('Régimen fiscal *', 'ddTax')}
                    ${dd('Uso de CFDI (tipo de gasto) *', 'ddExpense')}
                    <small data-invoice-error class="label-small field__error" hidden></small>
                  </div>
                </div>
                ${editing ? dd('Estado', 'ddStatus') : ''}
              </div>

              <div data-distributor class="client-modal__col client-modal__distributor" hidden>
                <div class="form-stack">
                  <h3 class="label-normal section-label">Datos de distribuidor</h3>
                  <div class="form-grid">
                    ${input('Nombre comercial', 'legalName', c.legalName, 'Introduzca el nombre del local', { small: true })}
                    ${input('Nombre del titular', 'titularName', c.titularName, 'Introduzca el nombre del titular', { small: true })}
                    ${input('Email', 'email', c.email, 'cliente@email.com', { small: true, type: 'email' })}
                  </div>
                </div>
                <div class="form-stack">
                  <h3 class="label-normal section-label">Dirección</h3>
                  <div class="form-grid">
                    ${input('Dirección', 'address', addr.address, 'Av Nombre 100', { small: true })}
                    ${input('Código Postal', 'postCode', addr.postCode, '12345', { small: true })}
                    ${input('Colonia', 'neighborhood', addr.neighborhood, 'Nombre de la colonia', { small: true })}
                    ${input('Ciudad', 'city', addr.city, 'Elegir ciudad', { small: true })}
                    ${dd('Estado', 'ddState', true)}
                    ${input('País', 'country', addr.country, 'México', { small: true })}
                  </div>
                </div>
              </div>
            </div>
          </div>
          <div data-footer class="client-modal__footer">
            <button type="button" data-close class="btn btn--soft btn--round client-modal__btn">Cancelar</button>
            <button type="button" data-save class="btn btn--primary btn--round client-modal__btn">${editing ? 'Guardar cambios' : 'Crear cliente'}</button>
          </div>
        </div>`);

      const card = m.el.querySelector('[data-card]');
      const form = m.el.querySelector('[data-form]');
      const save = m.el.querySelector('[data-save]');
      const distributor = m.el.querySelector('[data-distributor]');
      const invoiceBox = m.el.querySelector('[data-invoice]');

      const applyType = () => {
        const isDist = cur.type === 1;
        distributor.hidden = !isDist;
        card.classList.toggle('is-distributor', isDist);
      };

      ui.dropdown(m.el.querySelector('#ddType'), {
        items: CUSTOMER_TYPES,
        value: String(cur.type),
        placeholder: 'Seleccionar tipo de cliente',
        up: true,
        onChange: (v) => {
          cur.type = Number(v || 0);
          applyType();
        },
      });
      ui.dropdown(m.el.querySelector('#ddTax'), { items: toItems(TAX_REGIMES, cur.taxRegime), value: cur.taxRegime, placeholder: 'Seleccionar régimen fiscal', up: true, onChange: (v) => ((cur.taxRegime = v), validate()) });
      ui.dropdown(m.el.querySelector('#ddExpense'), { items: toItems(EXPENSE_TYPES, cur.expenseType), value: cur.expenseType, placeholder: 'Seleccionar uso de CFDI', up: true, onChange: (v) => ((cur.expenseType = v), validate()) });
      const ddState = ui.dropdown(m.el.querySelector('#ddState'), { items: toItems(STATES), value: cur.state, placeholder: 'Elegir estado', up: true, onChange: (v) => (cur.state = v) });
      if (editing) {
        ui.dropdown(m.el.querySelector('#ddStatus'), {
          items: [
            { value: 'true', label: 'Activo' },
            { value: 'false', label: 'Inactivo' },
          ],
          value: String(cur.active),
          up: true,
          onChange: (v) => (cur.active = v === 'true'),
        });
      }
      applyType();
      ui.phoneInputs(form);
      const phoneList = ui.phoneList(m.el.querySelector('[data-phones]'), ui.phonesOf(c), { required: true });
      // Código postal → estado, ciudad, país y colonias (KAN-102). El estado es un dropdown.
      ui.addressAutofill(form, {
        setState: (estado) => {
          cur.state = estado;
          ddState.setItems(toItems(STATES, estado));
          ddState.setValue(estado);
        },
      });

      // Si "Requiere facturar" está marcado, RFC, régimen y uso de CFDI son obligatorios.
      const invoiceError = m.el.querySelector('[data-invoice-error]');
      const nameInput = form.querySelector('[name=name]');
      let nameOverflow = false;
      const v = ui.validator(
        form,
        {
          name: [
            [() => !nameOverflow && nameInput.value.length <= MAX_CLIENT_NAME, `El nombre no puede pasar de ${MAX_CLIENT_NAME} caracteres.`],
            ui.rules.required,
          ],
          email: [ui.rules.email],
          rfc: [
            [(x, all) => !all.requiresInvoice || !!x, 'El RFC es obligatorio para facturar.'],
            [(x, all) => !all.requiresInvoice || ui.isRFC(x), 'RFC no válido: 12 o 13 caracteres con el formato del SAT.'],
          ],
        },
        null
      );
      function validate() {
        const ok = v.validate();
        const invoice = form.querySelector('[name=requiresInvoice]').checked;
        const missing = invoice && (!cur.taxRegime || !cur.expenseType);
        invoiceError.hidden = !missing;
        invoiceError.textContent = missing ? 'Selecciona el régimen fiscal y el uso de CFDI.' : '';
        const valid = ok && !missing && !phoneList.error();
        save.disabled = !valid;
        return valid;
      }
      // maxlength puede descartar la entrada sin disparar input. Avisamos antes de que eso ocurra.
      function checkNameInsertion(event, text) {
        if (!text || event.isComposing) return;
        const { value, selectionStart, selectionEnd } = nameInput;
        const length = value.length - (selectionEnd - selectionStart) + text.replace(/[\r\n]/g, '').length;
        if (length <= MAX_CLIENT_NAME) return;
        event.preventDefault();
        nameOverflow = true;
        v.touch('name');
        validate();
      }
      nameInput.addEventListener('beforeinput', (event) => {
        if (event.inputType?.startsWith('insert')) checkNameInsertion(event, event.data ?? event.dataTransfer?.getData('text/plain'));
      });
      nameInput.addEventListener('paste', (event) => {
        checkNameInsertion(event, event.clipboardData?.getData('text/plain'));
      });
      nameInput.addEventListener('input', () => {
        nameOverflow = false;
        if (nameInput.value.length > MAX_CLIENT_NAME) v.touch('name');
      });
      if (nameInput.value.length > MAX_CLIENT_NAME) v.touch('name');
      form.addEventListener('input', validate);
      form.addEventListener('focusout', () => setTimeout(validate));
      m.el.querySelector('[name=requiresInvoice]').addEventListener('change', (e) => {
        invoiceBox.hidden = !e.target.checked;
        validate();
      });
      validate();

      save.addEventListener('click', () => {
        if (!validate()) return;
        ui.busy(save, async () => {
          const f = ui.formValues(form);
          const invoice = f.requiresInvoice;
          const payload = {
            name: f.name.trim(),
            customerType: cur.type,
            phones: phoneList.get(),
            legalName: f.legalName.trim() || null,
            email: f.email.trim() || null,
            address: {
              address: f.address.trim() || null,
              neighborhood: f.neighborhood.trim() || null,
              city: f.city.trim() || null,
              state: cur.state || null,
              postCode: f.postCode.trim() || null,
              country: f.country.trim() || null,
            },
            titularName: f.titularName.trim() || null,
            authorizedPeople: (client && client.authorizedPeople) || [],
            rfc: invoice ? f.rfc.trim().toUpperCase() || null : null,
            taxRegime: invoice ? cur.taxRegime : null,
            expenseType: invoice ? cur.expenseType : null,
          };
          try {
            if (editing) {
              await Hook.put(`${endpoint}/${client.id}`, payload);
              if (cur.active !== client.active) await Hook.patch(`${endpoint}/${client.id}/status`, { active: cur.active });
            } else {
              await Hook.post(endpoint, payload);
            }
            m.close();
            ui.toast('Cambios guardados');
            load();
          } catch (err) {
            ui.error(err, editing ? 'Error al actualizar cliente' : 'Error al crear cliente');
          }
        });
      });
    }

    return openModal;
  };
})();
