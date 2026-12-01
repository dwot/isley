/*
 * dashboard/widget-activity.js — the latest entries in the activity log
 * (5, 10 or 20; all zones or one), as a list or a table. Refetched after
 * every dashboard poll. Coloured like the calendar.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const P = D.parts;
    const { t, el } = D;

    const dot = (a) => `<span class="cal-dot" style="--cal-color:${IsleyCalendar.typeColor(a.activity_id)}"></span>`;
    const when = (a) => IsleyTime.formatDateTime(a.date, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });

    function list(entries) {
        return `<ul class="dash-activity-list">${entries.map((a) => `<li>
                <span class="dash-activity-marker">${dot(a)}</span>
                <div class="dash-activity-main">
                    <div><strong>${esc(a.activity_name)}</strong> · <a href="/plant/${a.plant_id}">${esc(a.plant_name)}</a>
                        <span class="dash-activity-when">${esc(when(a))}</span></div>
                    ${a.note ? `<div class="dash-activity-note">${esc(a.note)}</div>` : ""}
                </div>
            </li>`).join("")}</ul>`;
    }

    function table(entries) {
        return `<div class="dash-table-wrap"><table class="table table-sm align-middle dash-table">
            <thead><tr>
                <th scope="col">${esc(t("title_date", "Date"))}</th>
                <th scope="col">${esc(t("title_plant", "Plant"))}</th>
                <th scope="col">${esc(t("title_activity", "Activity"))}</th>
                <th scope="col" class="d-none d-md-table-cell">${esc(t("title_note", "Note"))}</th>
            </tr></thead>
            <tbody>${entries.map((a) => `<tr>
                <td class="text-nowrap text-muted small">${esc(when(a))}</td>
                <td><a href="/plant/${a.plant_id}" class="dash-table-link">${esc(a.plant_name)}</a></td>
                <td class="text-nowrap">${dot(a)} ${esc(a.activity_name)}</td>
                <td class="d-none d-md-table-cell text-muted small dash-table-note">${esc(a.note || "")}</td>
            </tr>`).join("")}</tbody>
        </table></div>`;
    }

    D.register("activity", {
        title: () => t("dash_widget_activity", "Recent activity"),
        description: () => t("dash_widget_activity_desc", "The latest entries in the activity log: waterings, feedings, notes."),
        icon: "fa-clock-rotate-left",
        variants: [
            { id: "list", label: () => t("dash_variant_list", "List"), icon: "fa-list-ul" },
            { id: "table", label: () => t("dash_variant_table", "Table"), icon: "fa-table-list" },
        ],
        settings: [
            { key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") },
            {
                key: "count", kind: "select", label: () => t("dash_show_count", "Show"), fallback: "10",
                options: ["5", "10", "20"].map((n) => ({ value: n, label: () => t("dash_latest_n", "Latest {n}").replace("{n}", n) })),
            },
        ],
        create(widgetEl, config) {
            const variant = config.variant || "list";
            const settings = config.settings || {};
            const zone = D.zoneName(settings.zone_id);
            const count = ["5", "10", "20"].includes(settings.count) ? settings.count : "10";

            const wrap = el("div", "dash-activity-widget");
            wrap.appendChild(P.groupHeader("fa-clock-rotate-left",
                t("dash_widget_activity", "Recent activity") + (zone ? ` · ${zone}` : ""),
                "/activities?view=list", t("dash_open_log", "Open log")));
            const body = el("div");
            wrap.appendChild(body);
            widgetEl.appendChild(wrap);

            let shown = "";
            async function load() {
                const params = new URLSearchParams({ page: "1", page_size: count });
                if (settings.zone_id) params.set("zone_id", settings.zone_id);
                try {
                    const resp = await fetch(`/activities/list?${params}`);
                    if (!resp.ok) throw new Error(resp.statusText);
                    const entries = (await resp.json()).entries || [];
                    const key = JSON.stringify(entries.map((a) => [a.id, a.date, a.note, a.activity_id]));
                    if (key === shown) return;   // nothing new: leave the DOM alone
                    shown = key;
                    if (!entries.length) body.replaceChildren(D.notice(t("dash_activity_empty", "Nothing logged yet.")));
                    else body.innerHTML = variant === "table" ? table(entries) : list(entries);
                } catch (e) {
                    if (!shown) body.replaceChildren(D.notice(t("activity_log_load_failed", "Failed to load activities.")));
                }
            }
            load();
            return { update: load };
        },
    });
})();
