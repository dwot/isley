/*
 * dashboard/shell.js — draws the dashboard's widgets from a layout and
 * keeps them current.
 *
 * It fetches the shared data (living plants, grouped sensors, streams),
 * creates each widget in layout order on a 12-column grid, and every
 * polling interval refetches plants and sensors and hands them to every
 * widget's update(). Streams are fetched once; they rarely change.
 *
 * The layout is IsleyDashboard.DEFAULT_LAYOUT for now (today's dashboard);
 * a saved layout comes in step 2 of planning/customizable-dashboard.md.
 */
document.addEventListener("DOMContentLoaded", async () => {
    const D = IsleyDashboard;
    const root = document.getElementById("dashWidgets");
    if (!root) return;

    const host = root.closest("[data-poll-interval]");
    const pollInterval = Math.max(15, parseInt(host?.dataset.pollInterval || "60", 10)) * 1000;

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

    const [data] = await Promise.all([fetchShared(true), uiMessages.ready]);
    const empty = data.isEmpty();
    if (empty) document.getElementById("dashEmpty").style.display = "";

    const layout = D.DEFAULT_LAYOUT;
    const live = [];
    for (const config of layout.widgets) {
        const def = D.type(config.type);
        if (!def) {
            console.warn(`Dashboard: unknown widget type "${config.type}"`);
            continue;
        }
        if (empty && def.hideWhenEmpty) continue;

        const box = D.el("div", `dash-widget dash-widget--${config.type}`);
        box.dataset.widgetId = config.id;
        box.style.setProperty("--dash-widget-width", config.width || 12);
        root.appendChild(box);
        try {
            live.push(def.create(box, config, data));
        } catch (e) {
            // One broken widget must not take the rest of the page down.
            console.error(`Dashboard widget "${config.id}" failed:`, e);
            box.innerHTML = `<div class="dash-widget-error">${esc(D.t("dash_widget_failed", "This widget could not be shown."))}</div>`;
        }
    }

    if (empty) return;
    setInterval(async () => {
        const next = await fetchShared(false);
        for (const widget of live) {
            try { widget.update(next); } catch (e) { console.error("Dashboard widget update failed:", e); }
        }
    }, pollInterval);
});
