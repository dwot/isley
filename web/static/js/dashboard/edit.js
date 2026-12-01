/*
 * dashboard/edit.js — Customize mode: rearrange, resize, add and remove
 * the dashboard's widgets, then save the layout for everyone.
 *
 * Only logged-in users get it (the shell calls IsleyDashboard.initEditor
 * when #dashWidgets has data-can-edit). Changes show live with real data;
 * Save sends the layout to PUT /dashboard/layout, Cancel redraws the saved
 * one, and Reset deletes it so the default comes back.
 *
 * Moving works three ways: drag a widget by its handle, the ▲/▼ buttons,
 * or Alt+↑/↓ on a focused widget toolbar. The buttons are the way on a
 * touch screen, where drag-and-drop isn't available.
 *
 * "Add widget" opens a picker of the widget types; picking one, or a
 * widget's ⚙ button, opens a form for its look (variant), width and
 * settings. A type describes its settings (core.js); the kinds are:
 *   zone     a zone, or any zone ("All zones")
 *   sensors  sensors ticked from a list grouped by zone; none ticked = all
 *   select   one of `options` ({ value, label })
 * A setting with showFor: [variants] only applies to those variants.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const t = D.t;

    const WIDTH_LABELS = { 3: "25%", 4: "33%", 6: "50%", 8: "67%", 12: "100%" };

    D.initEditor = function (board) {
        const root = board.root;
        let saved = board.initialLayout;
        let editing = false;
        let dragging = null;

        // ── The Customize button, below the widgets ───────────────────
        const opener = D.el("div", "dash-customize");
        opener.innerHTML = `<button type="button" class="btn btn-sm btn-outline-secondary">
            <i class="fa-solid fa-sliders me-1" aria-hidden="true"></i>${esc(t("dash_customize", "Customize dashboard"))}</button>`;
        root.after(opener);
        opener.querySelector("button").addEventListener("click", start);

        // ── The bar shown while customizing, above the widgets ────────
        const bar = D.el("div", "dash-editbar");
        bar.setAttribute("role", "region");
        bar.setAttribute("aria-label", t("dash_customize", "Customize dashboard"));
        bar.hidden = true;
        bar.innerHTML = `
            <span class="dash-editbar-title"><i class="fa-solid fa-sliders" aria-hidden="true"></i> ${esc(t("dash_customizing", "Customizing the dashboard"))}</span>
            <div class="dash-editbar-actions">
                <button type="button" class="btn btn-sm btn-outline-primary" data-act="add">
                    <i class="fa-solid fa-plus me-1" aria-hidden="true"></i>${esc(t("dash_add_widget", "Add widget"))}
                </button>
                <button type="button" class="btn btn-sm btn-outline-danger" data-act="reset">${esc(t("dash_reset_layout", "Reset to default"))}</button>
                <button type="button" class="btn btn-sm btn-outline-secondary" data-act="cancel">${esc(t("cancel", "Cancel"))}</button>
                <button type="button" class="btn btn-sm btn-primary" data-act="save"><i class="fa-solid fa-floppy-disk me-1" aria-hidden="true"></i>${esc(t("dash_save_layout", "Save layout"))}</button>
            </div>`;
        root.before(bar);

        bar.addEventListener("click", (e) => {
            const act = e.target.closest("[data-act]")?.dataset.act;
            if (act === "add") modal.openPicker();
            if (act === "save") save();
            if (act === "cancel") cancel();
            if (act === "reset") reset();
        });

        // Leaving with unsaved changes asks first.
        window.addEventListener("beforeunload", (e) => {
            if (editing && dirty()) { e.preventDefault(); e.returnValue = ""; }
        });

        const sameLayout = (a, b) => JSON.stringify(a.widgets) === JSON.stringify(b.widgets);
        const dirty = () => !sameLayout(board.layout(), saved);

        function newId(type) {
            const taken = new Set(board.layout().widgets.map((w) => w.id));
            let n = 2;
            let id = type;
            while (taken.has(id)) id = `${type}-${n++}`;
            return id;
        }

        function start() {
            editing = true;
            root.classList.add("dash-editing");
            bar.hidden = false;
            opener.hidden = true;
            [...root.children].forEach(addTools);
            bar.querySelector("[data-act=save]").focus({ preventScroll: true });
            bar.scrollIntoView({ behavior: "smooth", block: "nearest" });
        }

        function stop() {
            editing = false;
            root.classList.remove("dash-editing");
            bar.hidden = true;
            opener.hidden = false;
            root.querySelectorAll(".dash-widget-tools").forEach((tools) => tools.remove());
            root.querySelectorAll(".dash-widget").forEach((box) => box.removeAttribute("draggable"));
        }

        async function save() {
            const layout = board.layout();
            try {
                const resp = await fetch("/dashboard/layout", {
                    method: "PUT",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(layout),
                });
                if (!resp.ok) throw new Error(resp.statusText);
                saved = (await resp.json()).layout || layout;
                stop();
                D.afterBuild.forEach((fn) => fn(board, saved));
                uiMessages.showToast(t("dash_layout_saved", "Dashboard layout saved."), "success");
            } catch (e) {
                uiMessages.showToast(t("dash_layout_save_failed", "Couldn't save the dashboard layout."), "danger");
            }
        }

        function cancel() {
            if (dirty()) board.build(saved);
            stop();
        }

        async function reset() {
            const ok = await uiMessages.showConfirm(
                t("dash_reset_confirm", "Put the dashboard back to the default layout? Your arrangement will be lost."),
                { title: t("dash_reset_layout", "Reset to default"), confirmText: t("dash_reset_layout", "Reset to default"), variant: "danger" });
            if (!ok) return;
            try {
                const resp = await fetch("/dashboard/layout", { method: "DELETE" });
                if (!resp.ok) throw new Error(resp.statusText);
                saved = (await resp.json()).layout || D.DEFAULT_LAYOUT;
                board.build(saved);
                stop();
                uiMessages.showToast(t("dash_layout_reset", "Dashboard reset to the default layout."), "success");
            } catch (e) {
                uiMessages.showToast(t("dash_layout_save_failed", "Couldn't save the dashboard layout."), "danger");
            }
        }

        // ── Each widget's toolbar ──────────────────────────────────────
        function addTools(box) {
            if (box.querySelector(":scope > .dash-widget-tools")) return;
            const entry = board.entry(box);
            if (!entry) return;
            const def = D.type(entry.config.type);
            const name = def?.title ? def.title() : entry.config.type;
            const width = entry.config.width || 12;

            const tools = D.el("div", "dash-widget-tools");
            tools.innerHTML = `
                <button type="button" class="dash-widget-handle" aria-label="${esc(t("dash_drag_widget", "Drag to move"))}: ${esc(name)}" title="${esc(t("dash_drag_widget", "Drag to move"))}">
                    <i class="fa-solid fa-grip-vertical" aria-hidden="true"></i>
                </button>
                <span class="dash-widget-name"><i class="fa-solid ${esc(def?.icon || "fa-square")}" aria-hidden="true"></i> ${esc(name)}</span>
                <label class="dash-widget-width">
                    <span class="visually-hidden">${esc(t("dash_widget_width", "Width"))}</span>
                    <select class="form-select form-select-sm" title="${esc(t("dash_widget_width", "Width"))}">
                        ${D.WIDTHS.map((w) => `<option value="${w}"${w === width ? " selected" : ""}>${WIDTH_LABELS[w]}</option>`).join("")}
                    </select>
                </label>
                ${def ? `<button type="button" class="dash-widget-btn" data-act="configure" aria-label="${esc(t("dash_configure_widget", "Widget settings"))}: ${esc(name)}" title="${esc(t("dash_configure_widget", "Widget settings"))}"><i class="fa-solid fa-gear" aria-hidden="true"></i></button>` : ""}
                <button type="button" class="dash-widget-btn" data-move="-1" aria-label="${esc(t("dash_move_up", "Move up"))}: ${esc(name)}" title="${esc(t("dash_move_up", "Move up"))}"><i class="fa-solid fa-arrow-up" aria-hidden="true"></i></button>
                <button type="button" class="dash-widget-btn" data-move="1" aria-label="${esc(t("dash_move_down", "Move down"))}: ${esc(name)}" title="${esc(t("dash_move_down", "Move down"))}"><i class="fa-solid fa-arrow-down" aria-hidden="true"></i></button>
                <button type="button" class="dash-widget-btn dash-widget-remove" aria-label="${esc(t("dash_remove_widget", "Remove"))}: ${esc(name)}" title="${esc(t("dash_remove_widget", "Remove"))}"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>`;
            box.prepend(tools);

            tools.querySelector("select").addEventListener("change", (e) => board.setWidth(box, Number(e.target.value)));
            tools.querySelector("[data-act=configure]")?.addEventListener("click", () => modal.openForm({ box }));
            tools.querySelectorAll("[data-move]").forEach((btn) => btn.addEventListener("click", () => {
                move(box, Number(btn.dataset.move));
                btn.focus();
            }));
            tools.addEventListener("keydown", (e) => {
                if (!e.altKey || (e.key !== "ArrowUp" && e.key !== "ArrowDown")) return;
                e.preventDefault();
                move(box, e.key === "ArrowUp" ? -1 : 1);
                e.target.focus();
            });
            tools.querySelector(".dash-widget-remove").addEventListener("click", () => {
                const next = box.nextElementSibling || box.previousElementSibling;
                board.remove(box);
                next?.querySelector(".dash-widget-handle")?.focus({ preventScroll: true });
            });

            // Drag only from the handle, so the widget's own content can
            // still be selected and scrolled.
            const handle = tools.querySelector(".dash-widget-handle");
            handle.addEventListener("pointerdown", () => box.setAttribute("draggable", "true"));
            handle.addEventListener("pointerup", () => { if (!dragging) box.removeAttribute("draggable"); });
            box.addEventListener("dragstart", (e) => {
                dragging = box;
                box.classList.add("is-dragging");
                e.dataTransfer.effectAllowed = "move";
                e.dataTransfer.setData("text/plain", entry.config.id);
            });
            box.addEventListener("dragend", () => {
                box.classList.remove("is-dragging");
                box.removeAttribute("draggable");
                dragging = null;
            });
        }

        // ── Picker and settings form ─────────────────────────────────
        const modal = widgetModal(board, {
            add(config) {
                const box = board.add(config);
                addTools(box);
                box.scrollIntoView({ behavior: "smooth", block: "center" });
                box.querySelector(".dash-widget-handle")?.focus({ preventScroll: true });
            },
            apply(box, config) {
                const fresh = board.replace(box, config);
                addTools(fresh);
                fresh.querySelector("[data-act=configure]")?.focus({ preventScroll: true });
            },
            newId,
        });

        function move(box, step) {
            if (step < 0 && box.previousElementSibling) root.insertBefore(box, box.previousElementSibling);
            if (step > 0 && box.nextElementSibling) root.insertBefore(box.nextElementSibling, box);
            box.scrollIntoView({ behavior: "smooth", block: "nearest" });
        }

        // While dragging, the widget moves to where the pointer is: before
        // the widget under it if the pointer is in that widget's first
        // half (left half for a part-width widget, top half for a full one).
        root.addEventListener("dragover", (e) => {
            if (!dragging) return;
            e.preventDefault();
            const target = e.target.closest(".dash-widget");
            if (!target || target === dragging || target.parentElement !== root) return;
            const r = target.getBoundingClientRect();
            const fullWidth = r.width > root.getBoundingClientRect().width * 0.9;
            const before = fullWidth ? e.clientY < r.top + r.height / 2 : e.clientX < r.left + r.width / 2;
            const ref = before ? target : target.nextElementSibling;
            if (ref !== dragging && dragging.nextElementSibling !== ref) root.insertBefore(dragging, ref);
        });
        root.addEventListener("drop", (e) => { if (dragging) e.preventDefault(); });
    };

    // The add-widget picker and the widget settings form share one modal.
    function widgetModal(board, actions) {
        const node = D.el("div", "modal fade dash-widget-modal");
        node.tabIndex = -1;
        node.setAttribute("aria-hidden", "true");
        node.setAttribute("aria-labelledby", "dashWidgetModalTitle");
        node.innerHTML = `
            <div class="modal-dialog modal-lg modal-dialog-scrollable">
                <div class="modal-content">
                    <div class="modal-header">
                        <h5 class="modal-title" id="dashWidgetModalTitle"></h5>
                        <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="${esc(t("close", "Close"))}"></button>
                    </div>
                    <div class="modal-body"></div>
                    <div class="modal-footer">
                        <button type="button" class="btn btn-outline-secondary me-auto" data-act="back"><i class="fa-solid fa-arrow-left me-1" aria-hidden="true"></i>${esc(t("dash_back", "Back"))}</button>
                        <button type="button" class="btn btn-secondary" data-bs-dismiss="modal">${esc(t("cancel", "Cancel"))}</button>
                        <button type="button" class="btn btn-primary" data-act="ok"></button>
                    </div>
                </div>
            </div>`;
        document.body.appendChild(node);
        const bs = new bootstrap.Modal(node);
        const title = node.querySelector(".modal-title");
        const body = node.querySelector(".modal-body");
        const back = node.querySelector("[data-act=back]");
        const ok = node.querySelector("[data-act=ok]");
        let onOk = null;

        ok.addEventListener("click", () => onOk && onOk());
        back.addEventListener("click", () => openPicker());

        function openPicker() {
            title.textContent = t("dash_add_widget", "Add widget");
            back.hidden = true;
            ok.hidden = true;
            onOk = null;
            body.innerHTML = `<div class="dash-picker">${D.types().map((type) => {
                const def = D.type(type);
                const variants = (def.variants || []).map((v) => `<span class="dash-picker-variant"><i class="fa-solid ${esc(v.icon)}" aria-hidden="true"></i> ${esc(v.label())}</span>`).join("");
                return `<button type="button" class="dash-picker-item" data-type="${esc(type)}">
                    <span class="dash-picker-icon"><i class="fa-solid ${esc(def.icon || "fa-square")}" aria-hidden="true"></i></span>
                    <span class="dash-picker-text">
                        <span class="dash-picker-title">${esc(def.title ? def.title() : type)}</span>
                        <span class="dash-picker-desc">${esc(def.description ? def.description() : "")}</span>
                        ${variants ? `<span class="dash-picker-variants">${variants}</span>` : ""}
                    </span>
                </button>`;
            }).join("")}</div>`;
            body.querySelectorAll("[data-type]").forEach((btn) => btn.addEventListener("click", () => {
                openForm({ config: { id: actions.newId(btn.dataset.type), type: btn.dataset.type, width: 12 } });
            }));
            show();
            body.querySelector("[data-type]")?.focus();
        }

        // config: a new widget's; box: an existing widget to change.
        function openForm({ config, box }) {
            const isNew = !box;
            const current = isNew ? config : board.entry(box).config;
            const def = D.type(current.type);
            const variants = def.variants || [];
            const settings = current.settings || {};
            let variant = current.variant || variants[0]?.id || "";

            title.textContent = def.title ? def.title() : current.type;
            back.hidden = !isNew;
            ok.hidden = false;
            ok.innerHTML = isNew
                ? `<i class="fa-solid fa-plus me-1" aria-hidden="true"></i>${esc(t("dash_add_widget", "Add widget"))}`
                : esc(t("dash_apply", "Apply"));

            const zoneOptions = (field) => `<option value="">${esc(field.anyLabel ? field.anyLabel() : t("dash_all_zones", "All zones"))}</option>` +
                D.zones().map((z) => `<option value="${z.id}"${Number(settings[field.key]) === z.id ? " selected" : ""}>${esc(z.name)}</option>`).join("");

            const fieldHTML = (field) => {
                const show = field.showFor ? ` data-show-for="${esc(field.showFor.join(" "))}"` : "";
                const id = `dashField-${field.key}`;
                if (field.kind === "zone") {
                    return `<div class="mb-3"${show}><label class="form-label" for="${id}">${esc(t("title_zone", "Zone"))}</label>
                        <select class="form-select" id="${id}" data-key="${field.key}" data-kind="zone">${zoneOptions(field)}</select></div>`;
                }
                if (field.kind === "select") {
                    const value = settings[field.key] || field.fallback;
                    return `<div class="mb-3"${show}><label class="form-label" for="${id}">${esc(field.label())}</label>
                        <select class="form-select" id="${id}" data-key="${field.key}" data-kind="select">${field.options.map((o) =>
                            `<option value="${esc(o.value)}"${o.value === value ? " selected" : ""}>${esc(o.label())}</option>`).join("")}</select></div>`;
                }
                if (field.kind === "sensors") {
                    const chosen = new Set((settings[field.key] || []).map(Number));
                    const byZone = {};
                    for (const s of D.parts.sensorList(board.data())) (byZone[s.zone_name] = byZone[s.zone_name] || []).push(s);
                    const groups = Object.entries(byZone).map(([zone, sensors]) => `<fieldset class="dash-sensor-pick-group">
                        <legend>${esc(zone)}</legend>
                        ${sensors.map((s) => `<label class="form-check">
                            <input class="form-check-input" type="checkbox" value="${s.id}"${chosen.has(s.id) ? " checked" : ""}>
                            <span class="form-check-label">${esc(s.name)} <span class="text-muted small">${esc(D.parts.fmtReading(s))}${esc(s.unit || "")}</span></span>
                        </label>`).join("")}
                    </fieldset>`).join("");
                    return `<div class="mb-3"${show} data-key="${field.key}" data-kind="sensors" data-max="${field.max || 50}">
                        <span class="form-label d-block">${esc(t("title_sensors", "Sensors"))}</span>
                        <p class="form-text mt-0">${esc(t("dash_sensors_pick_hint", "Tick the sensors to show, in any zone. With none ticked, the widget shows every sensor in the zone above."))}${field.max ? " " + esc(t("dash_sensors_pick_max", "Up to {n}.").replace("{n}", field.max)) : ""}</p>
                        <div class="dash-sensor-pick">${groups || `<p class="text-muted small mb-0">${esc(t("dash_no_sensors_here", "No sensors to show."))}</p>`}</div>
                    </div>`;
                }
                return "";
            };

            const width = current.width || 12;
            body.innerHTML = `
                ${def.description ? `<p class="text-muted">${esc(def.description())}</p>` : ""}
                ${variants.length ? `<fieldset class="mb-3"><legend class="form-label fs-6">${esc(t("dash_widget_look", "Look"))}</legend>
                    <div class="dash-variant-pick">${variants.map((v) => `<label class="dash-variant-option">
                        <input type="radio" name="dashVariant" value="${esc(v.id)}"${v.id === variant ? " checked" : ""}>
                        <span><i class="fa-solid ${esc(v.icon)}" aria-hidden="true"></i> ${esc(v.label())}</span>
                    </label>`).join("")}</div></fieldset>` : ""}
                <div class="mb-3"><label class="form-label" for="dashField-width">${esc(t("dash_widget_width", "Width"))}</label>
                    <select class="form-select" id="dashField-width">${D.WIDTHS.map((w) =>
                        `<option value="${w}"${w === width ? " selected" : ""}>${{ 3: "25%", 4: "33%", 6: "50%", 8: "67%", 12: "100%" }[w]}</option>`).join("")}</select>
                    <div class="form-text">${esc(t("dash_width_hint", "Part-width widgets sit side by side on a wide screen; on a phone every widget is full width."))}</div></div>
                ${(def.settings || []).map(fieldHTML).join("")}`;

            body.querySelectorAll("[data-kind=sensors]").forEach((f) => {
                const boxes = [...f.querySelectorAll("input[type=checkbox]")];
                const cap = () => {
                    const full = boxes.filter((b) => b.checked).length >= Number(f.dataset.max);
                    boxes.forEach((b) => { b.disabled = full && !b.checked; });
                };
                boxes.forEach((b) => b.addEventListener("change", cap));
                cap();
            });

            const applyShowFor = () => body.querySelectorAll("[data-show-for]").forEach((f) => {
                f.hidden = !f.dataset.showFor.split(" ").includes(variant);
            });
            body.querySelectorAll("input[name=dashVariant]").forEach((r) => r.addEventListener("change", () => { variant = r.value; applyShowFor(); }));
            applyShowFor();

            onOk = () => {
                const next = { id: current.id, type: current.type, width: Number(body.querySelector("#dashField-width").value) };
                if (variant && variant !== variants[0]?.id) next.variant = variant;
                const out = {};
                body.querySelectorAll("[data-kind]").forEach((f) => {
                    if (f.closest("[data-show-for]")?.hidden) return;
                    const key = f.dataset.key;
                    if (f.dataset.kind === "zone" && f.value) out[key] = Number(f.value);
                    if (f.dataset.kind === "select" && f.value) out[key] = f.value;
                    if (f.dataset.kind === "sensors") {
                        const ids = [...f.querySelectorAll("input:checked")].map((c) => Number(c.value));
                        if (ids.length) out[key] = ids.slice(0, Number(f.dataset.max) || 50);
                    }
                });
                if (Object.keys(out).length) next.settings = out;
                bs.hide();
                if (isNew) actions.add(next); else actions.apply(box, next);
            };
            show();
        }

        function show() {
            if (!node.classList.contains("show")) bs.show();
        }

        return { openPicker, openForm };
    }
})();
