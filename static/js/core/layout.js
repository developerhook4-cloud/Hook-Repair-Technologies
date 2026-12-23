/*
  Hook Repair — menú lateral y barra de usuario.
  - El menú se retrae a solo íconos (se recuerda en este navegador).
  - Un "blob" rojo se desliza a la opción bajo el mouse y regresa a la activa.
  - El avatar de arriba abre el menú de la cuenta.
*/
(function () {
  'use strict';

  const root = document.documentElement;

  // ── Menú lateral ────────────────────────────────────────────────────
  const sidebar = document.getElementById('appSidebar');
  if (sidebar) {
    const toggle = document.getElementById('sidebarToggle');
    const nav = sidebar.querySelector('[data-nav]');
    const blob = nav.querySelector('.app-nav__blob');
    const links = Array.from(nav.querySelectorAll('.app-nav__link'));
    const active = nav.querySelector('.app-nav__link.is-active');
    const actions = Array.from(sidebar.querySelectorAll('.app-nav__link'));

    const moveBlob = (el) => {
      links.forEach((l) => l.classList.toggle('is-current', l === el));
      if (!el) return blob.classList.remove('is-visible');
      blob.style.top = el.offsetTop + 'px';
      blob.style.height = el.offsetHeight + 'px';
      blob.classList.add('is-visible');
    };
    links.forEach((link) => {
      link.addEventListener('mouseenter', () => moveBlob(link));
      link.addEventListener('focus', () => moveBlob(link));
    });
    nav.addEventListener('mouseleave', () => moveBlob(active));
    nav.addEventListener('focusout', (e) => {
      if (!nav.contains(e.relatedTarget)) moveBlob(active);
    });
    // Sin animación la primera vez
    blob.style.transition = 'none';
    moveBlob(active);
    requestAnimationFrame(() => requestAnimationFrame(() => (blob.style.transition = '')));

    function syncToggle(shrink) {
      toggle.setAttribute('aria-expanded', String(!shrink));
      const label = shrink ? 'Expandir menú' : 'Colapsar menú';
      toggle.setAttribute('aria-label', label);
      toggle.title = label;
    }

    function setCollapsed(shrink) {
      root.classList.toggle('sidebar-shrink', shrink);
      try {
        localStorage.setItem('hookSidebar', shrink ? 'shrink' : 'open');
      } catch (_) {}
      syncToggle(shrink);
      setTimeout(() => moveBlob(links.includes(document.activeElement) ? document.activeElement : active), 320);
      document.dispatchEvent(new CustomEvent('hook:sidebar', { detail: { collapsed: shrink } }));
    }

    syncToggle(root.classList.contains('sidebar-shrink'));
    toggle.addEventListener('click', () => setCollapsed(!root.classList.contains('sidebar-shrink')));
    sidebar.addEventListener('keydown', (e) => {
      const index = actions.indexOf(e.target);
      const forward = e.key === 'ArrowDown' || e.key === 'ArrowRight';
      const backward = e.key === 'ArrowUp' || e.key === 'ArrowLeft';
      if (e.key === 'Escape' && index >= 0 && toggle.getClientRects().length) {
        e.preventDefault();
        toggle.focus();
      } else if ((forward || backward) && (index >= 0 || e.target === toggle)) {
        e.preventDefault();
        const next = forward ? index + 1 : index < 0 ? -1 : index - 1;
        actions[(next + actions.length) % actions.length]?.focus();
      } else if (index >= 0 && (e.key === 'Home' || e.key === 'End')) {
        e.preventDefault();
        actions[e.key === 'Home' ? 0 : actions.length - 1]?.focus();
      }
    });
  }

  // ── Menú de la cuenta ───────────────────────────────────────────────
  const userbar = document.getElementById('userbar');
  if (userbar) {
    window.Hook.updateUserbar = ({ name, email }) => {
      const initials = name.trim().split(/\s+/u).slice(0, 2).map((word) => [...word][0]).join('').toUpperCase() || '?';
      userbar.querySelector('.userbar__name').textContent = name;
      userbar.querySelector('.userbar__who-name').textContent = name;
      userbar.querySelector('.userbar__who-email').textContent = email;
      userbar.querySelectorAll('.userbar__avatar').forEach((avatar) => { avatar.textContent = initials; });
    };
    const trigger = userbar.querySelector('.userbar__trigger');
    const menu = userbar.querySelector('.userbar__menu');
    const setOpen = (open) => {
      userbar.classList.toggle('is-open', open);
      trigger.setAttribute('aria-expanded', open ? 'true' : 'false');
      menu.inert = !open;
    };
    trigger.addEventListener('click', (e) => {
      e.stopPropagation();
      setOpen(!userbar.classList.contains('is-open'));
    });
    document.addEventListener('click', (e) => {
      if (!userbar.contains(e.target)) setOpen(false);
    });
    userbar.addEventListener('focusout', (e) => {
      // Sin relatedTarget (clic en Safari, cambio de ventana) decide el clic de fuera.
      if (e.relatedTarget && !userbar.contains(e.relatedTarget)) setOpen(false);
    });
    userbar.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || menu.inert) return;
      e.preventDefault();
      setOpen(false);
      trigger.focus();
    });
  }

  // ── Cerrar sesión ───────────────────────────────────────────────────
  document.querySelectorAll('[data-logout]').forEach((a) =>
    a.addEventListener('click', (e) => {
      e.preventDefault();
      window.Hook.logout();
    })
  );
})();
