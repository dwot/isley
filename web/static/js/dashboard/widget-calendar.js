/*
 * dashboard/widget-calendar.js — the activity calendar on the dashboard,
 * in three looks:
 *   month   a compact month (isley-calendar.js) with the chosen day's entries
 *   week    one week as a strip of days, with the chosen day's entries below
 *   agenda  the last seven days' entries, newest day first
 * The Activities page has the full calendar; the link opens it on the
 * chosen day. The widget folds away, remembered per browser.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const { t, el } = D;
    let count = 0;

    const AGENDA_DAYS = 7;
    const lang = () => document.documentElement.lang || "en";

    function weekOf(day) {
        const d = IsleyCalendar.parseDay(day);
        const back = (d.getUTCDay() - IsleyCalendar.weekStart() + 7) % 7;
        return IsleyCalendar.addDays(day, -back);
    }

    // month: the compact month grid.
    function month(grid, dayPanel, config, onDay) {
        new IsleyCalendar(grid, {
            compact: true,
            filters: () => ({ zone_id: config.settings?.zone_id || "" }),
            onSelect: (day, events, failed) => {
                onDay(day);
                IsleyCalendar.renderDay(dayPanel, day, events, { failed });
            },
        });
    }

    // week: seven days in a row, with previous/next week.
    function week(grid, dayPanel, config, onDay) {
        let selected = IsleyTime.today();
        let start = weekOf(selected);
        let byDay = new Map();
        let failed = false;

        grid.classList.add("dash-week");
        async function load() {
            try {
                byDay = await IsleyCalendar.fetchEvents(start, IsleyCalendar.addDays(start, 6), { zone_id: config.settings?.zone_id || "" });
                failed = false;
            } catch (e) {
                byDay = new Map();
                failed = true;
            }
            render();
        }
        function render() {
            const fmtShort = new Intl.DateTimeFormat(lang(), { month: "short", day: "numeric", timeZone: "UTC" });
            const fmtDow = new Intl.DateTimeFormat(lang(), { weekday: "short", timeZone: "UTC" });
            const fmtLong = new Intl.DateTimeFormat(lang(), { dateStyle: "full", timeZone: "UTC" });
            const end = IsleyCalendar.addDays(start, 6);
            const today = IsleyTime.today();
            const days = Array.from({ length: 7 }, (_, i) => IsleyCalendar.addDays(start, i));
            grid.innerHTML = `
                <div class="cal-head">
                    <button type="button" class="cal-nav" data-step="-7" aria-label="${esc(t("calendar_prev_week", "Previous week"))}"><i class="fa-solid fa-chevron-left" aria-hidden="true"></i></button>
                    <h2 class="cal-title dash-week-title">${esc(fmtShort.format(IsleyCalendar.parseDay(start)))} – ${esc(fmtShort.format(IsleyCalendar.parseDay(end)))}</h2>
                    <button type="button" class="cal-nav" data-step="7" aria-label="${esc(t("calendar_next_week", "Next week"))}"><i class="fa-solid fa-chevron-right" aria-hidden="true"></i></button>
                </div>
                <div class="dash-week-days">${days.map((day) => {
                    const events = byDay.get(day) || [];
                    const cls = ["cal-day", "dash-week-day"];
                    if (day === today) cls.push("is-today");
                    if (day === selected) cls.push("is-selected");
                    if (events.length) cls.push("has-events");
                    return `<button type="button" class="${cls.join(" ")}" data-day="${day}" aria-pressed="${day === selected}"
                            aria-label="${esc(fmtLong.format(IsleyCalendar.parseDay(day)))}${events.length ? ", " + esc(t("calendar_entries", "{n} entries").replace("{n}", events.length)) : ""}">
                        <span class="dash-week-dow">${esc(fmtDow.format(IsleyCalendar.parseDay(day)))}</span>
                        <span class="cal-num">${Number(day.slice(8))}</span>
                        <span class="cal-marks" aria-hidden="true">${IsleyCalendar.markers(events)}</span>
                    </button>`;
                }).join("")}</div>`;
            onDay(selected);
            IsleyCalendar.renderDay(dayPanel, selected, byDay.get(selected) || [], { failed });
        }
        document.addEventListener("isley:suggestions-changed", load);
        grid.addEventListener("click", (e) => {
            const nav = e.target.closest("[data-step]");
            if (nav) {
                start = IsleyCalendar.addDays(start, Number(nav.dataset.step));
                selected = IsleyCalendar.addDays(selected, Number(nav.dataset.step));
                load();
                return;
            }
            const cell = e.target.closest("[data-day]");
            if (cell) {
                selected = cell.dataset.day;
                render();
            }
        });
        load();
    }

    // agenda: the last AGENDA_DAYS days with entries, newest first.
    function agenda(grid, config, onDay) {
        grid.classList.add("dash-agenda");
        const today = IsleyTime.today();
        const from = IsleyCalendar.addDays(today, -(AGENDA_DAYS - 1));
        onDay(today);
        const load = () => IsleyCalendar.fetchEvents(from, today, { zone_id: config.settings?.zone_id || "" }).then((byDay) => {
            const days = [...byDay.keys()].sort().reverse();
            if (!days.length) {
                grid.replaceChildren(D.notice(t("dash_agenda_empty", "Nothing logged in the last seven days.")));
                return;
            }
            grid.replaceChildren(...days.map((day) => {
                const box = el("div", "dash-agenda-day");
                IsleyCalendar.renderDay(box, day, byDay.get(day));
                return box;
            }));
        }).catch(() => {
            grid.replaceChildren(D.notice(t("calendar_load_failed", "Failed to load the calendar.")));
        });
        load();
        document.addEventListener("isley:suggestions-changed", load);
    }

    D.register("calendar", {
        title: () => t("calendar_title", "Calendar"),
        description: () => t("dash_widget_calendar_desc", "A month of activities, stage changes, starts and harvests, with the chosen day's entries."),
        icon: "fa-calendar-days",
        variants: [
            { id: "month", label: () => t("dash_variant_month", "Month"), icon: "fa-calendar-days" },
            { id: "week", label: () => t("dash_variant_week", "Week"), icon: "fa-calendar-week" },
            { id: "agenda", label: () => t("dash_variant_agenda", "Last 7 days"), icon: "fa-list-ul" },
        ],
        settings: [{ key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") }],
        create(widgetEl, config) {
            const variant = config.variant || "month";
            const uid = `dashCal${++count}`;
            // The first calendar keeps the key it had before widgets, so a
            // fold set then still holds.
            const storageKey = config.id === "calendar" ? "dashCalendarCollapsed" : `dashCalendarCollapsed.${config.id}`;
            const zone = D.zoneName(config.settings?.zone_id);
            const heading = t("calendar_title", "Calendar") + (zone ? ` · ${zone}` : "");

            const section = el("section", `dash-calendar dash-calendar--${variant}`);
            section.setAttribute("aria-labelledby", `${uid}Title`);
            section.innerHTML = `
                <div class="dash-group-header">
                    <button type="button" class="dash-group-title dash-calendar-toggle" aria-expanded="true" aria-controls="${uid}Body">
                        <i class="fa-solid fa-calendar-days" aria-hidden="true"></i>
                        <span id="${uid}Title">${esc(heading)}</span>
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
            const grid = section.querySelector(".dash-calendar-grid");
            const dayPanel = section.querySelector(".dash-calendar-day");
            if (variant === "agenda") dayPanel.remove();

            const onDay = (day) => {
                openLink.href = `/activities?view=calendar&day=${day}` +
                    (config.settings?.zone_id ? `&zone_id=${config.settings.zone_id}` : "");
            };

            let started = false;
            function start() {
                if (started) return;
                started = true;
                if (variant === "week") week(grid, dayPanel, config, onDay);
                else if (variant === "agenda") agenda(grid, config, onDay);
                else month(grid, dayPanel, config, onDay);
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
