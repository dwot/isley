// plant-care.js: the one place that decides when a plant is due for water
// or feed, from the day limits the page carries.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function load(dataset) {
    const window = {};
    const document = { querySelector: () => (dataset ? { dataset } : null) };
    const src = fs.readFileSync(path.join(__dirname, '..', '..', 'web', 'static', 'js', 'plant-care.js'), 'utf8');
    vm.runInContext(src, vm.createContext({ window, document }));
    return window.IsleyCare;
}

test('a plant is due on the day the limit is reached and overdue after it', () => {
    const care = load({ waterAfter: '2', feedAfter: '7' });
    assert.deepEqual([1, 2, 3].map(care.waterLevel), ['ok', 'warn', 'alert']);
    assert.deepEqual([6, 7, 8].map(care.feedLevel), ['ok', 'warn', 'alert']);
});

test('without limits on the page the defaults are 3 and 5 days', () => {
    for (const care of [load(null), load({ waterAfter: '', feedAfter: '0' })]) {
        assert.equal(care.waterDays, 3);
        assert.equal(care.feedDays, 5);
    }
});

test('a plant with no days is not due', () => {
    assert.equal(load(null).waterLevel(undefined), 'ok');
});
