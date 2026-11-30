const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const source = fs.readFileSync(
    path.join(__dirname, "..", "..", "web", "static", "js", "video-js-loader.js"),
    "utf8"
);

function harness({
    src = "/static/vendor/video-js/video.min.js",
    css = "/static/vendor/video-js/video-js.min.css",
} = {}) {
    const head = {
        children: [],
        appendChild(el) { this.children.push(el); },
    };

    function makeEl(tagName) {
        const el = {
            tagName,
            dataset: {},
            listeners: {},
            addEventListener(type, fn) { this.listeners[type] = fn; },
            setAttribute() {},
            remove() {
                const i = head.children.indexOf(el);
                if (i !== -1) head.children.splice(i, 1);
            },
        };
        return el;
    }

    const root = { dataset: { videoJsSrc: src, videoJsCss: css } };

    const document = {
        head,
        querySelector(selector) {
            if (selector === "[data-video-js-src]") return root;
            if (selector === "link[data-isley-videojs-css]") {
                return head.children.find(
                    (el) => el.tagName === "link" && "isleyVideojsCss" in el.dataset
                ) || null;
            }
            return null;
        },
        createElement: makeEl,
    };

    const timers = new Map();
    let nextTimer = 1;
    const setTimeout = (fn) => { const id = nextTimer++; timers.set(id, fn); return id; };
    const clearTimeout = (id) => { timers.delete(id); };

    const window = {};
    const context = { window, document, Promise, setTimeout, clearTimeout, Error };
    vm.createContext(context);
    vm.runInContext(source, context);

    return { window, head, timers };
}

test("injects the stylesheet and script once across calls", () => {
    const { window, head } = harness();
    const first = window.IsleyVideoJs.load();
    const second = window.IsleyVideoJs.load();

    assert.equal(first, second);
    assert.equal(head.children.filter((el) => el.tagName === "link").length, 1);
    assert.equal(head.children.filter((el) => el.tagName === "script").length, 1);
});

test("resolves with videojs when the script loads", async () => {
    const { window, head } = harness();
    const pending = window.IsleyVideoJs.load();
    const script = head.children.find((el) => el.tagName === "script");

    window.videojs = { marker: true };
    script.listeners.load();

    assert.equal(await pending, window.videojs);
});

test("rejects when the script fails and allows a retry", async () => {
    const { window, head } = harness();
    const first = window.IsleyVideoJs.load();
    const script = head.children.find((el) => el.tagName === "script");

    const expectation = assert.rejects(first, /failed to load/i);
    script.listeners.error();
    await expectation;
    await Promise.resolve();

    const second = window.IsleyVideoJs.load();
    assert.notEqual(first, second);
    assert.equal(head.children.filter((el) => el.tagName === "script").length, 1);
});

test("rejects when the asset URLs are missing", async () => {
    const { window } = harness({ src: "", css: "" });
    await assert.rejects(window.IsleyVideoJs.load(), /asset URLs missing/i);
});

test("resolves immediately when videojs is already present", async () => {
    const { window, head } = harness();
    window.videojs = { marker: true };

    assert.equal(await window.IsleyVideoJs.load(), window.videojs);
    assert.equal(head.children.length, 0);
});

test("rejects when the script never loads", async () => {
    const { window, timers } = harness();
    const pending = window.IsleyVideoJs.load();
    const expectation = assert.rejects(pending, /timed out/i);

    for (const fn of timers.values()) fn();
    await expectation;
});

test("removes the script on timeout so a retry does not accumulate tags", async () => {
    const { window, head, timers } = harness();
    const pending = window.IsleyVideoJs.load();
    const expectation = assert.rejects(pending, /timed out/i);

    for (const fn of timers.values()) fn();
    await expectation;
    await Promise.resolve();

    assert.equal(head.children.filter((el) => el.tagName === "script").length, 0);

    window.IsleyVideoJs.load();
    assert.equal(head.children.filter((el) => el.tagName === "script").length, 1);
});
