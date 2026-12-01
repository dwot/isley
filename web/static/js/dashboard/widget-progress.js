/*
 * dashboard/widget-progress.js — how far along each living plant is, as
 * bars or a table. A plant with a known cycle (the strain's cycle days)
 * gets a bar: an autoflower counts from its start day, a photoperiod from
 * its first day of flower. Others show their stage and week. Soonest
 * harvest first.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const P = D.parts;
    const { t, el, statusLabel } = D;

    function harvestDay(p) {
        const day = p.est_harvest_date ? IsleyTime.dayOf(p.est_harvest_date) : "";
        return day && !day.startsWith("0001") ? day : null;
    }

    // { done, of, pct, label } for a plant on a known cycle, else null.
    function progressOf(p) {
        const cycle = p.cycle_time || 0;
        if (cycle <= 0) return null;
        const flowering = (p.status || "").toLowerCase() === "flower";
        let done;
        let label;
        if (p.autoflower) {
            done = p.current_day || 0;
            label = t("dash_progress_auto", "Day {n} of {of}");
        } else if (flowering) {
            done = p.flowering_days || 0;
            label = t("dash_progress_flower", "Flower day {n} of {of}");
        } else {
            return null;
        }
        return { done, of: cycle, pct: Math.min(100, Math.round((done / cycle) * 100)), label: label.replace("{n}", done).replace("{of}", cycle) };
    }

    const stage = (p) => {
        const status = (p.status || "").toLowerCase();
        return `<span class="dash-pc-status dash-status-${status || "default"}">${esc(statusLabel(status) || p.status || "")}</span>`;
    };
    const harvestText = (p) => {
        const day = harvestDay(p);
        return day ? `≈ ${IsleyTime.formatDate(day, { month: "short", day: "numeric" })}` : "";
    };

    function sorted(plants) {
        // Soonest estimated harvest first; plants with none after, by name.
        return plants.slice().sort((a, b) => {
            const ha = harvestDay(a) || "9999";
            const hb = harvestDay(b) || "9999";
            return ha === hb ? a.name.localeCompare(b.name) : ha < hb ? -1 : 1;
        });
    }

    function bars(plants) {
        return `<ul class="dash-progress-list">${plants.map((p) => {
            const pr = progressOf(p);
            const week = `${t("title_week", "Week")} ${p.current_week}`;
            return `<li>
                <div class="dash-progress-top">
                    <a href="/plant/${p.id}" class="dash-compact-name">${esc(p.name)}</a>
                    ${stage(p)}
                    <span class="dash-progress-harvest">${esc(harvestText(p))}</span>
                </div>
                ${pr ? `<div class="dash-progress-bar" role="progressbar" aria-valuemin="0" aria-valuemax="${pr.of}" aria-valuenow="${Math.min(pr.done, pr.of)}" aria-label="${esc(p.name)}: ${esc(pr.label)}">
                        <span style="width:${pr.pct}%"${pr.done > pr.of ? ' class="is-over"' : ""}></span>
                    </div>
                    <div class="dash-progress-label">${esc(pr.label)} · ${pr.pct}%</div>`
                    : `<div class="dash-progress-label">${esc(week)}${(p.cycle_time || 0) <= 0 ? ` · ${esc(t("dash_progress_no_cycle", "no cycle time on the strain"))}` : ""}</div>`}
            </li>`;
        }).join("")}</ul>`;
    }

    function table(plants) {
        return `<div class="dash-table-wrap"><table class="table table-sm align-middle dash-table">
            <thead><tr>
                <th scope="col">${esc(t("title_plant", "Plant"))}</th>
                <th scope="col">${esc(t("title_status", "Status"))}</th>
                <th scope="col">${esc(t("dash_progress", "Progress"))}</th>
                <th scope="col" class="text-end">${esc(t("dash_est_harvest", "Est. harvest"))}</th>
            </tr></thead>
            <tbody>${plants.map((p) => {
                const pr = progressOf(p);
                return `<tr>
                    <td><a href="/plant/${p.id}" class="dash-table-link">${esc(p.name)}</a></td>
                    <td>${stage(p)}</td>
                    <td class="text-muted small">${pr ? `${esc(pr.label)} · ${pr.pct}%` : `${esc(t("title_week", "Week"))} ${p.current_week}`}</td>
                    <td class="text-end text-nowrap small">${esc(harvestText(p))}</td>
                </tr>`;
            }).join("")}</tbody>
        </table></div>`;
    }

    D.register("progress", {
        title: () => t("dash_widget_progress", "Grow progress"),
        description: () => t("dash_widget_progress_desc", "How far each plant is through its strain's cycle, with the estimated harvest date."),
        icon: "fa-bars-progress",
        variants: [
            { id: "bars", label: () => t("dash_variant_bars", "Bars"), icon: "fa-bars-progress" },
            { id: "table", label: () => t("dash_variant_table", "Table"), icon: "fa-table-list" },
        ],
        settings: [{ key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") }],
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const variant = config.variant || "bars";
            const zone = D.zoneName(config.settings?.zone_id);
            const wrap = el("div", "dash-progress-widget");
            wrap.appendChild(P.groupHeader("fa-bars-progress", t("dash_widget_progress", "Grow progress") + (zone ? ` · ${zone}` : ""),
                "/plants", t("dash_view_all", "View all")));
            const body = el("div");
            wrap.appendChild(body);
            widgetEl.appendChild(wrap);

            let shown = "";
            function render(next) {
                const plants = sorted(next.plants.filter((p) => !zone || (p.zone_name || "Unassigned") === zone));
                const key = JSON.stringify(plants.map((p) => [p.id, p.status, p.current_day, p.flowering_days, p.est_harvest_date]));
                if (key === shown) return;
                shown = key;
                if (!plants.length) body.replaceChildren(D.notice(t("dash_no_plants_here", "No living plants here.")));
                else body.innerHTML = variant === "table" ? table(plants) : bars(plants);
            }
            render(data);
            return { update: render };
        },
    });
})();
