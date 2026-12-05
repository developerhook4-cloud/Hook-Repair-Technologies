(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;
  const esc = ui.esc;

  Hook.purchaseOrderDialogs = function ({ endpoint, statusOf, statusPill, paymentLabel, load }) {
    const canEdit = Hook.can('Inventory.Update');

    const RECEIVABLE = ['pending', 'waiting', 'inprogress', 'receivedpartially'];
    const PAYMENT_ITEMS = [
      { value: 'Unpaid', label: 'Sin pagar' },
      { value: 'Paid', label: 'Pagado' },
    ];
    const NEW_STATUS_ITEMS = [
      { value: 'Pending', label: 'Pendiente' },
      { value: 'Waiting', label: 'En espera' },
      { value: 'InProgress', label: 'En progreso' },
    ];
    // Estados que se pueden elegir a mano en una orden existente
    const MANUAL_STATUS_ITEMS = NEW_STATUS_ITEMS.concat([{ value: 'Canceled', label: 'Cancelado' }]);

    // ── Crear orden ─────────────────────────────────────────────────────
    async function openCreate() {
      try {
        showCreate(await Hook.activeCatalog(Hook.org('suppliers')));
      } catch (err) {
        ui.error(err, 'No se pudieron cargar los proveedores.');
      }
    }

    function showCreate(suppliers) {
      const linePrefix = ui.id('order-line');
      const order = { supplierId: null, lines: [], status: 'Pending', paymentStatus: 'Unpaid' };
      const today = new Date().toLocaleDateString('en-CA');
      const m = ui.modal(`
        <div class="modal-card modal-card--full modal-card--clip">
          <div class="modal-top modal-top--bordered">
            <h2 class="heading-5">Crear orden de compra</h2>
            <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
          </div>
          <div class="modal-body">
            <div class="po-form">
              <div class="po-form__general">
                <h3 class="label-normal section-label">Datos Generales</h3>
                <div class="field">
                  <div class="field__label-row">
                    ${ui.ddLabel('Proveedor', 'ddSupplier', { required: true })}
                    ${Hook.can('Suppliers.Update') ? ui.quickAddBtn('supplier', 'Nuevo') : ''}
                  </div>
                  <div id="ddSupplier"></div>
                </div>
                <div class="form-grid form-grid--2-always">
                  ${ui.field({ label: 'Fecha', name: 'date', type: 'date', value: today, readonly: true })}
                  ${ui.field({ label: 'Usuario', name: 'user', value: (Hook.user && Hook.user.name) || '', readonly: true })}
                </div>
                <div class="form-grid form-grid--2-always">
                  ${ui.ddField({ label: 'Estado pago', id: 'ddPay' })}
                  ${ui.ddField({ label: 'Estado orden', id: 'ddStatus' })}
                </div>
                <p class="label-small field__hint">El costo de cada producto es su costo actual. "Recibido" se marca solo al recibir la mercancía.</p>
              </div>
              <div class="po-form__lines">
                <div class="po-form__lines-head">
                  <h3 class="label-normal section-label">Productos de la orden</h3>
                  <button type="button" data-add-line class="btn btn--outline po-form__add">${ui.icon('plus')} Añadir producto</button>
                </div>
                <div data-lines class="po-lines"></div>
                <div class="po-total">
                  <div class="po-total__box">
                    <span class="label-normal po-total__label">Gran Total:</span>
                    <span data-total class="heading-5">$0.00</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cancelar</button>
            <button type="button" data-save disabled class="btn btn--primary">Guardar orden</button>
          </div>
        </div>`);

      const linesEl = m.el.querySelector('[data-lines]');
      const totalEl = m.el.querySelector('[data-total]');
      const save = m.el.querySelector('[data-save]');

      const lineTotal = (l) => (l.product?.price || 0) * (l.quantity || 0);

      function sync() {
        const total = order.lines.reduce((a, l) => a + lineTotal(l), 0);
        totalEl.textContent = ui.money(total);
        const ids = order.lines.map((l) => l.productId);
        const dupes = ids.some((id, i) => id && ids.indexOf(id) !== i);
        save.disabled = !order.supplierId || !order.lines.length || order.lines.some((l) => !l.product || !(l.quantity >= 1)) || dupes;
      }

      function paintLines() {
        if (!order.lines.length) {
          linesEl.innerHTML = `
            <div class="po-lines__empty">
              <p class="body-normal">No hay productos en esta orden.</p>
              <button type="button" data-add-line class="btn btn--primary po-form__add">Agregar el primer producto</button>
            </div>`;
          sync();
          return;
        }
        linesEl.innerHTML = order.lines
          .map(
            (l, i) => `
            <div data-line="${i}" class="po-line">
              <button type="button" data-remove="${i}" aria-label="Quitar renglón ${i + 1}" title="Quitar" class="po-line__remove">${ui.icon('xmark')}</button>
              <div class="po-line__cell po-line__cell--product">
                ${ui.ddLabel('Producto', `${linePrefix}-${i}-product`, { className: 'label-small detail-label' })}
                <div id="${linePrefix}-${i}-product" data-dd-line="${i}"></div>
              </div>
              <div class="po-line__cell po-line__cell--qty">
                <label for="${linePrefix}-${i}-quantity" class="label-small detail-label">Cantidad</label>
                <input id="${linePrefix}-${i}-quantity" type="number" min="1" step="1" data-qty="${i}" value="${l.quantity}" class="input input--tight" />
              </div>
              <div class="po-line__cell po-line__cell--cost">
                <label for="${linePrefix}-${i}-cost" class="label-small detail-label">Costo Un. ($)</label>
                <input id="${linePrefix}-${i}-cost" type="text" readonly value="${ui.number2(l.product?.price || 0)}" class="input input--tight input--muted" />
              </div>
              <div class="po-line__cell po-line__cell--total">
                <label for="${linePrefix}-${i}-total" class="label-small detail-label">Total Línea</label>
                <input id="${linePrefix}-${i}-total" type="text" readonly data-line-total="${i}" value="${ui.money(lineTotal(l))}" class="input input--tight input--muted input--bold" />
              </div>
            </div>`
          )
          .join('');
        order.lines.forEach((l, i) => {
          ui.dropdown(linesEl.querySelector(`[data-dd-line="${i}"]`), {
            loadOptions: ui.productOptions,
            searchPlaceholder: 'Buscar por nombre, UPC o ID',
            selection: l.option,
            value: l.productId,
            placeholder: 'Selecciona un producto',
            onChange: async (id, option) => {
              l.option = option;
              l.productId = id;
              l.product = null;
              paintLines();
              const current = () => m.el.isConnected && order.lines.includes(l) && l.option === option;
              try {
                const product = await Hook.get(Hook.org('products/' + id));
                if (!current()) return;
                l.product = product;
              } catch (err) {
                if (!current()) return;
                l.option = null;
                l.productId = null;
                ui.error(err, 'No se pudo cargar el producto.');
              }
              paintLines();
            },
          });
        });
        sync();
      }

      function addLine() {
        order.lines.push({ productId: null, quantity: 1 });
        paintLines();
      }

      m.el.addEventListener('click', (e) => {
        if (e.target.closest('[data-add-line]')) addLine();
        const rm = e.target.closest('[data-remove]');
        if (rm) {
          order.lines.splice(Number(rm.dataset.remove), 1);
          paintLines();
        }
      });
      linesEl.addEventListener('input', (e) => {
        const i = e.target.dataset.qty;
        if (i === undefined) return;
        const l = order.lines[Number(i)];
        l.quantity = Math.max(0, parseInt(e.target.value, 10) || 0);
        linesEl.querySelector(`[data-line-total="${i}"]`).value = ui.money(lineTotal(l));
        sync();
      });

      const ddSupplier = ui.dropdown(m.el.querySelector('#ddSupplier'), {
        items: suppliers.map((s) => ({ value: s.id, label: s.name })),
        placeholder: suppliers.length ? 'Seleccionar proveedor' : 'No hay proveedores, crea uno',
        onChange: (v) => ((order.supplierId = v), sync()),
      });
      ui.dropdown(m.el.querySelector('#ddPay'), { items: PAYMENT_ITEMS, value: order.paymentStatus, onChange: (v) => (order.paymentStatus = v || 'Unpaid') });
      ui.dropdown(m.el.querySelector('#ddStatus'), { items: NEW_STATUS_ITEMS, value: order.status, onChange: (v) => (order.status = v || 'Pending') });
      m.el.addEventListener('click', (e) => {
        if (!e.target.closest('[data-quick-add="supplier"]')) return;
        ui.quickAdd({
          title: 'Nuevo proveedor',
          fields: [
            { name: 'name', label: 'Nombre', placeholder: 'Ej. Tech Source', required: true },
            { name: 'phone1', label: 'Teléfono', placeholder: '662 481 9204', required: true, phone: true },
            { name: 'email', label: 'Email', type: 'email', placeholder: 'ejemplo@proveedor.com', required: true },
          ],
          validate: (v) => (!ui.isPhone(v.phone1) ? 'El teléfono debe tener exactamente 10 dígitos.' : !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(v.email) ? 'El email no es válido.' : ''),
          save: async (v) => ({ id: (await Hook.post(Hook.org('suppliers'), v)).id, name: v.name, active: true }),
          onCreated: (rec) => {
            suppliers.push(rec);
            ddSupplier.setItems(suppliers.map((s) => ({ value: s.id, label: s.name })));
            ddSupplier.setPlaceholder('Seleccionar proveedor');
            ddSupplier.setValue(rec.id, false);
          },
        });
      });
      addLine();

      save.addEventListener('click', () =>
        ui.busy(save, async () => {
          try {
            await Hook.post(endpoint, {
              supplierId: order.supplierId,
              status: order.status,
              paymentStatus: order.paymentStatus,
              products: order.lines.map((l) => ({ productId: l.productId, quantity: l.quantity })),
            });
            m.close();
            ui.toast('Cambios guardados');
            load();
          } catch (err) {
            ui.error(err, 'Error al crear la orden de compra');
          }
        })
      );
    }

    // ── Detalle (formato de recibo) ─────────────────────────────────────
    function openDetails(order) {
      const status = ui.norm(order.status);
      const receivable = canEdit && RECEIVABLE.includes(status);
      const canEditStatus = canEdit && !['canceled', 'cancelled'].includes(status);
      const lines = order.lines || [];
      const m = ui.modal(
        `
        <div class="modal-card modal-card--xl modal-card--clip receipt">
          <button type="button" data-close class="modal-close receipt__close" aria-label="Cerrar">${ui.icon('xmark')}</button>
          <div class="receipt__body">
            <div class="receipt__head">
              <div class="receipt__title">
                <h2 class="heading-4">Detalles de la compra</h2>
                <span class="heading-5">#${esc(order.purchaseOrderNumber)}</span>
              </div>
              <div class="receipt__date">${esc(ui.date(order.createdAtUtc))}</div>
            </div>
            <div class="body-normal receipt__meta">
              <span>Proveedor: <strong>${esc(order.supplierName)}</strong></span>
              <span class="sep">|</span>
              <span>Pago: <strong>${esc(paymentLabel(order.paymentStatus))}</strong></span>
              <span class="sep">|</span>
              ${statusPill(order.status)}
            </div>
            ${
              canEditStatus
                ? `<div class="receipt__status">
                     ${ui.ddField({ label: 'Estado del pago', id: 'ddEditPay' })}
                     ${ui.ddField({ label: 'Estado de la orden', id: 'ddEditStatus' })}
                     <button type="button" data-save-status disabled class="btn btn--primary">Guardar estado</button>
                   </div>`
                : ''
            }
            <div class="receipt__table">
              <div class="label-normal receipt__row receipt__row--head">
                <div class="receipt__c1">Descripción</div><div class="receipt__c2">Cantidad</div><div class="receipt__c3">Precio</div><div class="receipt__c4">Importe</div>
              </div>
              <div class="receipt__lines">
                ${
                  lines.length
                    ? lines
                        .map(
                          (l) => `<div class="body-normal receipt__row">
                            <div class="receipt__c1" title="${esc(l.productName)}">${esc(l.productName)}</div>
                            <div class="receipt__c2">${esc(l.quantity)}</div>
                            <div class="receipt__c3">${ui.number2(l.unitCost)}</div>
                            <div class="receipt__c4">${ui.number2(l.lineTotal)}</div>
                          </div>`
                        )
                        .join('')
                    : '<div class="body-normal receipt__empty">No hay productos registrados</div>'
                }
              </div>
              <div class="receipt__total">
                <span class="label-large">Total a pagar:</span>
                <span class="receipt__total-amount">${ui.money(order.total)}</span>
              </div>
            </div>
            ${
              receivable
                ? `<div class="receipt__receive">
                     <p class="body-normal">¿Ya llegó la mercancía? Se suma al stock lo pendiente de cada producto.</p>
                     <button type="button" data-receive class="btn btn--success">${ui.icon('box-open')} Recibir mercancía</button>
                   </div>`
                : ''
            }
          </div>
        </div>`,
        { overlay: 'modal-overlay--receipt' }
      );
      const saveStatus = m.el.querySelector('[data-save-status]');
      if (saveStatus) {
        const edit = { status: order.status, paymentStatus: order.paymentStatus };
        const locked = ['received', 'receivedpartially', 'inrma'].includes(status);
        const syncStatus = () => (saveStatus.disabled = edit.status === order.status && edit.paymentStatus === order.paymentStatus);
        const ddEditPay = ui.dropdown(m.el.querySelector('#ddEditPay'), {
          items: PAYMENT_ITEMS, value: edit.paymentStatus, onChange: (v) => ((edit.paymentStatus = v), syncStatus()),
        });
        const ddEditStatus = ui.dropdown(m.el.querySelector('#ddEditStatus'), {
          items: locked ? [{ value: order.status, label: statusOf(order.status)[0] }] : MANUAL_STATUS_ITEMS,
          value: edit.status,
          onChange: (v) => {
            edit.status = v;
            const canceling = v === 'Canceled';
            if (canceling) {
              edit.paymentStatus = order.paymentStatus;
              ddEditPay.setValue(edit.paymentStatus);
            }
            ddEditPay.setDisabled(canceling);
            syncStatus();
          },
        });
        ddEditStatus.setDisabled(locked);
        saveStatus.addEventListener('click', () =>
          ui.busy(saveStatus, async () => {
            try {
              await Hook.patch(`${endpoint}/${order.id}`, edit);
              m.close();
              ui.toast('Cambios guardados');
              load();
            } catch (err) {
              ui.error(err, 'No se pudo cambiar el estado.');
            }
          })
        );
      }
      const receive = m.el.querySelector('[data-receive]');
      if (receive) {
        // Con productos serializados pendientes se piden los IMEI de cada pieza (KAN-137).
        const serialLines = lines.filter((l) => l.isSerialized && l.pendingQuantity > 0);
        if (serialLines.length) {
          receive.addEventListener('click', () => openReceiveSerials(order, serialLines, m));
        } else {
          receive.addEventListener('click', () =>
            ui.busy(receive, async () => {
              try {
                await Hook.post(Hook.org('goods-receipts'), { purchaseOrderId: order.id, lines: null, notes: null });
                m.close();
                ui.toast('Recepción registrada');
                load();
              } catch (err) {
                ui.error(err, 'No se pudo registrar la recepción.');
              }
            })
          );
        }
      }
    }

    // ── Recepción con IMEI: un campo por cada pieza pendiente de los serializados ──
    function openReceiveSerials(order, serialLines, detailModal) {
      const serialPrefix = ui.id('receipt-serial');
      const entered = {}; // lineId -> [imei, ...]
      serialLines.forEach((l) => (entered[l.id] = Array(l.pendingQuantity).fill('')));
      const m = ui.modal(`
        <div class="modal-card modal-card--lg modal-card--clip">
          <div class="modal-body">
            ${ui.modalHeader('Recibir mercancía: captura los IMEI')}
            <p class="body-normal">Cada pieza serializada necesita su IMEI / serie. Se recibe todo lo pendiente de la orden.</p>
            <div data-serial-lines class="modal-scroll modal-scroll--stack">
              ${serialLines
                .map(
                  (l) => `<div class="serial-box">
                    <p class="label-small serial-box__title">${esc(l.productName)}: ${l.pendingQuantity} IMEI / Series</p>
                    <div class="serial-box__grid serial-box__grid--inputs">
                      ${entered[l.id]
                        .map(
                          (_, i) => `<div class="serial-box__unit">
                            <label for="${serialPrefix}-${esc(l.id)}-${i}" class="label-small detail-label">Unidad ${i + 1}</label>
                            <input id="${serialPrefix}-${esc(l.id)}-${i}" type="text" data-line="${esc(l.id)}" data-i="${i}" maxlength="100" placeholder="IMEI o Serie" class="body-small serial-box__input" />
                          </div>`
                        )
                        .join('')}
                    </div>
                  </div>`
                )
                .join('')}
            </div>
            <span data-serial-error class="label-small field__hint"></span>
          </div>
          <div class="modal-footer modal-footer--soft">
            <button type="button" data-close class="btn btn--muted">Cancelar</button>
            <button type="button" data-confirm-receive disabled class="btn btn--success">${ui.icon('box-open')} Registrar recepción</button>
          </div>
        </div>`, { layer: 'top' });
      const confirm = m.el.querySelector('[data-confirm-receive]');
      const errorBox = m.el.querySelector('[data-serial-error]');
      function check() {
        const all = [];
        serialLines.forEach((l) => entered[l.id].forEach((v) => all.push(v.trim().toLowerCase())));
        const filled = all.every(Boolean);
        const nonEmpty = all.filter(Boolean);
        const dup = new Set(nonEmpty).size !== nonEmpty.length;
        errorBox.textContent = dup ? 'Hay IMEI repetidos.' : '';
        confirm.disabled = !filled || dup;
      }
      m.el.addEventListener('input', (e) => {
        const lineId = e.target.dataset.line;
        if (lineId === undefined) return;
        entered[lineId][Number(e.target.dataset.i)] = e.target.value;
        check();
      });
      confirm.addEventListener('click', () =>
        ui.busy(confirm, async () => {
          try {
            // Se reciben las piezas pendientes de todos los renglones; los no serializados van sin IMEI.
            const lines = (order.lines || [])
              .filter((l) => l.pendingQuantity > 0)
              .map((l) => ({
                purchaseOrderLineId: l.id,
                receivedQuantity: l.pendingQuantity,
                serials: l.isSerialized ? entered[l.id].map((v) => v.trim()) : undefined,
              }));
            await Hook.post(Hook.org('goods-receipts'), { purchaseOrderId: order.id, lines, notes: null });
            m.close();
            detailModal.close();
            ui.toast('Recepción registrada');
            load();
          } catch (err) {
            ui.error(err, 'No se pudo registrar la recepción.');
          }
        })
      );
    }

    return { openCreate, openDetails };
  };
})();
