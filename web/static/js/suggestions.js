// suggestions.js — detected waterings waiting for the user.
//
// The scan (service/suggestions.go) records each jump on a plant's soil
// probe as a pending suggestion; plants watered within half an hour form
// one group. This draws the groups with three choices each:
//   Accept all  log a watering on every plant, at the detected time
//   Review…     a form: untick plants (they're dismissed), pick the type
//               (Water or Feed) and its measurements, the time and a note
//   Dismiss     set the group aside
// and keeps the nav badge's count in step.
//
//   const panel = IsleySuggestions.mount(el, { onChange: () => ..., empty: "hide" | "notice" });
//   panel.reload();
(function () {
    "use strict";

    const t = (key, fallback) => uiMessages.t(key, fallback);
    let modal = null;   // the review form, built once per page

    function when(value) {
        const day = IsleyTime.dayOf(value);
        const time = IsleyTime.formatTime(value, { hour: "numeric", minute: "2-digit" });
        if (day === IsleyTime.today()) return `${t("sugg_today", "Today")} ${time}`;
        return `${IsleyTime.formatDate(day, { weekday: "short", month: "short", day: "numeric" })} ${time}`;
    }

    const logged = (n) => n === 1
        ? t("sugg_logged_one", "Logged 1 activity.")
        : t("sugg_logged", "Logged {n} activities.").replace("{n}", n);

    async function post(url, body) {
        const res = await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
        if (!res.ok) throw new Error(res.statusText);
        return res.json();
    }

    // The nav badge: show the new count, or hide it at zero.
    function setBadge(count) {
        document.querySelectorAll(".nav-suggestion-badge").forEach((b) => {
            b.textContent = count;
            b.hidden = count === 0;
        });
    }

    function groupHTML(g, i) {
        const n = g.suggestions.length;
        const title = n === 1
            ? t("sugg_watering_one", "Watering detected")
            : t("sugg_watering_many", "Watering detected · {n} plants").replace("{n}", n);
        return `<div class="sugg-group" data-index="${i}">
            <div class="sugg-head">
                <i class="fa-solid fa-droplet sugg-icon" aria-hidden="true"></i>
                <strong>${esc(title)}</strong>
                <span class="sugg-when">${esc(when(g.detected_at))}</span>
            </div>
            <ul class="sugg-plants">${g.suggestions.map((s) => `<li>
                <a href="/plant/${s.plant_id}">${esc(s.plant_name)}</a>
                <span class="sugg-rise">+${Math.round(s.after - s.before)} ${esc(t("watering_detection_points", "points"))} · ${Math.round(s.before)}% → ${Math.round(s.after)}%</span>
                <span class="sugg-probe">${esc(s.sensor_name)}</span>
            </li>`).join("")}</ul>
            <div class="sugg-actions">
                <button type="button" class="btn btn-sm btn-primary" data-act="accept"><i class="fa-solid fa-check me-1" aria-hidden="true"></i>${esc(n === 1 ? t("sugg_accept", "Accept") : t("sugg_accept_all", "Accept all"))}</button>
                <button type="button" class="btn btn-sm btn-outline-primary" data-act="review">${esc(t("sugg_review", "Review…"))}</button>
                <button type="button" class="btn btn-sm btn-outline-secondary" data-act="dismiss">${esc(t("sugg_dismiss", "Dismiss"))}</button>
            </div>
        </div>`;
    }

    function reviewModal() {
        if (modal) return modal;
        const node = document.createElement("div");
        node.className = "modal fade";
        node.tabIndex = -1;
        node.setAttribute("aria-labelledby", "suggReviewTitle");
        node.setAttribute("aria-hidden", "true");
        node.innerHTML = `
            <div class="modal-dialog modal-dialog-scrollable"><div class="modal-content">
                <div class="modal-header">
                    <h5 class="modal-title" id="suggReviewTitle">${esc(t("sugg_review_title", "Log detected watering"))}</h5>
                    <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="${esc(t("close", "Close"))}"></button>
                </div>
                <form class="modal-body sugg-review-form">
                    <fieldset class="mb-3">
                        <legend class="form-label fs-6">${esc(t("title_plants", "Plants"))}</legend>
                        <div class="sugg-review-plants"></div>
                        <div class="form-text">${esc(t("sugg_review_untick", "Unticked plants are dismissed."))}</div>
                    </fieldset>
                    <div class="mb-3">
                        <label class="form-label" for="suggReviewType">${esc(t("title_activity", "Activity"))}</label>
                        <select class="form-select" id="suggReviewType"></select>
                    </div>
                    <div class="sugg-review-metrics"></div>
                    <div class="mb-3">
                        <label class="form-label" for="suggReviewDate">${esc(t("title_date", "Date"))}</label>
                        <input type="datetime-local" step="1" class="form-control" id="suggReviewDate" required>
                    </div>
                    <div class="mb-3">
                        <label class="form-label" for="suggReviewNote">${esc(t("title_note", "Note"))}</label>
                        <textarea class="form-control" id="suggReviewNote" rows="2"></textarea>
                        <div class="form-text">${esc(t("sugg_review_note_hint", "Leave empty to note the detected rise on each plant."))}</div>
                    </div>
                </form>
                <div class="modal-footer">
                    <button type="button" class="btn btn-secondary" data-bs-dismiss="modal">${esc(t("cancel", "Cancel"))}</button>
                    <button type="button" class="btn btn-primary" data-act="save"><i class="fa-solid fa-check me-1" aria-hidden="true"></i>${esc(t("sugg_log", "Log activity"))}</button>
                </div>
            </div></div>`;
        document.body.appendChild(node);
        const bs = new bootstrap.Modal(node);
        const typeSelect = node.querySelector("#suggReviewType");
        const metrics = node.querySelector(".sugg-review-metrics");
        typeSelect.addEventListener("change", () => activityMetrics.renderInputs(metrics, activityMetrics.getLinksFromSelect(typeSelect)));
        let onSave = null;
        node.querySelector("[data-act=save]").addEventListener("click", () => onSave && onSave());

        modal = {
            open(group, types, done) {
                node.querySelector(".sugg-review-plants").innerHTML = group.suggestions.map((s) => `<label class="form-check">
                    <input class="form-check-input" type="checkbox" value="${s.id}" checked>
                    <span class="form-check-label">${esc(s.plant_name)} <span class="text-muted small">+${Math.round(s.after - s.before)} ${esc(t("watering_detection_points", "points"))}</span></span>
                </label>`).join("");
                const watering = types.find((a) => a.is_watering);
                typeSelect.innerHTML = types.map((a) => `<option value="${a.id}" data-metrics='${esc(JSON.stringify(a.metrics || []))}'${a === watering ? " selected" : ""}>${esc(a.name)}</option>`).join("");
                activityMetrics.renderInputs(metrics, activityMetrics.getLinksFromSelect(typeSelect));
                node.querySelector("#suggReviewDate").value = IsleyTime.toInput(group.detected_at);
                node.querySelector("#suggReviewNote").value = "";

                onSave = async () => {
                    const form = node.querySelector("form");
                    if (!form.reportValidity()) return;
                    const boxes = [...node.querySelectorAll(".sugg-review-plants input")];
                    const ticked = boxes.filter((b) => b.checked).map((b) => Number(b.value));
                    const unticked = boxes.filter((b) => !b.checked).map((b) => Number(b.value));
                    try {
                        if (ticked.length) {
                            await post("/suggestions/accept", {
                                ids: ticked,
                                activity_id: Number(typeSelect.value),
                                date: node.querySelector("#suggReviewDate").value,
                                note: node.querySelector("#suggReviewNote").value.trim(),
                                measurements: activityMetrics.collectValues(metrics),
                            });
                        }
                        if (unticked.length) await post("/suggestions/dismiss", { ids: unticked });
                        bs.hide();
                        done(ticked.length);
                    } catch (e) {
                        uiMessages.showToast(t("sugg_failed", "Couldn't save. Please try again."), "danger");
                    }
                };
                bs.show();
            },
        };
        return modal;
    }

    function mount(container, opts = {}) {
        let data = { groups: [], count: 0, activity_types: [] };

        function render() {
            setBadge(data.count);
            if (!data.groups.length) {
                if (opts.empty === "notice") {
                    container.innerHTML = `<div class="sugg-empty"><i class="fa-solid fa-circle-check" aria-hidden="true"></i> ${esc(t("sugg_none", "No waterings waiting to be logged."))}</div>`;
                    container.hidden = false;
                } else {
                    container.innerHTML = "";
                    container.hidden = true;
                }
                return;
            }
            container.hidden = false;
            container.innerHTML = `<section class="sugg-panel" aria-label="${esc(t("sugg_title", "Detected waterings"))}">
                ${opts.heading === false ? "" : `<h2 class="sugg-title"><i class="fa-solid fa-droplet" aria-hidden="true"></i> ${esc(t("sugg_title", "Detected waterings"))} <span class="badge rounded-pill sugg-count">${data.groups.reduce((n, g) => n + g.suggestions.length, 0)}</span></h2>`}
                ${data.groups.map(groupHTML).join("")}
            </section>`;
        }

        async function reload() {
            try {
                const res = await fetch(opts.plantId ? `/suggestions?plant_id=${opts.plantId}` : "/suggestions");
                if (!res.ok) throw new Error(res.statusText);
                data = await res.json();
            } catch (e) {
                data = { groups: [], count: 0, activity_types: [] };
            }
            render();
        }

        async function changed(message) {
            if (message) uiMessages.showToast(message, "success");
            await reload();
            if (opts.onChange) opts.onChange();
            // Tell the rest of the page (calendars, other panels).
            document.dispatchEvent(new CustomEvent("isley:suggestions-changed", { detail: { source: container } }));
        }
        document.addEventListener("isley:suggestions-changed", (e) => {
            if (e.detail?.source !== container) reload().then(() => { if (opts.onChange) opts.onChange(); });
        });

        container.addEventListener("click", async (e) => {
            const btn = e.target.closest("[data-act]");
            const group = data.groups[Number(e.target.closest(".sugg-group")?.dataset.index)];
            if (!btn || !group) return;
            const ids = group.suggestions.map((s) => s.id);
            btn.disabled = true;
            try {
                if (btn.dataset.act === "accept") {
                    const r = await post("/suggestions/accept", { ids });
                    await changed(logged(r.accepted));
                } else if (btn.dataset.act === "dismiss") {
                    await post("/suggestions/dismiss", { ids });
                    await changed();
                } else if (btn.dataset.act === "review") {
                    btn.disabled = false;
                    reviewModal().open(group, data.activity_types, (n) =>
                        changed(n ? logged(n) : ""));
                }
            } catch (err) {
                btn.disabled = false;
                uiMessages.showToast(t("sugg_failed", "Couldn't save. Please try again."), "danger");
            }
        });

        uiMessages.ready.then(reload);
        return { reload };
    }

    window.IsleySuggestions = { mount };
})();
