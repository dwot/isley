// strains.js: sorting the Strains page by cycle time (#213). A cycle time
// of 0 means "not known" and has to stay last whichever way the sort runs.
// Loads the page's real list-utils.js and isley-sortable-table.js over a
// stub DOM.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const jsDir = path.join(__dirname, '..', '..', 'web', 'static', 'js');

function element(props) {
    const listeners = {};
    return Object.assign({
        value: '', innerHTML: '', textContent: '', className: '',
        style: {}, dataset: {},
        classList: { add() {}, remove() {}, toggle() {}, contains: () => false },
        setAttribute() {}, getAttribute: () => null, appendChild() {},
        querySelector: () => null,
        addEventListener(type, fn) { listeners[type] = fn; },
        fire(type) { listeners[type]({ target: this }); },
    }, props);
}

async function load(strains) {
    const byId = {};
    const get = (id) => (byId[id] = byId[id] || element());
    get('sortBy').value = 'name-asc';
    get('sortBy').querySelector = () => element();

    const icon = element();
    const header = element({ dataset: { sort: 'cycle_time' }, querySelector: () => icon });
    icon.classList.contains = (name) => icon.className.split(' ').includes(name);

    const ready = [];
    const context = vm.createContext({
        console, Intl, setTimeout,
        document: {
            getElementById: get,
            createElement: () => element(),
            querySelector: (sel) => (sel.includes('"cycle_time"') ? header : null),
            querySelectorAll: (sel) => (sel === '.st-sortable' ? [header] : sel === '.st-sortable i' ? [icon] : []),
            addEventListener: (type, fn) => ready.push(fn),
        },
        localStorage: { getItem: () => null, setItem() {} },
        esc: String,
        debounce: (fn) => fn,
        uiMessages: { t: (key, fallback) => fallback, ready: Promise.resolve() },
        fetch: async () => ({ json: async () => strains }),
    });
    context.window = context;
    for (const file of ['list-utils.js', 'isley-sortable-table.js', 'strains.js']) {
        vm.runInContext(fs.readFileSync(path.join(jsDir, file), 'utf8'), context);
    }
    ready.forEach((fn) => fn());
    await new Promise((resolve) => setImmediate(resolve));

    const ids = (id) => [...get(id).innerHTML.matchAll(/data-(?:strain-id="|href="\/strain\/)(\d+)"/g)].map((m) => Number(m[1]));
    return { get, header, table: () => ids('strainsTableBody'), cards: () => ids('strainsCards') };
}

const strain = (id, name, cycle) => ({
    id, name, breeder: 'B', cycle_time: cycle, indica: 50, sativa: 50, seed_count: 1,
});
const strains = [strain(1, 'A', 0), strain(2, 'B', 70), strain(3, 'C', 100), strain(4, 'D', 56)];

test('the sort menu orders by cycle time with unknown last both ways', async () => {
    const page = await load(strains);
    assert.deepEqual(page.table(), [1, 2, 3, 4]);

    page.get('sortBy').value = 'cycle_time-asc';
    page.get('sortBy').fire('change');
    assert.deepEqual(page.table(), [4, 2, 3, 1]);
    assert.deepEqual(page.cards(), [4, 2, 3, 1]);

    page.get('sortBy').value = 'cycle_time-desc';
    page.get('sortBy').fire('change');
    assert.deepEqual(page.table(), [3, 2, 4, 1]);
});

test('the column header sorts, reverses and moves the sort menu along', async () => {
    const page = await load(strains);
    page.header.fire('click');
    assert.deepEqual(page.table(), [4, 2, 3, 1]);
    assert.equal(page.get('sortBy').value, 'cycle_time-asc');
    page.header.fire('click');
    assert.deepEqual(page.table(), [3, 2, 4, 1]);
    assert.equal(page.get('sortBy').value, 'cycle_time-desc');
});

test('an unknown cycle time is a dash in the table and absent from the card', async () => {
    const page = await load([strain(1, 'A', 0)]);
    assert.match(page.get('strainsTableBody').innerHTML, /—/);
    assert.doesNotMatch(page.get('strainsTableBody').innerHTML, /0 days/);
    assert.doesNotMatch(page.get('strainsCards').innerHTML, /sc-cycle/);
});

test('flowering type, THC and CBD filter the list', async () => {
    const page = await load([
        { ...strain(1, 'Unknown', 0), flowering_type: 'photoperiod', thc_min: null, thc_max: null, cbd_min: null, cbd_max: null },
        { ...strain(2, 'Strong', 0), flowering_type: 'fast', thc_min: 22, thc_max: 28, cbd_min: null, cbd_max: 0 },
        { ...strain(3, 'Mild', 0), flowering_type: 'auto', autoflower: true, thc_min: 8, thc_max: null, cbd_min: 10, cbd_max: 12 },
    ]);
    const filter = (id, value, type = 'input') => {
        page.get(id).value = value;
        page.get(id).fire(type);
        return page.table();
    };
    assert.match(page.get('strainsTableBody').innerHTML, /22–28% \/ 0%/);
    assert.match(page.get('strainsCards').innerHTML, /THC 8%<\/span><span>CBD 10–12%/);

    assert.deepEqual(filter('filterType', 'fast', 'change'), [2]);
    assert.deepEqual(filter('filterType', 'photoperiod', 'change'), [1]);
    assert.deepEqual(filter('filterType', '', 'change'), [3, 2, 1]);
    assert.deepEqual(filter('filterThcMin', '25'), [2]);
    assert.deepEqual(filter('filterThcMin', ''), [3, 2, 1]);
    assert.deepEqual(filter('filterThcMax', '22'), [3, 2]);
    assert.deepEqual(filter('filterCbdMax', '1'), [2]);
    page.get('clearFilters').fire('click');
    assert.deepEqual(page.table(), [3, 2, 1]);
});
