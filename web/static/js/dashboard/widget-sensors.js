/*
 * dashboard/widget-sensors.js — sensors, all of a zone's or a picked set,
 * as tiles (the standard dashboard's), cards with a sparkline of the last
 * 6 h / 24 h / 7 d, or a table. Readings update after every poll; the
 * sparklines refetch every ten minutes.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const P = D.parts;
    const { t, el, trend } = D;

    const RANGE_HOURS = { "6h": 6, "24h": 24, "7d": 168 };
    const SPARK_REFRESH = 10 * 60 * 1000;

    // An SVG line through the points, scaled to fill a 100×30 box.
    function sparkSVG(points) {
        if (!points || points.length < 2) return `<svg class="dash-spark-svg" viewBox="0 0 100 30" aria-hidden="true"></svg>`;
        const xs = points.map((p) => p[0]);
        const ys = points.map((p) => p[1]);
        const [x0, x1] = [Math.min(...xs), Math.max(...xs)];
        let [y0, y1] = [Math.min(...ys), Math.max(...ys)];
        if (y1 - y0 < 1e-9) { y0 -= 1; y1 += 1; }
        const d = points.map((p, i) => {
            const x = ((p[0] - x0) / (x1 - x0 || 1)) * 100;
            const y = 28 - ((p[1] - y0) / (y1 - y0)) * 26;
            return `${i ? "L" : "M"}${x.toFixed(2)},${y.toFixed(2)}`;
        }).join("");
        return `<svg class="dash-spark-svg" viewBox="0 0 100 30" preserveAspectRatio="none" aria-hidden="true">
            <path d="${d}" fill="none" stroke="currentColor" stroke-width="1.5" vector-effect="non-scaling-stroke" stroke-linejoin="round"/>
        </svg>`;
    }

    function sparkCard(s, points, rangeLabel) {
        const tr = trend(s);
        const ys = (points || []).map((p) => p[1]);
        const range = ys.length ? `${P.fmtReading({ value: Math.min(...ys) })}–${P.fmtReading({ value: Math.max(...ys) })}${s.unit || ""}` : "";
        return `<a class="dash-spark-card" href="/graph/${s.id}" data-id="${s.id}">
            <span class="dash-spark-name">${esc(s.name)}</span>
            <span class="dash-spark-value"><span class="dash-sensor-reading">${P.fmtReading(s)}</span><span class="dash-sensor-unit">${esc(s.unit || "")}</span>
                <span class="dash-sensor-trend ${tr.cls}"><i class="fa-solid ${tr.icon}"></i></span></span>
            <span class="dash-spark-line">${sparkSVG(points)}</span>
            <span class="dash-spark-range">${esc(rangeLabel)}${range ? ` · ${esc(range)}` : ""}</span>
        </a>`;
    }

    function table(sensors, showZone) {
        return `<div class="dash-table-wrap"><table class="table table-sm table-hover align-middle dash-table">
            <thead><tr>
                <th scope="col">${esc(t("title_name", "Name"))}</th>
                ${showZone ? `<th scope="col" class="d-none d-md-table-cell">${esc(t("title_zone", "Zone"))}</th>` : ""}
                <th scope="col" class="text-end">${esc(t("dash_reading", "Reading"))}</th>
                <th scope="col" class="text-center">${esc(t("dash_trend", "Trend"))}</th>
            </tr></thead>
            <tbody>${sensors.map((s) => {
                const tr = trend(s);
                return `<tr data-href="/graph/${s.id}">
                    <td><a href="/graph/${s.id}" class="dash-table-link">${esc(s.name)}</a>${s.plant_name ? ` <span class="text-muted small">· ${esc(s.plant_name)}</span>` : ""}</td>
                    ${showZone ? `<td class="d-none d-md-table-cell text-muted">${esc(s.zone_name)}</td>` : ""}
                    <td class="text-end text-nowrap"><strong>${P.fmtReading(s)}</strong> <span class="text-muted small">${esc(s.unit || "")}</span></td>
                    <td class="text-center"><i class="fa-solid ${tr.icon} ${tr.cls}"></i></td>
                </tr>`;
            }).join("")}</tbody>
        </table></div>`;
    }

    D.register("sensors", {
        title: () => t("dash_widget_sensors", "Sensors"),
        description: () => t("dash_widget_sensors_desc", "Sensor readings: all of a zone's, or the ones you pick, with an optional history line."),
        icon: "fa-microchip",
        variants: [
            { id: "chips", label: () => t("dash_variant_tiles", "Tiles"), icon: "fa-grip" },
            { id: "sparkline", label: () => t("dash_variant_sparkline", "With history"), icon: "fa-chart-line" },
            { id: "table", label: () => t("dash_variant_table", "Table"), icon: "fa-table-list" },
        ],
        settings: [
            { key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") },
            { key: "sensor_ids", kind: "sensors" },
            {
                key: "range", kind: "select", label: () => t("dash_history_range", "History"), showFor: ["sparkline"],
                options: [
                    { value: "6h", label: () => t("dash_range_6h", "Last 6 hours") },
                    { value: "24h", label: () => t("dash_range_24h", "Last 24 hours") },
                    { value: "7d", label: () => t("dash_range_7d", "Last 7 days") },
                ],
                fallback: "24h",
            },
        ],
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const variant = config.variant || "chips";
            const settings = config.settings || {};
            const zone = D.zoneName(settings.zone_id);
            const picked = Array.isArray(settings.sensor_ids) && settings.sensor_ids.length ? settings.sensor_ids.map(Number) : null;
            const rangeKey = RANGE_HOURS[settings.range] ? settings.range : "24h";
            const rangeLabel = { "6h": t("dash_range_6h", "Last 6 hours"), "24h": t("dash_range_24h", "Last 24 hours"), "7d": t("dash_range_7d", "Last 7 days") }[rangeKey];

            const choose = (next) => {
                const all = P.sensorList(next, zone || null);
                if (!picked) return all;
                const byId = new Map(P.sensorList(next).map((s) => [s.id, s]));
                return picked.map((id) => byId.get(id)).filter(Boolean);
            };

            const wrap = el("div", "dash-sensors-widget");
            const header = P.groupHeader("fa-microchip", t("title_sensors", "Sensors") + (zone ? ` · ${zone}` : ""), "#", t("dash_view_graphs", "View graphs"));
            const graphLink = header.querySelector("a");
            wrap.appendChild(header);
            const body = el("div");
            wrap.appendChild(body);
            widgetEl.appendChild(wrap);

            let history = {};
            let shownIds = "";
            let timer = null;

            async function loadHistory(ids) {
                if (!ids.length) return;
                try {
                    const resp = await fetch(`/sensors/sparklines?ids=${ids.join(",")}&hours=${RANGE_HOURS[rangeKey]}`);
                    if (!resp.ok) return;
                    history = (await resp.json()).sensors || {};
                    body.querySelectorAll(".dash-spark-card[data-id]").forEach((card) => {
                        const points = history[card.dataset.id];
                        card.querySelector(".dash-spark-line").innerHTML = sparkSVG(points);
                        const ys = (points || []).map((p) => p[1]);
                        const unit = card.querySelector(".dash-sensor-unit")?.textContent || "";
                        card.querySelector(".dash-spark-range").textContent = rangeLabel +
                            (ys.length ? ` · ${P.fmtReading({ value: Math.min(...ys) })}–${P.fmtReading({ value: Math.max(...ys) })}${unit}` : "");
                    });
                } catch (e) { /* keep the old lines */ }
            }

            function render(next) {
                if (settings.zone_id && !zone && !picked) {
                    body.replaceChildren(D.notice(t("dash_zone_missing", "The zone this widget showed no longer exists.")));
                    return;
                }
                const sensors = choose(next);
                const ids = sensors.map((s) => s.id);
                graphLink.href = ids.length ? `/graph/${ids.join(",")}` : "/sensors";
                graphLink.hidden = !ids.length;
                if (!sensors.length) {
                    body.replaceChildren(D.notice(t("dash_no_sensors_here", "No sensors to show.")));
                } else if (variant === "table") {
                    body.innerHTML = table(sensors, !zone);
                } else if (ids.join(",") === shownIds) {
                    P.updateCards(body, next);   // tiles and spark cards share the reading/trend classes
                } else if (variant === "sparkline") {
                    body.innerHTML = `<div class="dash-spark-grid">${sensors.map((s) => sparkCard(s, history[s.id], rangeLabel)).join("")}</div>`;
                    loadHistory(ids);
                } else {
                    const strip = el("div", "dash-sensor-strip");
                    for (const s of sensors) strip.appendChild(P.sensorChip(s));
                    body.replaceChildren(strip);
                }
                shownIds = ids.join(",");
            }
            render(data);

            if (variant === "sparkline") timer = setInterval(() => loadHistory(shownIds ? shownIds.split(",") : []), SPARK_REFRESH);
            body.addEventListener("click", (e) => {
                const row = e.target.closest("tr[data-href]");
                if (row && !e.target.closest("a")) window.location.href = row.dataset.href;
            });
            return {
                update: render,
                destroy() { if (timer) clearInterval(timer); },
            };
        },
    });
})();
