/*
 * dashboard/widget-graph.js — a line chart of up to eight sensors over the
 * last 6 h, 24 h or 7 d (from /sensors/sparklines, ~150 points a line).
 * Sensors with different units get their own y axes. Chart.js and the
 * instance-zone date adapter load the first time a graph is drawn, so a
 * dashboard without one doesn't pay for them.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const P = D.parts;
    const { t, el } = D;

    const RANGE_HOURS = { "6h": 6, "24h": 24, "7d": 168 };
    const POINTS = 150;
    const REFRESH = 5 * 60 * 1000;
    const MAX_LINES = 8;
    const SERIES = 6;   // --chart-1 .. --chart-6

    function loadScript(src) {
        return new Promise((resolve, reject) => {
            const s = document.createElement("script");
            s.src = src;
            s.onload = resolve;
            s.onerror = reject;
            document.head.appendChild(s);
        });
    }
    let chartReady = null;
    function loadChart() {
        if (window.Chart) return Promise.resolve();
        if (!chartReady) {
            const root = document.getElementById("dashWidgets");
            chartReady = loadScript(root.dataset.chartSrc).then(() => loadScript(root.dataset.chartAdapterSrc));
        }
        return chartReady;
    }

    D.register("graph", {
        title: () => t("dash_widget_graph", "Sensor graph"),
        description: () => t("dash_widget_graph_desc", "A line chart of up to eight sensors over the last 6 hours, 24 hours or 7 days."),
        icon: "fa-chart-line",
        settings: [
            { key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") },
            { key: "sensor_ids", kind: "sensors", max: MAX_LINES },
            {
                key: "range", kind: "select", label: () => t("dash_history_range", "History"), fallback: "24h",
                options: [
                    { value: "6h", label: () => t("dash_range_6h", "Last 6 hours") },
                    { value: "24h", label: () => t("dash_range_24h", "Last 24 hours") },
                    { value: "7d", label: () => t("dash_range_7d", "Last 7 days") },
                ],
            },
        ],
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const settings = config.settings || {};
            const zone = D.zoneName(settings.zone_id);
            const rangeKey = RANGE_HOURS[settings.range] ? settings.range : "24h";
            const rangeLabel = { "6h": t("dash_range_6h", "Last 6 hours"), "24h": t("dash_range_24h", "Last 24 hours"), "7d": t("dash_range_7d", "Last 7 days") }[rangeKey];

            // Picked sensors in their order, or the zone's first eight.
            const picked = Array.isArray(settings.sensor_ids) && settings.sensor_ids.length ? settings.sensor_ids.map(Number) : null;
            const byId = new Map(P.sensorList(data).map((s) => [s.id, s]));
            const sensors = (picked ? picked.map((id) => byId.get(id)).filter(Boolean) : P.sensorList(data, zone || null)).slice(0, MAX_LINES);
            const ids = sensors.map((s) => s.id);

            const wrap = el("div", "dash-graph-widget");
            const heading = `${t("dash_widget_graph", "Sensor graph")}${zone ? ` · ${zone}` : ""} · ${rangeLabel}`;
            wrap.appendChild(P.groupHeader("fa-chart-line", heading, ids.length ? `/graph/${ids.join(",")}` : "/sensors", t("dash_view_graphs", "View graphs")));
            const card = el("div", "dash-graph-card");
            const canvas = document.createElement("canvas");
            canvas.setAttribute("role", "img");
            canvas.setAttribute("aria-label", `${heading}: ${sensors.map((s) => s.name).join(", ")}`);
            card.appendChild(canvas);
            wrap.appendChild(card);
            widgetEl.appendChild(wrap);

            if (!sensors.length) {
                card.replaceChildren(D.notice(t("dash_no_sensors_here", "No sensors to show.")));
                return { update() {} };
            }

            let chart = null;
            let lines = {};
            let timer = null;
            let gone = false;

            function draw() {
                if (chart) chart.destroy();
                const text = IsleyTheme.color("--chart-text");
                const gridColor = IsleyTheme.color("--chart-grid");
                // One y axis per unit: the first on the left, the next on
                // the right, any more share the right side.
                const units = [...new Set(sensors.map((s) => s.unit || ""))];
                const axisOf = (unit) => `y${Math.min(units.indexOf(unit), 1)}`;
                const scales = {
                    x: {
                        type: "time",
                        time: { unit: rangeKey === "7d" ? "day" : "hour" },
                        ticks: { color: text, maxRotation: 0, autoSkip: true, autoSkipPadding: 12 },
                        grid: { color: gridColor },
                    },
                };
                units.slice(0, 2).forEach((unit, i) => {
                    scales[`y${i}`] = {
                        position: i ? "right" : "left",
                        title: { display: !!unit, text: units.length > 2 && i ? units.slice(1).join(", ") : unit, color: text },
                        ticks: { color: text },
                        grid: { color: gridColor, drawOnChartArea: i === 0 },
                    };
                });
                chart = new Chart(canvas, {
                    type: "line",
                    data: {
                        datasets: sensors.map((s, i) => {
                            const color = IsleyTheme.color(`--chart-${(i % SERIES) + 1}`);
                            return {
                                label: `${s.name}${s.unit ? ` (${s.unit})` : ""}`,
                                data: (lines[s.id] || []).map(([x, y]) => ({ x, y })),
                                yAxisID: axisOf(s.unit || ""),
                                borderColor: color,
                                backgroundColor: color,
                                borderWidth: 2,
                                pointRadius: 0,
                                tension: 0.25,
                            };
                        }),
                    },
                    options: {
                        responsive: true,
                        maintainAspectRatio: false,
                        animation: false,
                        interaction: { mode: "index", intersect: false },
                        plugins: { legend: { labels: { color: text, usePointStyle: true, boxWidth: 8 } } },
                        scales,
                    },
                });
            }

            async function load() {
                try {
                    await loadChart();
                    const resp = await fetch(`/sensors/sparklines?ids=${ids.join(",")}&hours=${RANGE_HOURS[rangeKey]}&points=${POINTS}`);
                    if (!resp.ok) throw new Error(resp.statusText);
                    lines = (await resp.json()).sensors || {};
                    if (!gone) draw();
                } catch (e) {
                    if (!gone && !chart) card.replaceChildren(D.notice(t("dash_graph_failed", "Couldn't load the graph.")));
                }
            }

            const repaint = () => { if (chart) draw(); };
            document.addEventListener("isley:themechange", repaint);
            load();
            timer = setInterval(load, REFRESH);

            return {
                update() {},   // the graph refetches on its own timer
                destroy() {
                    gone = true;
                    clearInterval(timer);
                    document.removeEventListener("isley:themechange", repaint);
                    if (chart) chart.destroy();
                },
            };
        },
    });
})();
