/**
 * list-utils.js — Shared utilities for list/filter/sort views
 * (plants, strains, sensors, activities)
 *
 * Uses esc() and debounce() from isley-util.js, which loads first.
 */
(function() {
    'use strict';

    /**
     * "12 plants" in the page's language, from the count_<noun>_one/_many
     * translations. Call it once uiMessages.ready has settled.
     */
    function pluralize(count, noun) {
        const key = 'count_' + noun + (count === 1 ? '_one' : '_many');
        return uiMessages.t(key, '{n}').replace('{n}', count);
    }

    /**
     * Populate a filter dropdown from unique values in data
     */
    function populateFilter(selectEl, data, key, currentValue, labelFn) {
        if (!selectEl) return;
        labelFn = labelFn || function(v) { return v; };
        const values = [];
        const seen = new Set();
        (data || []).forEach(function(item) {
            const v = item[key];
            if (v != null && v !== '' && !seen.has(v)) {
                seen.add(v);
                values.push(v);
            }
        });
        values.sort();
        
        const current = currentValue !== undefined ? currentValue : selectEl.value;
        selectEl.innerHTML = '<option value="">' + (selectEl.getAttribute('data-all-label') || esc(uiMessages.t('filter_all', 'All'))) + '</option>';
        values.forEach(function(v) {
            const opt = document.createElement('option');
            opt.value = v;
            opt.textContent = labelFn(v);
            if (v === current) opt.selected = true;
            selectEl.appendChild(opt);
        });
    }

    /**
     * Clear all filter inputs in a container
     */
    function clearFilters(config) {
        if (config.searchInput) config.searchInput.value = '';
        (config.selects || []).forEach(function(sel) {
            if (sel) sel.value = '';
        });
        (config.inputs || []).forEach(function(inp) {
            if (inp) inp.value = '';
        });
        if (config.sortableTable && config.defaultSort) {
            config.sortableTable.resetToDefault(config.defaultSort);
        }
        if (config.onClear) config.onClear();
    }

    // Case-insensitive, accent-sensitive, digits compared as numbers.
    const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'accent' });

    function isBlank(v) {
        return v == null || v === '' || (typeof v === 'number' && isNaN(v));
    }

    /**
     * Simple list filter/sort helper
     */
    const list = {
        filterByText: function(data, query, fields) {
            if (!query) return data;
            query = query.toLowerCase();
            return data.filter(function(item) {
                for (var i = 0; i < fields.length; i++) {
                    var v = item[fields[i]];
                    if (v && String(v).toLowerCase().indexOf(query) !== -1) {
                        return true;
                    }
                }
                return false;
            });
        },
        
        filterBySelect: function(data, value, field) {
            if (!value) return data;
            return data.filter(function(item) {
                return item[field] === value;
            });
        },
        
        /**
         * A sorted copy of data; the input is left alone.
         *
         * getValue(item, key) picks the value to sort on (default item[key]).
         * Text sorts case-insensitively, with runs of digits compared as
         * numbers ("Plant 2" before "Plant 10"). Numbers and booleans sort
         * naturally. A missing value (null, undefined, "" or NaN) always
         * comes last, whichever way the sort runs, so ascending never opens
         * on a screenful of blanks. Rows that compare equal keep the order
         * they came in.
         */
        sort: function(data, key, asc, getValue) {
            getValue = getValue || function(item, k) { return item[k]; };
            var dir = asc ? 1 : -1;
            return data.slice().sort(function(a, b) {
                var va = getValue(a, key);
                var vb = getValue(b, key);
                var aBlank = isBlank(va);
                var bBlank = isBlank(vb);
                if (aBlank || bBlank) return aBlank === bBlank ? 0 : (aBlank ? 1 : -1);
                if (typeof va === 'string' && typeof vb === 'string') {
                    return dir * collator.compare(va, vb);
                }
                if (va < vb) return -dir;
                if (va > vb) return dir;
                return 0;
            });
        }
    };

    /**
     * Paging for a list that is filtered and sorted in the browser.
     *
     *   const pager = list.pager(navEl, { pageSize: 50, onChange: draw });
     *   pager.reset(rows.length);        // after a filter or sort: back to page 1
     *   draw(pager.slice(rows));         // the rows of the current page
     *
     * For a list the server pages, say where things stand after each
     * fetch instead, and fetch again from onChange:
     *
     *   pager.set(total, page);
     *
     * navEl is an empty <nav>; it is hidden while everything fits on one
     * page. onChange(page) runs when the visitor moves to another page.
     */
    list.pager = function(navEl, opts) {
        var pageSize = (opts && opts.pageSize) || 50;
        var onChange = (opts && opts.onChange) || function() {};
        var page = 1;
        var total = 0;

        function pages() { return Math.max(1, Math.ceil(total / pageSize)); }

        function render() {
            if (!navEl) return;
            var n = pages();
            navEl.hidden = n < 2;
            if (n < 2) { navEl.innerHTML = ''; return; }
            var t = window.uiMessages ? window.uiMessages.t : function(k, f) { return f; };
            var status = t('pager_status', 'Page {page} of {pages}').replace('{page}', page).replace('{pages}', n);
            navEl.innerHTML =
                '<button type="button" class="btn btn-sm btn-outline-secondary" data-page="' + (page - 1) + '"' + (page <= 1 ? ' disabled' : '') +
                    ' aria-label="' + esc(t('pager_previous', 'Previous page')) + '"><i class="fa-solid fa-chevron-left" aria-hidden="true"></i></button>' +
                '<span class="list-pager-status" aria-live="polite">' + esc(status) + '</span>' +
                '<button type="button" class="btn btn-sm btn-outline-secondary" data-page="' + (page + 1) + '"' + (page >= n ? ' disabled' : '') +
                    ' aria-label="' + esc(t('pager_next', 'Next page')) + '"><i class="fa-solid fa-chevron-right" aria-hidden="true"></i></button>';
        }

        if (navEl) {
            navEl.addEventListener('click', function(e) {
                var btn = e.target.closest('[data-page]');
                if (!btn || btn.disabled) return;
                page = Math.min(pages(), Math.max(1, parseInt(btn.getAttribute('data-page'), 10) || 1));
                render();
                onChange(page);
            });
        }

        return {
            reset: function(count) { total = count; page = 1; render(); },
            set: function(count, current) { total = count; page = Math.min(pages(), Math.max(1, current || 1)); render(); },
            slice: function(rows) { return rows.slice((page - 1) * pageSize, page * pageSize); },
            page: function() { return page; },
        };
    };

    /**
     * A view switch: the .layout-toggle buttons pick which container shows,
     * and the choice is remembered in localStorage under storageKey.
     *
     * The plants and strains lists switch cards and table, cards by default:
     *
     *   list.layoutToggle({ cardsEl, tableEl, storageKey: "plantsLayout" });
     *
     * Other pages name their views; the first is the default:
     *
     *   const view = list.layoutToggle({
     *       layouts: { calendar: calendarEl, table: tableEl },
     *       storageKey: "activitiesLayout",
     *       onChange: (name) => { ... },
     *   });
     *   view.current();      // "calendar" or "table"
     *   view.set("table");   // switch from code, as a click would
     *
     * Call once, after the containers exist.
     */
    list.layoutToggle = function(opts) {
        var layouts = opts.layouts || { cards: opts.cardsEl, table: opts.tableEl };
        var names = Object.keys(layouts);
        var buttons = document.querySelectorAll('.layout-toggle');
        var layout = null;
        try { layout = localStorage.getItem(opts.storageKey); } catch (e) { /* storage blocked */ }
        if (names.indexOf(layout) < 0) layout = names[0];

        function show() {
            names.forEach(function(name) {
                if (layouts[name]) layouts[name].style.display = name === layout ? '' : 'none';
            });
            buttons.forEach(function(b) {
                var on = b.dataset.layout === layout;
                b.classList.toggle('active', on);
                b.setAttribute('aria-pressed', on ? 'true' : 'false');
            });
        }

        function set(name, remember) {
            if (names.indexOf(name) < 0) return;
            layout = name;
            if (remember !== false) {
                try { localStorage.setItem(opts.storageKey, layout); } catch (e) { /* storage blocked */ }
            }
            show();
            if (opts.onChange) opts.onChange(layout);
        }

        buttons.forEach(function(btn) {
            btn.addEventListener('click', function() { set(btn.dataset.layout); });
        });
        show();

        return { current: function() { return layout; }, set: set };
    };

    // The "Filters" button on small screens shows how many filters are set,
    // since the filters themselves are folded away there. A filter counts
    // when it is off its first option (selects) or has a value (inputs).
    document.addEventListener('DOMContentLoaded', function() {
        document.querySelectorAll('.list-filters-toggle').forEach(function(toggle) {
            var row = document.querySelector(toggle.getAttribute('data-bs-target'));
            var badge = toggle.querySelector('.list-filters-count');
            if (!row || !badge) return;
            function sync() {
                var n = 0;
                row.querySelectorAll('select, input').forEach(function(el) {
                    if (el.tagName === 'SELECT' ? el.selectedIndex > 0 : !!el.value) n++;
                });
                badge.textContent = n;
                badge.hidden = n === 0;
            }
            row.addEventListener('change', sync);
            // "Clear" sets values from script, which fires no change event.
            row.addEventListener('click', function() { setTimeout(sync, 0); });
            sync();
        });
    });

    window.list = list;
    window.pluralize = pluralize;
    window.populateFilter = populateFilter;
    window.clearFilters = clearFilters;
})();
