/*
 * dashboard/core.js — the dashboard's widget registry, shared data and
 * helpers. See planning/customizable-dashboard.md.
 *
 * A widget type registers itself:
 *
 *   IsleyDashboard.register("summary", {
 *       title: () => t("dash_widget_summary", "Summary"),  // for the editor
 *       description: () => "...",     // one line, in the add-widget picker
 *       icon: "fa-gauge-high",
 *       variants: [{ id: "cards", label: () => "Cards", icon: "fa-grip" }, ...],  // first is the default
 *       settings: [{ key: "zone_id", kind: "zone" }, ...],  // see edit.js for the kinds
 *       hideWhenEmpty: true,          // nothing to draw when there are no zones or plants
 *       create(el, config, data) {    // draw into el; config is the layout entry
 *           ...
 *           return {
 *               update(data) { ... },  // called after every poll
 *               destroy() { ... },     // optional: when removed or redrawn
 *           };
 *       },
 *   });
 *
 * `data` is the same object for every widget: what the dashboard fetched
 * this poll (plants, sensors, streams) plus helpers built from it. The
 * shell (dashboard/shell.js) does the fetching, so widgets never fetch the
 * shared data themselves; a widget that needs something else (calendar
 * events, sensor history) fetches it on its own.
 */
(function () {
    "use strict";

    const types = {};

    // The layout used until the admin saves one: today's dashboard. The
    // server sends the layout with the page (service.DefaultDashboardLayout
    // when none is saved); this copy is the fallback if that is missing.
    const DEFAULT_LAYOUT = {
        version: 1,
        widgets: [
            { id: "summary", type: "summary", width: 12 },
            { id: "calendar", type: "calendar", width: 12 },
            { id: "zones", type: "zones", width: 12 },
        ],
    };

    const t = (key, fallback) => uiMessages.t(key, fallback);

    function el(tag, cls) {
        const e = document.createElement(tag);
        if (cls) e.className = cls;
        return e;
    }

    // Lower-case status → localised label.
    function statusLabel(status) {
        const labels = {
            germinating: t("germinating_label", "Germinating"),
            planted:     t("planted_label", "Planted"),
            seedling:    t("seedling_label", "Seedling"),
            veg:         t("veg_label", "Veg"),
            flower:      t("flower_label", "Flower"),
            drying:      t("drying_label", "Drying"),
            curing:      t("curing_label", "Curing"),
            success:     t("success_label", "Success"),
            dead:        t("dead_label", "Dead"),
        };
        return labels[status];
    }

    // A sensor's trend as a CSS class and a Font Awesome icon.
    function trend(sensor) {
        if (sensor.trend === "up") return { cls: "dash-trend-up", icon: "fa-arrow-up" };
        if (sensor.trend === "down") return { cls: "dash-trend-down", icon: "fa-arrow-down" };
        return { cls: "dash-trend-flat", icon: "fa-minus" };
    }

    // Briefly highlight an element whose value just changed.
    function flash(node, cls) {
        node.classList.add(cls);
        setTimeout(() => node.classList.remove(cls), 1200);
    }

    // Zone name → { sensors: { device: [sensor] }, streams: [stream], plants: [plant] },
    // in the order the zones first appear: sensors, then streams, then plants.
    function zoneMap(raw) {
        const map = {};
        const zone = (name) => map[name] || (map[name] = { sensors: {}, streams: [], plants: [] });
        for (const [name, devices] of Object.entries(raw.sensors || {})) zone(name).sensors = devices;
        for (const [name, streams] of Object.entries(raw.streams || {})) {
            zone(name).streams = streams.filter((s) => s.visible !== false);
        }
        for (const p of raw.plants || []) zone(p.zone_name || "Unassigned").plants.push(p);
        return map;
    }

    // Every sensor by id.
    function sensorLookup(raw) {
        const lookup = {};
        for (const devices of Object.values(raw.sensors || {})) {
            for (const sensors of Object.values(devices)) {
                for (const sensor of sensors) lookup[sensor.id] = sensor;
            }
        }
        return lookup;
    }

    // The data handed to widgets: the raw fetch plus derived views, each
    // built once per poll on first use.
    function makeData(raw) {
        let zones, lookup;
        return {
            plants: raw.plants || [],
            sensors: raw.sensors || {},
            streams: raw.streams || {},
            zones: () => zones || (zones = zoneMap(raw)),
            sensorLookup: () => lookup || (lookup = sensorLookup(raw)),
            isEmpty() { return Object.keys(this.zones()).length === 0 && this.plants.length === 0; },
        };
    }

    // The instance's zones, [{ id, name }], from the page. Widget settings
    // keep a zone's id (stable across renames); the data groups by name.
    let zoneList = [];
    const setZones = (list) => { zoneList = Array.isArray(list) ? list : []; };
    const zoneName = (id) => (id ? zoneList.find((z) => z.id === Number(id))?.name : undefined) || null;

    // A short muted message inside a widget ("no plants in this zone").
    function notice(message) {
        const box = el("div", "dash-widget-notice");
        box.textContent = message;
        return box;
    }

    window.IsleyDashboard = {
        DEFAULT_LAYOUT,
        WIDTHS: [3, 4, 6, 8, 12],
        // Functions called with (board, layout) after the layout is drawn.
        afterBuild: [],
        register(type, def) { types[type] = def; },
        type(name) { return types[name]; },
        types() { return Object.keys(types); },
        makeData,
        zoneMap,
        sensorLookup,
        setZones,
        zones: () => zoneList,
        zoneName,
        notice,
        t,
        el,
        statusLabel,
        trend,
        flash,
    };
})();
