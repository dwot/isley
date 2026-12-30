/*
 * plant-care.js — when a plant is due for water or feed.
 *
 * The day limits are set in Settings; the page carries them as
 * data-water-after and data-feed-after. Everything that marks a plant as
 * due asks here, so the dashboard and the plant list always agree.
 */
(function () {
    "use strict";
    const host = document.querySelector("[data-water-after]");
    const limit = (value, fallback) => {
        const n = parseInt(value, 10);
        return n > 0 ? n : fallback;
    };
    const waterDays = limit(host?.dataset.waterAfter, 3);
    const feedDays = limit(host?.dataset.feedAfter, 5);

    // "ok" before the limit, "warn" on the day it is reached, "alert" after.
    const level = (days, max) => (days > max ? "alert" : days >= max ? "warn" : "ok");

    window.IsleyCare = {
        waterDays,
        feedDays,
        level,
        waterLevel: (days) => level(days, waterDays),
        feedLevel: (days) => level(days, feedDays),
    };
})();
