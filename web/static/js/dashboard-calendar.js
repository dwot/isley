// dashboard-calendar.js — the dashboard's calendar widget: a compact month
// (isley-calendar.js) with the selected day's entries beside it. The
// Activities page has the full calendar; the links here open it on the
// same day. The section folds away, and remembers that.
document.addEventListener("DOMContentLoaded", () => {
    const section = document.getElementById("dashCalendar");
    if (!section) return;
    const body = document.getElementById("dashCalendarBody");
    const toggle = section.querySelector(".dash-calendar-toggle");
    const openLink = document.getElementById("dashCalendarLink");
    const dayPanel = document.getElementById("dashCalendarDay");
    const STORAGE_KEY = "dashCalendarCollapsed";

    let calendar = null;
    function start() {
        if (calendar) return;
        calendar = new IsleyCalendar(document.getElementById("dashCalendarGrid"), {
            compact: true,
            onSelect: (day, events, failed) => {
                openLink.href = `/activities?view=calendar&day=${day}`;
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
    try { collapsed = localStorage.getItem(STORAGE_KEY) === "1"; } catch (e) { /* storage blocked */ }
    setCollapsed(collapsed);

    toggle.addEventListener("click", () => {
        collapsed = !collapsed;
        try { localStorage.setItem(STORAGE_KEY, collapsed ? "1" : "0"); } catch (e) { /* storage blocked */ }
        setCollapsed(collapsed);
    });
});
