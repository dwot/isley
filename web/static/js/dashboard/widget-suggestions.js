/*
 * dashboard/widget-suggestions.js — detected waterings waiting to be
 * logged (suggestions.js), as a widget. When the layout has no such widget,
 * a banner above the widgets shows them instead, only while there are any,
 * so nobody has to customize the dashboard to see them.
 */
(function () {
    "use strict";
    const D = IsleyDashboard;
    const P = D.parts;
    const { t, el } = D;

    D.register("suggestions", {
        title: () => t("sugg_title", "Detected waterings"),
        description: () => t("dash_widget_suggestions_desc", "Waterings the soil-moisture probes picked up, to accept or dismiss."),
        icon: "fa-droplet",
        create(widgetEl) {
            const wrap = el("div", "dash-suggestions-widget");
            wrap.appendChild(P.groupHeader("fa-droplet", t("sugg_title", "Detected waterings"), "/activities", t("dash_open_log", "Open log")));
            const body = el("div");
            wrap.appendChild(body);
            widgetEl.appendChild(wrap);
            const panel = IsleySuggestions.mount(body, { empty: "notice", heading: false });
            // Pick up new detections with the dashboard's poll.
            let last = 0;
            return {
                update() {
                    if (Date.now() - last > 5 * 60 * 1000) { last = Date.now(); panel.reload(); }
                },
            };
        },
    });

    // The banner, for logged-in users whose layout has no suggestions widget.
    let banner = null;
    D.afterBuild.push((board, layout) => {
        const hasWidget = layout.widgets.some((w) => w.type === "suggestions");
        if (hasWidget || board.root.dataset.canEdit !== "true") {
            if (banner) { banner.remove(); banner = null; }
            return;
        }
        if (banner) return;
        banner = el("div", "dash-suggestions-banner");
        banner.hidden = true;
        board.root.before(banner);
        IsleySuggestions.mount(banner, { empty: "hide" });
    });
})();
