(function () {
  'use strict';
  const Hook = window.Hook;
  const { ui } = Hook;

  // ── Estado de listas (búsqueda + orden + páginas) ───────────────────

  ui.listState = function ({ endpoint, perPage = 5, params = () => ({}), render, error }) {
    let request = 0;
    let searchTimer;
    return {
      pageRows: [],
      total: 0,
      term: '',
      sortKey: '',
      sortDir: 'asc',
      page: 1,
      get totalPages() {
        return Math.ceil(this.total / perPage) || 1;
      },
      query() {
        return {
          ...params(),
          q: this.term,
          sort: this.sortKey && (this.sortDir === 'desc' ? '-' : '') + this.sortKey,
        };
      },
      setTerm(term) {
        this.term = term;
        this.page = 1;
        request++;
        clearTimeout(searchTimer);
        searchTimer = setTimeout(() => this.refresh(), 250);
      },
      sortBy(key) {
        this.sortDir = this.sortKey === key && this.sortDir === 'asc' ? 'desc' : 'asc';
        this.sortKey = key;
        this.page = 1;
        return this.refresh();
      },
      goTo(page) {
        if (!Number.isInteger(page) || page < 1 || page > this.totalPages) return;
        this.page = page;
        return this.refresh();
      },
      async refresh() {
        clearTimeout(searchTimer);
        const id = ++request;
        try {
          const result = await Hook.getPage(endpoint, { ...this.query(), page: this.page, pageSize: perPage });
          if (id !== request) return false;
          this.total = result.total;
          if (this.page > this.totalPages) {
            this.page = this.totalPages;
            return this.refresh();
          }
          this.pageRows = result.items;
          render(this);
          return true;
        } catch (err) {
          if (id === request) ui.error(err, error);
          return false;
        }
      },
      allRows() {
        return Hook.getAllPages(endpoint, this.query());
      },
    };
  };

  ui.bindSearch = function (input, state) {
    if (!input) return;
    input.addEventListener('input', () => state.setTerm(input.value.trim()));
  };

  ui.exportListCSV = function (button, filename, columns, state) {
    return ui.busy(button, async () => {
      try {
        ui.downloadCSV(filename, columns, await state.allRows());
      } catch (err) {
        ui.error(err, 'No se pudo exportar la lista.');
      }
    });
  };

  /**
   * Conecta una lista paginada con su tabla o tarjetas y sus acciones.
   * Las páginas configuran sus columnas, textos y acciones específicas.
   */
  ui.crudPage = function ({
    endpoint, labels, perPage, params,
    container, search = document.getElementById('search'), pager = document.getElementById('pager'),
    pagination, csv, deletion, onLoad, afterRender, onAction, ...viewOptions
  }) {
    const state = ui.listState({ endpoint, perPage, params, render, error: labels.loadError });
    const mount = viewOptions.rowHtml ? ui.cardList : ui.table;
    const view = mount(container, {
      ...viewOptions,
      state,
      emptyText: labels.empty,
      onAction(action, row, button) {
        if (action === 'delete' && labels.deleteTitle) return remove(row, button);
        return onAction?.(action, row, button);
      },
    });

    function render() {
      view.render(state.pageRows);
      ui.pagination(pager, {
        page: state.page,
        total: state.totalPages,
        onChange: (page) => state.goTo(page),
        ...pagination,
      });
      afterRender?.();
    }

    function load() {
      const result = state.refresh();
      return onLoad ? Promise.all([result, onLoad()]) : result;
    }

    function confirm(row, { path, detail }, button) {
      return ui.confirmDelete({
        title: labels.deleteTitle,
        message: labels.deleteQuestion,
        name: row.name,
        detail,
        returnFocus: button,
        onConfirm: async () => {
          await Hook.del(path);
          const reload = deletion?.reload || load;
          const toast = () => ui.toast(labels.deleted || 'Cambios guardados');
          if (deletion?.toastBeforeReload) {
            toast();
            reload(row);
          } else {
            await reload(row);
            toast();
          }
        },
      });
    }

    function remove(row, button) {
      const path = endpoint + '/' + row.id;
      if (!deletion?.prepare) return confirm(row, { path }, button);
      return ui.busy(button, async () => {
        try {
          confirm(row, await deletion.prepare(path), button);
        } catch (err) {
          ui.error(err, labels.deletePreviewError);
        }
      });
    }

    ui.bindSearch(search, state);
    if (csv) {
      csv.button.addEventListener('click', (event) => {
        ui.exportListCSV(event.currentTarget, csv.filename, csv.columns, state);
      });
    }
    return { state, load, render };
  };
})();
