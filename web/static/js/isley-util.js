/**
 * isley-util.js — small helpers every page can use: esc, debounce.
 *
 * header.html loads this before the other scripts, so any page script may
 * call these without importing anything.
 */
(function() {
    'use strict';

    const ESCAPES = {
        '&': '&amp;',
        '<': '&lt;',
        '>': '&gt;',
        '"': '&quot;',
        "'": '&#39;'
    };

    /**
     * Escape text for HTML. The result is safe in element content and inside
     * a quoted attribute value, single- or double-quoted. null and undefined
     * become ''.
     *
     * Use it when building an HTML string. Do not use it for a plain-text
     * property such as img.alt or el.textContent: those take the raw text.
     */
    function esc(str) {
        if (str == null) return '';
        return String(str).replace(/[&<>"']/g, function(c) { return ESCAPES[c]; });
    }

    window.esc = esc;

    /**
     * Debounce function calls
     */
    function debounce(fn, ms) {
        let t;
        return function() {
            const args = arguments;
            const ctx = this;
            clearTimeout(t);
            t = setTimeout(function() {
                fn.apply(ctx, args);
            }, ms);
        };
    }

    window.debounce = debounce;
})();
