/*
 * dashboard/widget-attention.js — what needs doing: plants not watered or
 * fed for the number of days in Settings (or the widget's own), and plants whose estimated harvest
 * is within a week or already past. Most urgent first; redrawn from the
 * dashboard's plant data after every poll.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const P = D.parts;
    const { t, el } = D;

    const HARVEST_SOON_DAYS = 7;
    const DAY_CHOICES = ["1", "2", "3", "4", "5", "6", "7", "10", "14"];
    // The first choice, saved as nothing, follows the limit in Settings.
    const dayOptions = (shared) => [
        { value: "", label: () => t("dash_attn_days_shared", "As in Settings ({n} days)").replace("{n}", shared) },
        ...DAY_CHOICES.map((n) => ({ value: n, label: () => t("dash_n_days", "{n} days").replace("{n}", n) })),
    ];

    // The estimated harvest day, or null (Go's zero time means unknown).
    function harvestDay(p) {
        const day = p.est_harvest_date ? IsleyTime.dayOf(p.est_harvest_date) : "";
        return day && !day.startsWith("0001") ? day : null;
    }

    // Whole days from one "YYYY-MM-DD" to another.
    const daysBetween = (from, to) => Math.round((IsleyCalendar.parseDay(to) - IsleyCalendar.parseDay(from)) / 86400000);

    function items(plants, waterDays, feedDays) {
        const today = IsleyTime.today();
        const out = [];
        for (const p of plants) {
            const water = p.days_since_last_watering ?? 0;
            const feed = p.days_since_last_feeding ?? 0;
            if (water >= waterDays) {
                out.push({ p, urgency: water - waterDays + 1, icon: "fa-droplet", cls: water > waterDays ? "dash-ind-alert" : "dash-ind-warn",
                    text: t("dash_attn_water", "{n} days since watering").replace("{n}", water) });
            }
            if (feed >= feedDays) {
                out.push({ p, urgency: feed - feedDays + 0.5, icon: "fa-flask", cls: feed > feedDays ? "dash-ind-alert" : "dash-ind-warn",
                    text: t("dash_attn_feed", "{n} days since feeding").replace("{n}", feed) });
            }
            const harvest = harvestDay(p);
            // Only growing plants: in flower, or an autoflower (counted from its start).
            const growing = (p.status || "").toLowerCase() === "flower" || p.autoflower;
            if (harvest && growing) {
                const left = daysBetween(today, harvest);
                if (left <= HARVEST_SOON_DAYS) {
                    const date = IsleyTime.formatDate(harvest, { month: "short", day: "numeric" });
                    out.push({
                        p, urgency: left < 0 ? 10 - left : 1 + (HARVEST_SOON_DAYS - left) / 10, icon: "fa-scissors",
                        cls: left < 0 ? "dash-ind-alert" : "dash-ind-warn",
                        text: left < 0
                            ? t("dash_attn_harvest_late", "Estimated harvest {date}, {n} days ago").replace("{date}", date).replace("{n}", -left)
                            : left === 0
                                ? t("dash_attn_harvest_today", "Estimated harvest today")
                                : t("dash_attn_harvest_soon", "Estimated harvest {date}, in {n} days").replace("{date}", date).replace("{n}", left),
                    });
                }
            }
        }
        return out.sort((a, b) => b.urgency - a.urgency);
    }

    D.register("attention", {
        title: () => t("dash_widget_attention", "Needs attention"),
        description: () => t("dash_widget_attention_desc", "Plants overdue for water or feed, and harvests due within a week."),
        icon: "fa-bell",
        settings: [
            { key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") },
            { key: "water_days", kind: "select", label: () => t("dash_attn_water_after", "Water after"), fallback: "", options: dayOptions(IsleyCare.waterDays) },
            { key: "feed_days", kind: "select", label: () => t("dash_attn_feed_after", "Feed after"), fallback: "", options: dayOptions(IsleyCare.feedDays) },
        ],
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const settings = config.settings || {};
            const zone = D.zoneName(settings.zone_id);
            const waterDays = Number(DAY_CHOICES.includes(settings.water_days) ? settings.water_days : IsleyCare.waterDays);
            const feedDays = Number(DAY_CHOICES.includes(settings.feed_days) ? settings.feed_days : IsleyCare.feedDays);

            const wrap = el("div", "dash-attention-widget");
            wrap.appendChild(P.groupHeader("fa-bell", t("dash_widget_attention", "Needs attention") + (zone ? ` · ${zone}` : ""),
                "/plants", t("dash_view_all", "View all")));
            const body = el("div");
            wrap.appendChild(body);
            widgetEl.appendChild(wrap);

            function render(next) {
                const plants = next.plants.filter((p) => !zone || (p.zone_name || "Unassigned") === zone);
                const list = items(plants, waterDays, feedDays);
                if (!list.length) {
                    body.innerHTML = `<div class="dash-attention-clear"><i class="fa-solid fa-circle-check" aria-hidden="true"></i> ${esc(t("dash_attn_clear", "Nothing needs attention."))}</div>`;
                    return;
                }
                body.innerHTML = `<ul class="dash-attention-list">${list.map((it) => `<li>
                    <i class="fa-solid ${it.icon} ${it.cls} fa-fw" aria-hidden="true"></i>
                    <a href="/plant/${it.p.id}" class="dash-compact-name">${esc(it.p.name)}</a>
                    <span class="${it.cls}">${esc(it.text)}</span>
                </li>`).join("")}</ul>`;
            }
            render(data);
            return { update: render };
        },
    });
})();
