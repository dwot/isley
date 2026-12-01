// dashboard/core.js: the shared data every dashboard widget reads. The
// zone map's order and contents decide what the zones widget draws, so
// they must match what the dashboard drew before widgets.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function load() {
    const window = {};
    const context = vm.createContext({
        window,
        uiMessages: { t: (key, fallback) => fallback },
        document: { createElement: () => ({}) },
    });
    const src = fs.readFileSync(path.join(__dirname, '..', '..', 'web', 'static', 'js', 'dashboard', 'core.js'), 'utf8');
    vm.runInContext(src, context);
    return window.IsleyDashboard;
}

// Arrays made inside the vm context have that context's prototypes, which
// deepStrictEqual rejects; compare their JSON instead.
const plain = (v) => JSON.parse(JSON.stringify(v));

const raw = {
    sensors: { 'Tent': { gw: [{ id: 1, name: 'Temp' }, { id: 2, name: 'RH' }] } },
    streams: {
        'Tent': [{ id: 5, name: 'Cam', visible: true }, { id: 6, name: 'Hidden', visible: false }],
        'Veg': [{ id: 7, name: 'Veg cam' }],
    },
    plants: [
        { id: 10, name: 'A', zone_name: 'Tent' },
        { id: 11, name: 'B', zone_name: 'Flower Room' },
        { id: 12, name: 'C' },
    ],
};

test('zones appear in sensor, stream, plant order with hidden streams dropped', () => {
    const D = load();
    const zones = D.zoneMap(raw);
    assert.deepEqual(plain(Object.keys(zones)), ['Tent', 'Veg', 'Flower Room', 'Unassigned']);
    assert.deepEqual(plain(zones.Tent.streams.map((s) => s.id)), [5]);
    assert.deepEqual(plain(zones.Tent.plants.map((p) => p.id)), [10]);
    assert.deepEqual(plain(zones.Veg.plants), []);
    assert.deepEqual(plain(zones.Unassigned.plants.map((p) => p.id)), [12]);
});

test('sensorLookup finds every sensor by id', () => {
    const D = load();
    const lookup = D.sensorLookup(raw);
    assert.equal(lookup[1].name, 'Temp');
    assert.equal(lookup[2].name, 'RH');
});

test('makeData caches derived views and knows an empty install', () => {
    const D = load();
    const data = D.makeData(raw);
    assert.equal(data.zones(), data.zones(), 'built once per poll');
    assert.equal(data.isEmpty(), false);
    assert.equal(D.makeData({ plants: [], sensors: {}, streams: {} }).isEmpty(), true);
});

test('the default layout is today\'s dashboard', () => {
    const D = load();
    assert.deepEqual(plain(D.DEFAULT_LAYOUT.widgets.map((w) => w.type)), ['summary', 'calendar', 'zones']);
});
