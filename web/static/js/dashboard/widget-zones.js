/*
 * dashboard/widget-zones.js — one section per zone (or just the zone
 * picked in its settings): its streams and plant cards, then its sensors
 * (environment, AC Infinity, soil). Readings, watering/feeding days and
 * linked-sensor badges update in place after each poll.
 */
(function () {
    "use strict";
    const { t, el } = IsleyDashboard;
    const P = IsleyDashboard.parts;
    const { zoneHeader, groupHeader, streamCard, plantCard, sensorChip } = P;

    function zoneSection(name, z) {
        const section = el("div", "dash-zone");

        const allSensors = [];
        for (const devSensors of Object.values(z.sensors)) allSensors.push(...devSensors);

        // Sensors linked to a plant show on its card; the rest get chips.
        const linkedByPlant = {};
        const unlinked = [];
        for (const sensor of allSensors) {
            if (sensor.plant_name) (linkedByPlant[sensor.plant_name] = linkedByPlant[sensor.plant_name] || []).push(sensor);
            else unlinked.push(sensor);
        }

        section.appendChild(zoneHeader(name, z.plants.length, allSensors.length));
        const content = el("div", "dash-zone-content");

        if (z.plants.length > 0 || z.streams.length > 0) {
            const top = el("div");
            if (z.plants.length > 0) {
                top.appendChild(groupHeader("fa-cannabis", t("title_plants", "Plants"), "/plants", t("dash_view_all", "View all")));
            }
            const grid = el("div", "dash-top-grid");
            for (const stream of z.streams) {
                const wrapper = el("div", "dash-top-stream");
                wrapper.appendChild(streamCard(stream));
                grid.appendChild(wrapper);
            }
            for (const plant of z.plants) grid.appendChild(plantCard(plant, linkedByPlant[plant.name] || []));
            top.appendChild(grid);
            content.appendChild(top);
        }

        if (unlinked.length > 0) {
            const sensorDiv = el("div");
            const allIds = unlinked.map((s) => s.id).join(",");
            sensorDiv.appendChild(groupHeader("fa-microchip", t("title_sensors", "Sensors"), `/graph/${allIds}`, t("dash_view_graphs", "View graphs")));

            const buckets = { Other: [], ACIP: [], Soil: [] };
            for (const sensor of unlinked) {
                const type = sensor.type || "";
                if (type.startsWith("Soil")) buckets.Soil.push(sensor);
                else if (type.startsWith("ACIP")) buckets.ACIP.push(sensor);
                else buckets.Other.push(sensor);
            }
            const bucketNames = {
                Other: t("title_group_other", "Environment"),
                ACIP: t("title_group_acip", "AC Infinity"),
                Soil: t("title_group_soil", "Soil"),
            };

            const wrap = el("div", "dash-sensor-groups");
            const active = ["Other", "ACIP", "Soil"].filter((k) => buckets[k].length > 0);
            for (const key of active) {
                const group = el("div", "dash-sensor-bucket");
                group.style.flexGrow = buckets[key].length;
                if (active.length > 1) {
                    const label = el("div", "dash-sensor-sublabel");
                    label.textContent = bucketNames[key];
                    group.appendChild(label);
                }
                const strip = el("div", "dash-sensor-strip");
                for (const sensor of buckets[key]) strip.appendChild(sensorChip(sensor));
                group.appendChild(strip);
                wrap.appendChild(group);
            }
            sensorDiv.appendChild(wrap);
            content.appendChild(sensorDiv);
        }

        section.appendChild(content);
        return section;
    }

    IsleyDashboard.register("zones", {
        title: () => t("dash_widget_zones", "Zones"),
        description: () => t("dash_widget_zones_desc", "Each zone's cameras, plants and sensors, as on the standard dashboard."),
        icon: "fa-tent-arrows-down",
        settings: [{ key: "zone_id", kind: "zone", anyLabel: () => t("dash_all_zones", "All zones") }],
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const box = el("div");
            const zones = data.zones();
            const only = IsleyDashboard.zoneName(config.settings?.zone_id);
            if (config.settings?.zone_id && !only) {
                box.appendChild(IsleyDashboard.notice(t("dash_zone_missing", "The zone this widget showed no longer exists.")));
            }
            for (const name of Object.keys(zones)) {
                if (only && name !== only) continue;
                box.appendChild(zoneSection(name, zones[name]));
            }
            widgetEl.appendChild(box);
            return {
                update: (next) => P.updateCards(box, next),
                // Stop any stream playing in this widget.
                destroy() {
                    box.querySelectorAll(".dash-stream-thumb").forEach((thumb) => {
                        P.disposePlayer(thumb.id.replace("-container", ""));
                    });
                },
            };
        },
    });
})();
