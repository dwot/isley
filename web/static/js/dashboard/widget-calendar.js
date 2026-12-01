/*
 * dashboard/widget-calendar.js — a compact month (isley-calendar.js) with
 * the selected day's entries beside it. The Activities page has the full
 * calendar; the link opens it on the selected day. The widget folds away,
 * remembered per browser.
 */
(function () {
    "use strict";
    const { t, el } = IsleyDashboard;
    let count = 0;

    IsleyDashboard.register("calendar", {
        title: () => t("calendar_title", "Calendar"),
        description: () => t("dash_widget_calendar_desc", "A month of activities, stage changes, starts and harvests, with the chosen day's entries."),
        icon: "fa-calendar-days",
        settings: [{ key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") }],
        create(widgetEl, config) {
            const uid = `dashCal${++count}`;
            // The first calendar keeps the key it had before widgets, so a
            // fold set then still holds.
            const storageKey = config.id === "calendar" ? "dashCalendarCollapsed" : `dashCalendarCollapsed.${config.id}`;

            const section = el("section", "dash-calendar");
            section.setAttribute("aria-labelledby", `${uid}Title`);
            section.innerHTML = `
                <div class="dash-group-header">
                    <button type="button" class="dash-group-title dash-calendar-toggle" aria-expanded="true" aria-controls="${uid}Body">
                        <i class="fa-solid fa-calendar-days" aria-hidden="true"></i>
                        <span id="${uid}Title">${esc(t("calendar_title", "Calendar"))}</span>
                        <i class="fa-solid fa-chevron-down dash-calendar-chevron" aria-hidden="true"></i>
                    </button>
                    <a href="/activities?view=calendar" class="dash-group-link">${esc(t("calendar_open", "Open calendar"))} <i class="fa-solid fa-arrow-right" aria-hidden="true"></i></a>
                </div>
                <div id="${uid}Body" class="dash-calendar-body">
                    <div class="dash-calendar-grid"></div>
                    <div class="dash-calendar-day" aria-live="polite"></div>
                </div>`;
            widgetEl.appendChild(section);

            const body = section.querySelector(".dash-calendar-body");
            const toggle = section.querySelector(".dash-calendar-toggle");
            const openLink = section.querySelector(".dash-group-link");
            const dayPanel = section.querySelector(".dash-calendar-day");

            let calendar = null;
            function start() {
                if (calendar) return;
                calendar = new IsleyCalendar(section.querySelector(".dash-calendar-grid"), {
                    compact: true,
                    filters: () => ({ zone_id: config.settings?.zone_id || "" }),
                    onSelect: (day, events, failed) => {
                        openLink.href = `/activities?view=calendar&day=${day}`;
                        if (config.settings?.zone_id) openLink.href += `&zone_id=${config.settings.zone_id}`;
                        IsleyCalendar.renderDay(dayPanel, day, events, { failed });
                    },
                });
            }

            function setCollapsed(collapsed) {
                body.hidden = collapsed;
                section.classList.toggle("is-collapsed", collapsed);
                toggle.setAttribute("aria-expanded", collapsed ? "false" : "true");
                if (!collapsed) start();
            }

            let collapsed = false;
            try { collapsed = localStorage.getItem(storageKey) === "1"; } catch (e) { /* storage blocked */ }
            setCollapsed(collapsed);

            toggle.addEventListener("click", () => {
                collapsed = !collapsed;
                try { localStorage.setItem(storageKey, collapsed ? "1" : "0"); } catch (e) { /* storage blocked */ }
                setCollapsed(collapsed);
            });

            // The calendar loads its own events; a poll doesn't touch it.
            return { update() {} };
        },
    });
})();
