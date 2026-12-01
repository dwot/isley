/*
 * dashboard/widget-plants.js — the living plants, all or one zone's, as
 * cards (the standard dashboard's), a table, or a compact list.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const P = D.parts;
    const { t, el, statusLabel } = D;

    const age = (p) => `${t("title_week", "Wk")} ${p.current_week} / ${t("title_day", "Day")} ${p.current_day}`;
    const stage = (p) => {
        const status = (p.status || "").toLowerCase();
        return `<span class="dash-pc-status dash-status-${status || "default"}">${esc(statusLabel(status) || p.status || "")}</span>`;
    };
    const indicators = (p) => {
        const water = p.days_since_last_watering ?? 0;
        const feed = p.days_since_last_feeding ?? 0;
        return `<span class="dash-pc-ind ${P.waterClass(water)}" title="${esc(t("dash_days_since_water", "Days since watering"))}"><i class="fa-solid fa-droplet"></i> ${water}d</span>
                <span class="dash-pc-ind ${P.feedClass(feed)}" title="${esc(t("dash_days_since_feed", "Days since feeding"))}"><i class="fa-solid fa-flask"></i> ${feed}d</span>`;
    };

    function table(plants, showZone) {
        return `<div class="dash-table-wrap"><table class="table table-sm table-hover align-middle dash-table">
            <thead><tr>
                <th scope="col">${esc(t("title_plant", "Plant"))}</th>
                <th scope="col" class="d-none d-md-table-cell">${esc(t("title_strain", "Strain"))}</th>
                ${showZone ? `<th scope="col" class="d-none d-lg-table-cell">${esc(t("title_zone", "Zone"))}</th>` : ""}
                <th scope="col">${esc(t("title_status", "Status"))}</th>
                <th scope="col" class="d-none d-sm-table-cell">${esc(t("dash_age", "Age"))}</th>
                <th scope="col" class="text-end">${esc(t("dash_water_feed", "Water / feed"))}</th>
            </tr></thead>
            <tbody>${plants.map((p) => `<tr data-href="/plant/${p.id}">
                <td><a href="/plant/${p.id}" class="dash-table-link">${esc(p.name)}</a></td>
                <td class="d-none d-md-table-cell text-muted">${esc(p.strain_name || "")}</td>
                ${showZone ? `<td class="d-none d-lg-table-cell text-muted">${esc(p.zone_name || "")}</td>` : ""}
                <td>${stage(p)}</td>
                <td class="d-none d-sm-table-cell text-muted small">${esc(age(p))}</td>
                <td class="text-end text-nowrap dash-table-inds">${indicators(p)}</td>
            </tr>`).join("")}</tbody>
        </table></div>`;
    }

    function compact(plants) {
        return `<ul class="dash-compact-list">${plants.map((p) => `<li>
                <a href="/plant/${p.id}" class="dash-compact-name">${esc(p.name)}</a>
                ${stage(p)}
                <span class="dash-compact-meta">${esc(age(p))}</span>
                <span class="dash-compact-inds">${indicators(p)}</span>
            </li>`).join("")}</ul>`;
    }

    D.register("plants", {
        title: () => t("dash_widget_plants", "Plants"),
        description: () => t("dash_widget_plants_desc", "Living plants with their stage, age and days since watering and feeding."),
        icon: "fa-cannabis",
        variants: [
            { id: "cards", label: () => t("dash_variant_cards", "Cards"), icon: "fa-grip" },
            { id: "table", label: () => t("dash_variant_table", "Table"), icon: "fa-table-list" },
            { id: "compact", label: () => t("dash_variant_compact", "Compact list"), icon: "fa-list" },
        ],
        settings: [{ key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") }],
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const variant = config.variant || "cards";
            const zoneId = config.settings?.zone_id;
            const zone = D.zoneName(zoneId);

            const wrap = el("div", "dash-plants-widget");
            const title = t("title_plants", "Plants") + (zone ? ` · ${zone}` : "");
            wrap.appendChild(P.groupHeader("fa-cannabis", title, "/plants", t("dash_view_all", "View all")));
            const body = el("div");
            wrap.appendChild(body);
            widgetEl.appendChild(wrap);

            let shownIds = "";
            function render(next) {
                if (zoneId && !zone) {
                    body.replaceChildren(D.notice(t("dash_zone_missing", "The zone this widget showed no longer exists.")));
                    return;
                }
                const plants = next.plants.filter((p) => !zone || (p.zone_name || "Unassigned") === zone);
                const ids = plants.map((p) => p.id).join(",");
                if (!plants.length) {
                    body.replaceChildren(D.notice(t("dash_no_plants_here", "No living plants here.")));
                } else if (variant === "cards") {
                    // Cards update in place; redraw only when the plants change.
                    if (ids === shownIds) {
                        P.updateCards(body, next);
                    } else {
                        const grid = el("div", "dash-top-grid");
                        const linked = P.linkedByPlant(next);
                        for (const p of plants) grid.appendChild(P.plantCard(p, linked[p.name] || []));
                        body.replaceChildren(grid);
                    }
                } else {
                    body.innerHTML = variant === "table" ? table(plants, !zone) : compact(plants);
                }
                shownIds = ids;
            }
            render(data);

            // A table row opens its plant (the name is also a real link).
            body.addEventListener("click", (e) => {
                const row = e.target.closest("tr[data-href]");
                if (row && !e.target.closest("a")) window.location.href = row.dataset.href;
            });
            return { update: render };
        },
    });
})();
