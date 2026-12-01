/*
 * dashboard/shell.js — draws the dashboard's widgets from a layout and
 * keeps them current.
 *
 * The page embeds the layout (#dashWidgets data-layout: the saved one, or
 * the default). The shell fetches the shared data (living plants, grouped
 * sensors, streams), creates each widget in layout order on a 12-column
 * grid, and every polling interval refetches plants and sensors and hands
 * them to every widget's update(). Streams are fetched once; they rarely
 * change.
 *
 * For the editor (dashboard/edit.js) it offers IsleyDashboard.board:
 * build(layout) redraws from a layout, add(config) appends one widget,
 * remove(box) takes one away, layout() reads the layout back from the page.
 */
document.addEventListener("DOMContentLoaded", async () => {
    const D = IsleyDashboard;
    const root = document.getElementById("dashWidgets");
    if (!root) return;

    const host = root.closest("[data-poll-interval]");
    const pollInterval = Math.max(15, parseInt(host?.dataset.pollInterval || "60", 10)) * 1000;

    try { D.setZones(JSON.parse(root.dataset.zones || "[]")); } catch (e) { D.setZones([]); }

    let initialLayout = D.DEFAULT_LAYOUT;
    try {
        const parsed = JSON.parse(root.dataset.layout || "null");
        if (parsed && Array.isArray(parsed.widgets)) initialLayout = parsed;
    } catch (e) {
        console.error("Dashboard: unreadable layout, using the default", e);
    }

    // A failed fetch keeps what we had, so one bad poll doesn't blank a widget.
    async function getJSON(url, previous) {
        try {
            const resp = await fetch(url);
            if (resp.ok) return await resp.json();
        } catch (e) {
            console.error(`Dashboard fetch ${url}:`, e);
        }
        return previous;
    }

    const raw = { plants: [], sensors: {}, streams: {} };
    async function fetchShared(withStreams) {
        const [plants, sensors, streams] = await Promise.all([
            getJSON("/plants/living", raw.plants),
            getJSON("/sensors/grouped", raw.sensors),
            withStreams ? getJSON("/streams", raw.streams) : raw.streams,
        ]);
        raw.plants = Array.isArray(plants) ? plants : raw.plants;
        raw.sensors = sensors || {};
        raw.streams = streams || {};
        return D.makeData(raw);
    }

    let [data] = await Promise.all([fetchShared(true), uiMessages.ready]);
    const empty = data.isEmpty();
    if (empty) document.getElementById("dashEmpty").style.display = "";

    // Each widget on the page: its layout entry and what create() returned.
    const entries = new Map();   // box element → { config, instance }

    function placeholder(box, message) {
        box.classList.add("dash-widget--placeholder");
        const note = D.el("div", "dash-widget-placeholder");
        note.textContent = message;
        box.appendChild(note);
    }

    function createWidget(config) {
        const def = D.type(config.type);
        const box = D.el("div", `dash-widget dash-widget--${config.type}`);
        box.dataset.widgetId = config.id;
        box.style.setProperty("--dash-widget-width", config.width || 12);
        const entry = { config: { ...config }, instance: null };
        entries.set(box, entry);

        if (!def) {
            // Kept, so saving doesn't drop a widget this build doesn't know.
            placeholder(box, D.t("dash_widget_unknown", "This widget isn't available in this version."));
        } else if (empty && def.hideWhenEmpty) {
            // Hidden until there's something to show; the editor still lists it.
            placeholder(box, D.t("dash_widget_nothing_yet", "Nothing to show yet."));
        } else {
            try {
                entry.instance = def.create(box, entry.config, data);
            } catch (e) {
                // One broken widget must not take the rest of the page down.
                console.error(`Dashboard widget "${config.id}" failed:`, e);
                box.innerHTML = `<div class="dash-widget-error">${esc(D.t("dash_widget_failed", "This widget could not be shown."))}</div>`;
            }
        }
        return box;
    }

    function destroyWidget(box) {
        const entry = entries.get(box);
        try { entry?.instance?.destroy?.(); } catch (e) { console.error("Dashboard widget destroy failed:", e); }
        entries.delete(box);
        box.remove();
    }

    function build(layout) {
        [...root.children].forEach(destroyWidget);
        for (const config of layout.widgets) root.appendChild(createWidget(config));
    }

    D.board = {
        root,
        initialLayout,
        build,
        add(config) {
            const box = createWidget(config);
            root.appendChild(box);
            return box;
        },
        remove: destroyWidget,
        // Redraw one widget from a changed config, in the same place.
        replace(box, config) {
            const fresh = createWidget(config);
            const entry = entries.get(box);
            try { entry?.instance?.destroy?.(); } catch (e) { console.error("Dashboard widget destroy failed:", e); }
            entries.delete(box);
            root.replaceChild(fresh, box);
            return fresh;
        },
        data: () => data,
        entry: (box) => entries.get(box),
        // The layout as it stands on the page, in page order.
        layout() {
            return {
                version: 1,
                widgets: [...root.children].filter((box) => entries.has(box)).map((box) => {
                    const c = entries.get(box).config;
                    const out = { id: c.id, type: c.type, width: c.width || 12 };
                    if (c.variant) out.variant = c.variant;
                    if (c.settings && Object.keys(c.settings).length) out.settings = c.settings;
                    return out;
                }),
            };
        },
        setWidth(box, width) {
            entries.get(box).config.width = width;
            box.style.setProperty("--dash-widget-width", width);
        },
    };

    const origBuild = build;
    // Others (the detected-waterings banner) want to know when the layout
    // is drawn or redrawn.
    D.board.build = (layout) => {
        origBuild(layout);
        D.afterBuild.forEach((fn) => fn(D.board, layout));
    };
    D.board.build(initialLayout);
    if (root.dataset.canEdit === "true" && D.initEditor) D.initEditor(D.board);

    if (empty) return;
    setInterval(async () => {
        data = await fetchShared(false);
        for (const entry of entries.values()) {
            try { entry.instance?.update(data); } catch (e) { console.error("Dashboard widget update failed:", e); }
        }
    }, pollInterval);
});
