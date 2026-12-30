/*
 * dashboard/widget-summary.js — the summary bar: active plants, in flower
 * (or the commonest stage), need water, active sensors.
 */
(function () {
    "use strict";
    const { t, el, statusLabel, flash } = IsleyDashboard;

    function stats(data) {
        const plants = data.plants;
        const zones = data.zones();
        let sensors = 0;
        for (const z of Object.values(zones)) {
            for (const devSensors of Object.values(z.sensors)) sensors += devSensors.length;
        }
        const inFlower = plants.filter((p) => (p.status || "").toLowerCase() === "flower");
        return {
            plants: plants.length,
            zones: Object.keys(zones).length,
            inFlower,
            needWater: plants.filter((p) => IsleyCare.waterLevel(p.days_since_last_watering) !== "ok").length,
            sensors,
        };
    }

    function card(label, value, sub, warn) {
        return `<div class="dash-summary-stat">
            <span class="dash-summary-label">${esc(label)}</span>
            <span class="dash-summary-value${warn ? " dash-summary-value--warn" : ""}">${value}</span>
            ${sub ? `<span class="dash-summary-sub">${esc(sub)}</span>` : ""}
        </div>`;
    }

    function render(box, data) {
        const s = stats(data);
        let html = card(t("dash_active_plants", "Active Plants"), s.plants,
            `${t("dash_across_zones", "across")} ${s.zones} ${t("dash_zones", "zones")}`);

        if (s.inFlower.length > 0) {
            const avg = Math.round(s.inFlower.reduce((sum, p) => sum + (p.flowering_days || 0), 0) / s.inFlower.length);
            html += card(t("dash_in_flower", "In Flower"), s.inFlower.length,
                `${t("dash_avg_days", "avg")} ${avg} ${t("dash_days", "days")}`);
        } else {
            const counts = {};
            data.plants.forEach((p) => {
                const status = (p.status || "unknown").toLowerCase();
                counts[status] = (counts[status] || 0) + 1;
            });
            const dominant = Object.entries(counts).sort((a, b) => b[1] - a[1])[0];
            if (dominant) {
                html += card(statusLabel(dominant[0]) || dominant[0], dominant[1],
                    s.plants > dominant[1] ? `of ${s.plants} plants` : "");
            }
        }

        if (s.needWater > 0) {
            html += card(t("dash_need_water", "Need Water"), s.needWater,
                t("dash_last_watered", "last watered {n}+ days ago").replace("{n}", IsleyCare.waterDays), true);
        }

        html += card(t("dash_active_sensors", "Active Sensors"), s.sensors, "");
        box.innerHTML = html;
    }

    // After a poll, change the numbers in place (the tiles themselves are
    // drawn once, so the bar doesn't jump).
    function update(box, data) {
        const s = stats(data);
        const values = {
            [t("dash_active_plants", "Active Plants")]: s.plants,
            [t("dash_in_flower", "In Flower")]: s.inFlower.length,
            [t("dash_need_water", "Need Water")]: s.needWater,
            [t("dash_active_sensors", "Active Sensors")]: s.sensors,
        };
        box.querySelectorAll(".dash-summary-stat").forEach((stat) => {
            const label = stat.querySelector(".dash-summary-label");
            const value = stat.querySelector(".dash-summary-value");
            if (!label || !value || !(label.textContent in values)) return;
            const next = String(values[label.textContent]);
            if (value.textContent !== next) {
                value.textContent = next;
                flash(stat, "dash-updated");
            }
        });
    }

    IsleyDashboard.register("summary", {
        title: () => t("dash_widget_summary", "Summary"),
        description: () => t("dash_widget_summary_desc", "Active plants, plants in flower, plants that need water, active sensors."),
        icon: "fa-gauge-high",
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const box = el("div", "dash-summary");
            widgetEl.appendChild(box);
            render(box, data);
            return { update: (next) => update(box, next) };
        },
    });
})();
