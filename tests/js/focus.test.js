const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const loadUI = require('./load-ui');

const layoutSource = fs.readFileSync(path.join(__dirname, '../../static/js/core/layout.js'), 'utf8');

/** Elemento mínimo: clases, atributos, foco y eventos; `parts` responde a querySelector. */
function element(parts = {}) {
  const classes = new Set();
  const attributes = new Map();
  const listeners = {};
  const el = {
    dataset: {}, style: {}, hidden: false, inert: false, innerHTML: '', textContent: '', focused: 0,
    children: [], labels: [], offsetTop: 0, offsetHeight: 0,
    classList: {
      add: (...names) => names.forEach((name) => classes.add(name)),
      remove: (...names) => names.forEach((name) => classes.delete(name)),
      contains: (name) => classes.has(name),
      toggle(name, on = !classes.has(name)) {
        if (on) classes.add(name);
        else classes.delete(name);
      },
    },
    setAttribute: (name, value) => attributes.set(name, String(value)),
    getAttribute: (name) => attributes.get(name) ?? null,
    removeAttribute: (name) => attributes.delete(name),
    querySelector: (selector) => parts[selector] || null,
    querySelectorAll: (selector) => parts[selector] || [],
    contains: (other) => other === el || Object.values(parts).flat().includes(other),
    getClientRects: () => [{}],
    focus: () => { el.focused += 1; },
    addEventListener: (type, fn) => (listeners[type] ||= []).push(fn),
    fire(type, event = {}) {
      const full = { type, target: el, preventDefault() {}, stopPropagation() {}, ...event };
      (listeners[type] || []).forEach((fn) => fn(full));
    },
  };
  return el;
}

function loadLayout(elements) {
  const stored = {};
  const documentElement = element();
  vm.runInNewContext(layoutSource, {
    window: { Hook: {} },
    document: {
      documentElement,
      getElementById: (id) => elements[id] || null,
      querySelectorAll: () => [],
      addEventListener() {},
      dispatchEvent() {},
    },
    localStorage: { setItem: (key, value) => { stored[key] = value; } },
    CustomEvent: class {},
    requestAnimationFrame() {},
    setTimeout() {},
  });
  return { documentElement, stored };
}

test('Escape en el menú lateral regresa al botón sin colapsar ni guardar la preferencia', () => {
  const link = element();
  const nav = element({ '.app-nav__blob': element(), '.app-nav__link': [link] });
  const sidebarToggle = element();
  const appSidebar = element({ '[data-nav]': nav, '.app-nav__link': [link] });
  const { documentElement, stored } = loadLayout({ appSidebar, sidebarToggle });

  appSidebar.fire('keydown', { key: 'Escape', target: link });

  assert.equal(sidebarToggle.focused, 1);
  assert.equal(documentElement.classList.contains('sidebar-shrink'), false);
  assert.deepEqual(stored, {});
});

test('el menú de la cuenta solo se cierra cuando el foco pasa a otro elemento', () => {
  const menu = element();
  const userbar = element({ '.userbar__trigger': element(), '.userbar__menu': menu });
  loadLayout({ userbar });
  userbar.querySelector('.userbar__trigger').fire('click');
  assert.equal(menu.inert, false);

  userbar.fire('focusout', { relatedTarget: null });
  assert.equal(menu.inert, false, 'un clic en Safari no trae relatedTarget');
  userbar.fire('focusout', { relatedTarget: menu });
  assert.equal(menu.inert, false);
  userbar.fire('focusout', { relatedTarget: element() });
  assert.equal(menu.inert, true);
});

test('el selector solo se cierra cuando el foco pasa a otro elemento', () => {
  const context = { window: {}, setTimeout, clearTimeout, document: { addEventListener() {}, querySelectorAll: () => [] } };
  loadUI(context);
  const button = element({ i: element() });
  const panel = element({ '[role=status]': element() });
  const container = element({ button, '[data-label]': element(), div: panel, ul: element() });
  panel.hidden = true;
  context.window.Hook.ui.dropdown(container, { items: [] });
  button.fire('click');
  assert.equal(panel.hidden, false);

  container.fire('focusout', { relatedTarget: null });
  assert.equal(panel.hidden, false, 'un clic en Safari no trae relatedTarget');
  container.fire('focusout', { relatedTarget: element() });
  assert.equal(panel.hidden, true);
});
