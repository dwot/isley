// isley-calendar.js — the activity calendar.
//
// A month grid of what happened on each day: activities, stage changes,
// plant starts and harvests, from /activities/calendar. Two sizes share it:
// the dashboard's compact widget (dots under each day) and the Activities
// page's calendar view (named chips, a legend that hides kinds).
//
//   const cal = new IsleyCalendar(el, {
//       compact: false,
//       day: "2026-11-26",                 // selected day; today if unset
//       filters: () => ({ plant_id: 3 }),  // extra query parameters
//       onSelect: (day, events) => { ... },
//   });
//   cal.reload();          // after the filters change
//
// IsleyCalendar.renderDay(container, day, events, opts) draws one day's
// events as a list, for the panel beside either size.
//
// Days are "YYYY-MM-DD" instance-zone days; the server buckets each event,
// so no date here is ever shifted by the browser's zone.
(function () {
    "use strict";

    // Activity types take the theme's chart colours, in an order that gives
    // the built-in types (Water 1, Feed 2, Note 3) blue, green and yellow
    // in the default theme. Other types follow on, cycling.
    const PALETTE = ["--chart-5", "--chart-3", "--chart-2", "--chart-6", "--chart-4", "--chart-1"];
    const typeColor = (id) => `var(${PALETTE[(Math.max(1, id) - 1) % PALETTE.length]})`;

    const t = (key, fallback) => window.uiMessages ? uiMessages.t(key, fallback) : fallback;
    const lang = () => document.documentElement.lang || "en";
    const stageLabel = (status) => t(`${String(status).toLowerCase()}_label`, status);

    // Day arithmetic on "YYYY-MM-DD", in UTC so no daylight-saving shift
    // can move a day.
    function parseDay(s) {
        const [y, m, d] = s.split("-").map(Number);
        return new Date(Date.UTC(y, m - 1, d));
    }
    const fmtDay = (d) => d.toISOString().slice(0, 10);
    function addDays(s, n) {
        const d = parseDay(s);
        d.setUTCDate(d.getUTCDate() + n);
        return fmtDay(d);
    }
    function addMonths(s, n) {
        const d = parseDay(s);
        return fmtDay(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + n, 1)));
    }
    const monthOf = (s) => s.slice(0, 8) + "01";

    // The first day of the week for the page's language: Sunday (0) or
    // Monday (1) and so on, as getUTCDay counts.
    function weekStart() {
        try {
            const loc = new Intl.Locale(lang());
            const info = loc.getWeekInfo ? loc.getWeekInfo() : loc.weekInfo;
            if (info && info.firstDay) return info.firstDay % 7;
        } catch (e) { /* old browser */ }
        return lang().startsWith("en") ? 0 : 1;
    }

    // The category an event is shown and hidden by.
    const categoryOf = (ev) => ev.kind === "activity" ? "a" + ev.activity.activity_id : ev.kind;

    const KIND_ICON = { start: "fa-seedling", harvest: "fa-scissors" };
    // A stage change's ring takes its stage's colour.
    const STAGE_TOKEN = {
        Germinating: "--stage-germ", Planted: "--stage-seedling", Seedling: "--stage-seedling",
        Veg: "--stage-veg", Flower: "--stage-flower", Drying: "--stage-dry",
        Curing: "--stage-cure", Success: "--stage-harvest", Dead: "--stage-dead",
    };
    const kindLabel = (kind) => ({
        status: t("calendar_kind_stage", "Stage change"),
        start: t("calendar_kind_start", "Started"),
        harvest: t("calendar_kind_harvest", "Harvested"),
        suggestion: t("calendar_kind_suggestion", "Detected watering"),
    })[kind];

    function marker(ev) {
        if (ev.kind === "activity") {
            return `<span class="cal-dot" style="--cal-color:${typeColor(ev.activity.activity_id)}"></span>`;
        }
        if (ev.kind === "suggestion") {
            // Dashed: detected, not logged yet.
            return `<span class="cal-dot cal-dot--suggestion"></span>`;
        }
        if (ev.kind === "status") {
            const stage = STAGE_TOKEN[ev.status];
            return `<span class="cal-dot cal-dot--ring"${stage ? ` style="--cal-color:var(${stage})"` : ""}></span>`;
        }
        return `<i class="fa-solid ${KIND_ICON[ev.kind]} cal-icon cal-icon--${ev.kind}" aria-hidden="true"></i>`;
    }

    class IsleyCalendar {
        constructor(el, opts = {}) {
            this.el = el;
            this.opts = opts;
            this.compact = !!opts.compact;
            this.today = IsleyTime.today();
            this.selected = opts.day || this.today;
            this.month = monthOf(this.selected);
            this.byDay = new Map();
            this.hidden = new Set();
            this.latest = 0;
            this.firstDow = weekStart();
            // A suggestion accepted or dismissed anywhere changes the month.
            document.addEventListener("isley:suggestions-changed", () => this.reload());

            el.classList.add("cal", this.compact ? "cal--compact" : "cal--full");
            el.innerHTML = `
                <div class="cal-head">
                    <button type="button" class="cal-nav" data-nav="-1"><i class="fa-solid fa-chevron-left" aria-hidden="true"></i></button>
                    <h2 class="cal-title" aria-live="polite"></h2>
                    <button type="button" class="cal-nav" data-nav="1"><i class="fa-solid fa-chevron-right" aria-hidden="true"></i></button>
                    <button type="button" class="btn btn-sm btn-outline-secondary cal-today"></button>
                </div>
                <div class="cal-grid" role="grid"></div>
                <div class="cal-legend"></div>`;
            this.titleEl = el.querySelector(".cal-title");
            this.gridEl = el.querySelector(".cal-grid");
            this.legendEl = el.querySelector(".cal-legend");

            el.querySelector(".cal-head").addEventListener("click", (e) => {
                const nav = e.target.closest(".cal-nav");
                if (nav) this.showMonth(addMonths(this.month, Number(nav.dataset.nav)));
                if (e.target.closest(".cal-today")) this.select(this.today);
            });
            this.gridEl.addEventListener("click", (e) => {
                const cell = e.target.closest(".cal-day");
                if (cell) this.select(cell.dataset.day);
            });
            this.gridEl.addEventListener("keydown", (e) => this.onKey(e));
            this.legendEl.addEventListener("click", (e) => {
                const item = e.target.closest(".cal-legend-item");
                if (!item || this.compact) return;
                const cat = item.dataset.cat;
                if (this.hidden.has(cat)) this.hidden.delete(cat); else this.hidden.add(cat);
                this.render();
                this.emitSelect();
            });

            const start = () => {
                const head = el.querySelector(".cal-head");
                head.querySelector('[data-nav="-1"]').setAttribute("aria-label", t("calendar_prev_month", "Previous month"));
                head.querySelector('[data-nav="1"]').setAttribute("aria-label", t("calendar_next_month", "Next month"));
                head.querySelector(".cal-today").textContent = t("calendar_today", "Today");
                this.load();
            };
            if (window.uiMessages && uiMessages.ready) uiMessages.ready.then(start); else start();
        }

        // The grid always shows six weeks, so its height doesn't jump
        // between months.
        gridDays() {
            const first = parseDay(this.month);
            const lead = (first.getUTCDay() - this.firstDow + 7) % 7;
            const start = addDays(this.month, -lead);
            return Array.from({ length: 42 }, (_, i) => addDays(start, i));
        }

        async load() {
            const request = ++this.latest;
            const days = this.gridDays();
            const params = new URLSearchParams();
            const extra = this.opts.filters ? this.opts.filters() : {};
            Object.entries(extra).forEach(([k, v]) => { if (v) params.set(k, v); });
            params.set("from", days[0]);
            params.set("to", days[days.length - 1]);
            this.el.classList.add("cal--loading");
            try {
                const res = await fetch(`/activities/calendar?${params}`);
                if (!res.ok) throw new Error(res.statusText);
                const data = await res.json();
                if (request !== this.latest) return;
                this.byDay = new Map();
                (data.events || []).forEach((ev) => {
                    if (!this.byDay.has(ev.day)) this.byDay.set(ev.day, []);
                    this.byDay.get(ev.day).push(ev);
                });
                this.failed = false;
            } catch (e) {
                if (request !== this.latest) return;
                this.byDay = new Map();
                this.failed = true;
            }
            this.el.classList.remove("cal--loading");
            this.render();
            this.emitSelect();
        }

        reload() { this.load(); }

        showMonth(month) {
            this.month = monthOf(month);
            // Keep the selection inside the month on screen.
            if (monthOf(this.selected) !== this.month) {
                this.selected = monthOf(this.today) === this.month ? this.today : this.month;
            }
            this.load();
        }

        select(day) {
            this.selected = day;
            if (monthOf(day) !== this.month) {
                this.month = monthOf(day);
                this.load();
                return;
            }
            this.render();
            this.emitSelect();
            const cell = this.gridEl.querySelector(`[data-day="${day}"]`);
            if (cell && this.el.contains(document.activeElement)) cell.focus();
        }

        // The events on a day that aren't hidden by the legend.
        eventsOn(day) {
            return (this.byDay.get(day) || []).filter((ev) => !this.hidden.has(categoryOf(ev)));
        }

        emitSelect() {
            if (this.opts.onSelect) this.opts.onSelect(this.selected, this.eventsOn(this.selected), this.failed);
        }

        onKey(e) {
            const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[e.key];
            if (step === undefined) return;
            e.preventDefault();
            this.select(addDays(this.selected, step));
        }

        render() {
            const fmtMonth = new Intl.DateTimeFormat(lang(), { month: "long", year: "numeric", timeZone: "UTC" });
            this.titleEl.textContent = fmtMonth.format(parseDay(this.month));

            const days = this.gridDays();
            const fmtDow = new Intl.DateTimeFormat(lang(), { weekday: this.compact ? "narrow" : "short", timeZone: "UTC" });
            const fmtLong = new Intl.DateTimeFormat(lang(), { dateStyle: "full", timeZone: "UTC" });
            const head = days.slice(0, 7).map((d) =>
                `<div class="cal-dow" role="columnheader" aria-label="${esc(new Intl.DateTimeFormat(lang(), { weekday: "long", timeZone: "UTC" }).format(parseDay(d)))}">${esc(fmtDow.format(parseDay(d)))}</div>`).join("");

            const cells = days.map((day) => {
                const events = this.eventsOn(day);
                const cls = ["cal-day"];
                if (monthOf(day) !== this.month) cls.push("is-out");
                if (day === this.today) cls.push("is-today");
                if (day === this.selected) cls.push("is-selected");
                if (events.length) cls.push("has-events");
                const label = fmtLong.format(parseDay(day)) +
                    (events.length ? ", " + t("calendar_entries", "{n} entries").replace("{n}", events.length) : "");
                return `<button type="button" role="gridcell" class="${cls.join(" ")}" data-day="${day}"
                            tabindex="${day === this.selected ? 0 : -1}" aria-selected="${day === this.selected}"
                            aria-label="${esc(label)}">
                        <span class="cal-num">${Number(day.slice(8))}</span>
                        <span class="cal-marks" aria-hidden="true">${this.dots(events)}</span>
                        ${this.compact ? "" : `<span class="cal-chips" aria-hidden="true">${this.chips(events)}</span>`}
                    </button>`;
            }).join("");
            this.gridEl.innerHTML = head + cells;
            this.renderLegend();
        }

        // The compact marks: one dot per activity type, a ring for stage
        // changes, an icon for a start or a harvest.
        dots(events) {
            const seen = new Set();
            const out = [];
            const order = { start: 0, activity: 1, suggestion: 2, status: 3, harvest: 4 };
            events.slice().sort((a, b) => order[a.kind] - order[b.kind]).forEach((ev) => {
                const cat = categoryOf(ev);
                if (seen.has(cat)) return;
                seen.add(cat);
                out.push(marker(ev));
            });
            const max = 5;
            return out.slice(0, max).join("") + (out.length > max ? `<span class="cal-dot-more">+</span>` : "");
        }

        // The full view's chips: activities counted by type, then each
        // start, harvest and stage change by plant.
        chips(events) {
            const chips = [];
            const byType = new Map();
            events.forEach((ev) => {
                if (ev.kind !== "activity") return;
                const a = ev.activity;
                if (!byType.has(a.activity_id)) byType.set(a.activity_id, { ev, n: 0 });
                byType.get(a.activity_id).n++;
            });
            events.filter((ev) => ev.kind === "start").forEach((ev) =>
                chips.push(`<span class="cal-chip">${marker(ev)}<span class="cal-chip-text">${esc(ev.plant_name)}</span></span>`));
            byType.forEach(({ ev, n }) =>
                chips.push(`<span class="cal-chip">${marker(ev)}<span class="cal-chip-text">${esc(ev.activity.activity_name)}</span>${n > 1 ? `<span class="cal-chip-n">${n}</span>` : ""}</span>`));
            events.filter((ev) => ev.kind === "suggestion").forEach((ev) =>
                chips.push(`<span class="cal-chip cal-chip--suggestion">${marker(ev)}<span class="cal-chip-text">${esc(kindLabel("suggestion"))} · ${esc(ev.plant_name)}</span></span>`));
            events.filter((ev) => ev.kind === "harvest" || ev.kind === "status").forEach((ev) =>
                chips.push(`<span class="cal-chip">${marker(ev)}<span class="cal-chip-text">${esc(stageLabel(ev.status))} · ${esc(ev.plant_name)}</span></span>`));
            const max = 3;
            if (chips.length <= max + 1) return chips.join("");
            return chips.slice(0, max).join("") +
                `<span class="cal-chip cal-chip--more">${esc(t("calendar_more", "+{n} more").replace("{n}", chips.length - max))}</span>`;
        }

        // The legend names what this grid shows; in the full view each
        // entry also hides or shows its kind.
        renderLegend() {
            const cats = new Map();
            this.byDay.forEach((events) => events.forEach((ev) => {
                const cat = categoryOf(ev);
                if (!cats.has(cat)) cats.set(cat, ev);
            }));
            const rank = (cat) => cat[0] === "a" ? Number(cat.slice(1)) : 1000 + ["suggestion", "start", "status", "harvest"].indexOf(cat);
            const items = [...cats.entries()].sort((a, b) => rank(a[0]) - rank(b[0])).map(([cat, ev]) => {
                const name = ev.kind === "activity" ? ev.activity.activity_name : kindLabel(ev.kind);
                const off = this.hidden.has(cat);
                const tag = this.compact ? "span" : "button";
                const attrs = this.compact ? "" : ` type="button" aria-pressed="${!off}"`;
                return `<${tag} class="cal-legend-item${off ? " is-off" : ""}" data-cat="${esc(cat)}"${attrs}>${marker(ev)}${esc(name)}</${tag}>`;
            });
            this.legendEl.innerHTML = items.join("");
            this.legendEl.hidden = items.length === 0;
        }

        // renderDay lists one day's events. opts: { canEdit, compact,
        // failed, link } — link is the "open in the calendar" href.
        static renderDay(container, day, events, opts = {}) {
            const fmtDay = new Intl.DateTimeFormat(lang(), { dateStyle: "full", timeZone: "UTC" });
            let body;
            if (opts.failed) {
                body = `<p class="text-danger small mb-0">${esc(t("calendar_load_failed", "Failed to load the calendar."))}</p>`;
            } else if (!events.length) {
                body = `<p class="text-muted small mb-0">${esc(t("calendar_no_events", "Nothing logged on this day."))}</p>`;
            } else {
                body = `<ul class="cal-day-list">` + events.map((ev, i) => {
                    const plant = `<a href="/plant/${ev.plant_id}">${esc(ev.plant_name)}</a>`;
                    let what, detail = "";
                    if (ev.kind === "activity") {
                        what = esc(ev.activity.activity_name);
                        if (ev.activity.note) detail = `<div class="cal-day-note">${esc(ev.activity.note)}</div>`;
                    } else if (ev.kind === "status") {
                        what = esc(stageLabel(ev.status));
                    } else if (ev.kind === "harvest") {
                        what = `${esc(kindLabel("harvest"))} <span class="text-muted">(${esc(stageLabel(ev.status))})</span>`;
                    } else if (ev.kind === "suggestion") {
                        const sg = ev.suggestion;
                        what = esc(kindLabel("suggestion"));
                        detail = `<div class="cal-day-note">+${Math.round(sg.after - sg.before)} ${esc(t("watering_detection_points", "points"))} · ${Math.round(sg.before)}% → ${Math.round(sg.after)}% · ${esc(sg.sensor_name)}</div>
                            <div class="cal-day-actions">
                                <button type="button" class="btn btn-sm btn-primary" data-sugg="accept" data-id="${sg.id}">${esc(t("sugg_accept", "Accept"))}</button>
                                <button type="button" class="btn btn-sm btn-outline-secondary" data-sugg="dismiss" data-id="${sg.id}">${esc(t("sugg_dismiss", "Dismiss"))}</button>
                            </div>`;
                    } else {
                        what = esc(kindLabel("start"));
                    }
                    const time = ev.kind === "start" ? "" : `<span class="cal-day-time">${esc(IsleyTime.formatTime(ev.date, { hour: "numeric", minute: "2-digit" }))}</span>`;
                    const editable = opts.canEdit && ev.kind === "activity";
                    return `<li class="cal-day-item${editable ? " is-editable" : ""}${ev.kind === "suggestion" ? " is-suggestion" : ""}" data-index="${i}"${editable ? ` tabindex="0" role="button" aria-label="${esc(t("edit_activity", "Edit Activity"))}: ${esc(ev.activity.activity_name)}, ${esc(ev.plant_name)}"` : ""}>
                            <span class="cal-day-marker">${marker(ev)}</span>
                            <div class="cal-day-main">
                                <div><span class="cal-day-what">${what}</span> · ${plant}${time}</div>
                                ${detail}
                            </div>
                        </li>`;
                }).join("") + `</ul>`;
            }
            const link = opts.link ? `<a class="cal-day-open small" href="${esc(opts.link)}">${esc(t("calendar_open", "Open calendar"))} <i class="fa-solid fa-arrow-right" aria-hidden="true"></i></a>` : "";
            container.innerHTML = `
                <div class="cal-day-head">
                    <h3 class="cal-day-title">${esc(fmtDay.format(parseDay(day)))}</h3>
                    ${link}
                </div>
                ${body}`;

            // A detected watering: accept or dismiss it right here. Every
            // calendar and suggestions panel on the page then reloads.
            container.querySelectorAll("[data-sugg]").forEach((btn) => btn.addEventListener("click", async () => {
                btn.disabled = true;
                try {
                    const res = await fetch(`/suggestions/${btn.dataset.sugg}`, {
                        method: "POST",
                        headers: { "Content-Type": "application/json" },
                        body: JSON.stringify({ ids: [Number(btn.dataset.id)] }),
                    });
                    if (!res.ok) throw new Error(res.statusText);
                    document.dispatchEvent(new CustomEvent("isley:suggestions-changed"));
                } catch (e) {
                    btn.disabled = false;
                    if (window.uiMessages) uiMessages.showToast(t("sugg_failed", "Couldn't save. Please try again."), "danger");
                }
            }));

            if (opts.canEdit && typeof window.showActivityModal === "function") {
                const open = (item) => {
                    const ev = events[Number(item.dataset.index)];
                    if (ev && ev.kind === "activity") window.showActivityModal(ev.activity);
                };
                container.querySelectorAll(".cal-day-item.is-editable").forEach((item) => {
                    item.addEventListener("click", (e) => { if (!e.target.closest("a")) open(item); });
                    item.addEventListener("keydown", (e) => {
                        if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(item); }
                    });
                });
            }
        }
    }

    // Pieces the dashboard's week and agenda calendars reuse.
    IsleyCalendar.typeColor = typeColor;
    IsleyCalendar.addDays = addDays;
    IsleyCalendar.weekStart = weekStart;
    IsleyCalendar.parseDay = parseDay;
    // The compact marks for a day's events (dots, rings, icons).
    IsleyCalendar.markers = (events) => IsleyCalendar.prototype.dots.call(null, events);
    // Events between two days (inclusive), grouped by day: Map(day → [event]).
    IsleyCalendar.fetchEvents = async (from, to, filters = {}) => {
        const params = new URLSearchParams();
        Object.entries(filters).forEach(([k, v]) => { if (v) params.set(k, v); });
        params.set("from", from);
        params.set("to", to);
        const res = await fetch(`/activities/calendar?${params}`);
        if (!res.ok) throw new Error(res.statusText);
        const byDay = new Map();
        ((await res.json()).events || []).forEach((ev) => {
            if (!byDay.has(ev.day)) byDay.set(ev.day, []);
            byDay.get(ev.day).push(ev);
        });
        return byDay;
    };

    window.IsleyCalendar = IsleyCalendar;
})();
