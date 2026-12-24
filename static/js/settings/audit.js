/* Configuración → Organización → Bitácora (/api/:org/audit). Solo lectura. */
(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui, auditLabels: labels } = Hook;
  const esc = ui.esc;
  let entityFilter = '';

  const { state, load } = ui.crudPage({
    endpoint: Hook.org('audit'),
    perPage: 20,
    params: () => ({ entity: entityFilter }),
    container: document.getElementById('table'),
    labels: {
      loadError: 'No se pudo cargar la bitácora.',
      empty: 'No hay registros que coincidan.',
    },
    columns: [
      { key: 'createdAtUtc', label: 'Fecha', width: 170, sort: 'date', render: (e) => esc(ui.dateTime(e.createdAtUtc)), text: (e) => ui.dateTime(e.createdAtUtc) },
      { key: 'userName', label: 'Usuario', width: 170, render: (e) => esc(labels.user(e)), text: labels.user, title: labels.user },
      { key: 'action', label: 'Acción', width: 170, render: (e) => esc(labels.action(e)), text: labels.action },
      { key: 'entity', label: 'Tipo', width: 130, render: (e) => esc(labels.entity(e)), text: labels.entity },
      { key: 'target', label: 'Registro', width: 180, title: (e) => e.target },
      { key: 'ip', label: 'IP', width: 120, title: (e) => e.ip },
    ],
    actionsLabel: 'Detalle',
    actions: () => ui.actionBtn('details', 'eye', 'Ver detalles'),
    onAction: (_, entry) => openDetails(entry),
  });

  function openDetails(entry) {
    const item = ({ label, value }) =>
      `<div><span class="label-small detail-label">${esc(label)}</span><span class="body-normal detail-value">${esc(value)}</span></div>`;
    const general = [
      { label: 'Fecha', value: ui.dateTime(entry.createdAtUtc) },
      { label: 'Usuario', value: labels.user(entry) },
      { label: labels.entity(entry), value: entry.target || 'Sin dato' },
      { label: 'IP', value: entry.ip || 'Sin dato' },
    ];
    const detail = labels.detail(entry);
    ui.modal(`
      <div class="modal-card modal-card--lg modal-card--tall modal-card--clip">
        <div class="modal-top modal-top--bordered">
          <div class="modal-top__title"><h2 class="heading-5">${esc(labels.action(entry))}</h2></div>
          <button type="button" data-close class="modal-close" aria-label="Cerrar">${ui.icon('xmark')}</button>
        </div>
        <div class="modal-scroll modal-scroll--stack">
          <div class="detail-grid detail-grid--2">${general.map(item).join('')}</div>
          ${detail.length ? `<div>
            <h3 class="label-normal section-label section-label--spaced">Detalle</h3>
            <div class="detail-grid detail-grid--2">${detail.map(item).join('')}</div>
          </div>` : ''}
        </div>
        <div class="modal-footer modal-footer--soft">
          <button type="button" data-close class="btn btn--muted">Cerrar</button>
        </div>
      </div>`);
  }

  ui.dropdown(document.getElementById('entityFilter'), {
    items: Object.entries(labels.entities).map(([value, label]) => ({ value, label })),
    label: 'Tipo de registro', placeholder: 'Todos los tipos', none: 'Todos los tipos',
    onChange: (value) => {
      entityFilter = value || '';
      state.page = 1;
      state.refresh();
    },
  });
  load();
})();
