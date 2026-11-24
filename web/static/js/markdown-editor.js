/**
 * markdown-editor.js — the markdown description editor on the strain add and
 * edit pages: the toolbar buttons and the live preview.
 *
 * The toolbar needs no setup: its buttons carry data-md-* attributes and are
 * handled here by event delegation. A page script only has to call
 *
 *   IsleyMarkdown.attachPreview(textarea, previewElement);
 *
 * Uses debounce() and esc() (loaded from header.html).
 */
(function() {
    'use strict';

    const TEXTAREA_ID = "editStrainDescription";

    // ----- Toolbar -----

    // Replace the textarea's selection with build(selectedText), keep the
    // replacement selected, and tell the preview the text changed.
    function editSelection(build) {
        const ta = document.getElementById(TEXTAREA_ID);
        if (!ta) return;
        const start = ta.selectionStart;
        const end = ta.selectionEnd;
        ta.setRangeText(build(ta.value.substring(start, end)), start, end, 'select');
        ta.focus();
        ta.dispatchEvent(new Event('input'));
    }

    function wrap(before, after) {
        editSelection(selected => before + (selected || 'text') + after);
    }

    function prefix(text) {
        editSelection(selected => (selected ? selected.split('\n') : ['']).map(l => text + l).join('\n'));
    }

    function link() {
        editSelection(selected => `[${selected || 'link text'}](url)`);
    }

    document.addEventListener("click", (e) => {
        const btn = e.target.closest(".md-btn");
        if (!btn) return;
        const action = btn.dataset.mdAction;
        if (action === "wrap") wrap(btn.dataset.mdBefore, btn.dataset.mdAfter);
        else if (action === "prefix") prefix(btn.dataset.mdPrefix);
        else if (action === "link") link();
    });

    // ----- Preview -----

    // A link target goes inside href="...". Keep a quote in it from ending the
    // attribute, and don't let a link run script: javascript:, vbscript: and
    // data: targets become "#". Browsers ignore whitespace and control
    // characters inside a scheme ("java\tscript:"), so ignore them in the check.
    function safeHref(url) {
        const target = url.trim();
        if (/^(javascript|vbscript|data):/i.test(target.replace(/[\s\u0000-\u001f]/g, ''))) return '#';
        return target.replace(/"/g, '&quot;').replace(/'/g, '&#39;');
    }

    // A small client-side render, good enough for a live preview. The saved
    // description is rendered by the server (markdownify).
    function toHtml(md) {
        // Escape HTML first
        let html = esc(md);

        // Headers
        html = html.replace(/^######\s+(.+)$/gm, '<h6>$1</h6>');
        html = html.replace(/^#####\s+(.+)$/gm, '<h5>$1</h5>');
        html = html.replace(/^####\s+(.+)$/gm, '<h4>$1</h4>');
        html = html.replace(/^###\s+(.+)$/gm, '<h3>$1</h3>');
        html = html.replace(/^##\s+(.+)$/gm, '<h2>$1</h2>');
        html = html.replace(/^#\s+(.+)$/gm, '<h1>$1</h1>');

        // Bold and italic
        html = html.replace(/\*\*\*(.+?)\*\*\*/g, '<strong><em>$1</em></strong>');
        html = html.replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>');
        html = html.replace(/\*(.+?)\*/g, '<em>$1</em>');

        // Links
        html = html.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (match, text, url) =>
            `<a href="${safeHref(url)}" target="_blank" rel="noopener noreferrer">${text}</a>`);

        // Inline code
        html = html.replace(/`([^`]+)`/g, '<code>$1</code>');

        // Unordered lists
        html = html.replace(/^[-*]\s+(.+)$/gm, '<li>$1</li>');
        html = html.replace(/(<li>.*<\/li>\n?)+/g, '<ul>$&</ul>');

        // Horizontal rules
        html = html.replace(/^---+$/gm, '<hr>');

        // Paragraphs (double newlines)
        html = html.replace(/\n\n/g, '</p><p>');
        html = '<p>' + html + '</p>';

        // Clean up empty paragraphs
        html = html.replace(/<p>\s*<\/p>/g, '');
        html = html.replace(/<p>\s*(<h[1-6]>)/g, '$1');
        html = html.replace(/(<\/h[1-6]>)\s*<\/p>/g, '$1');
        html = html.replace(/<p>\s*(<ul>)/g, '$1');
        html = html.replace(/(<\/ul>)\s*<\/p>/g, '$1');
        html = html.replace(/<p>\s*(<hr>)/g, '$1');
        html = html.replace(/(<hr>)\s*<\/p>/g, '$1');

        return html;
    }

    // Re-render previewEl from textarea 300 ms after the last keystroke.
    function attachPreview(textarea, previewEl) {
        if (!textarea || !previewEl) return;
        textarea.addEventListener("input", debounce(function() {
            previewEl.innerHTML = toHtml(textarea.value);
        }, 300));
    }

    window.IsleyMarkdown = { toHtml, attachPreview };
})();
