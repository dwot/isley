const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const html = fs.readFileSync(
    path.join(__dirname, "..", "..", "web", "templates", "views", "index.html"),
    "utf8"
);

test("dashboard does not load Video.js up front", () => {
    assert.doesNotMatch(html, /<script\b[^>]*\bvideo\.min\.js/);
    assert.doesNotMatch(html, /<link\b[^>]*\bvideo-js\.min\.css/);
});

test("dashboard exposes versioned Video.js URLs and the loader", () => {
    assert.match(html, /data-video-js-src="\{\{ asset "\/static\/vendor\/video-js\/video\.min\.js" \}\}"/);
    assert.match(html, /data-video-js-css="\{\{ asset "\/static\/vendor\/video-js\/video-js\.min\.css" \}\}"/);
    assert.match(html, /video-js-loader\.js/);
});
