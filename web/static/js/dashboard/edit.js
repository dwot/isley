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
                <div class="dropdown">
                    <button type="button" class="btn btn-sm btn-outline-primary dropdown-toggle" data-bs-toggle="dropdown" aria-expanded="false">
                        <i class="fa-solid fa-plus me-1" aria-hidden="true"></i>${esc(t("dash_add_widget", "Add widget"))}
                    </button>
                    <ul class="dropdown-menu dash-add-menu"></ul>
                </div>
                <button type="button" class="btn btn-sm btn-outline-danger" data-act="reset">${esc(t("dash_reset_layout", "Reset to default"))}</button>
                <button type="button" class="btn btn-sm btn-outline-secondary" data-act="cancel">${esc(t("cancel", "Cancel"))}</button>
                <button type="button" class="btn btn-sm btn-primary" data-act="save"><i class="fa-solid fa-floppy-disk me-1" aria-hidden="true"></i>${esc(t("dash_save_layout", "Save layout"))}</button>
            </div>`;
        root.before(bar);

        const menu = bar.querySelector(".dash-add-menu");
        menu.innerHTML = D.types().map((type) => {
            const def = D.type(type);
            return `<li><button type="button" class="dropdown-item" data-type="${esc(type)}">
                <i class="fa-solid ${esc(def.icon || "fa-square")} fa-fw me-2" aria-hidden="true"></i>${esc(def.title ? def.title() : type)}</button></li>`;
        }).join("");
        menu.addEventListener("click", (e) => {
            const item = e.target.closest("[data-type]");
            if (!item) return;
            const box = board.add({ id: newId(item.dataset.type), type: item.dataset.type, width: 12 });
            addTools(box);
            box.scrollIntoView({ behavior: "smooth", block: "center" });
            box.querySelector(".dash-widget-handle")?.focus({ preventScroll: true });
        });

        bar.addEventListener("click", (e) => {
            const act = e.target.closest("[data-act]")?.dataset.act;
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
                <button type="button" class="dash-widget-btn" data-move="-1" aria-label="${esc(t("dash_move_up", "Move up"))}: ${esc(name)}" title="${esc(t("dash_move_up", "Move up"))}"><i class="fa-solid fa-arrow-up" aria-hidden="true"></i></button>
                <button type="button" class="dash-widget-btn" data-move="1" aria-label="${esc(t("dash_move_down", "Move down"))}: ${esc(name)}" title="${esc(t("dash_move_down", "Move down"))}"><i class="fa-solid fa-arrow-down" aria-hidden="true"></i></button>
                <button type="button" class="dash-widget-btn dash-widget-remove" aria-label="${esc(t("dash_remove_widget", "Remove"))}: ${esc(name)}" title="${esc(t("dash_remove_widget", "Remove"))}"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>`;
            box.prepend(tools);

            tools.querySelector("select").addEventListener("change", (e) => board.setWidth(box, Number(e.target.value)));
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
})();
