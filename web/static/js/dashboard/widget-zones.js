/*
 * dashboard/widget-zones.js — one section per zone: its streams and plant
 * cards, then its sensors (environment, AC Infinity, soil). Sensor
 * readings, plant watering/feeding days and linked-sensor badges update in
 * place after each poll, without redrawing.
 */
(function () {
    "use strict";
    const { t, el, statusLabel, trend, flash } = IsleyDashboard;

    const fmtReading = (sensor) => Number(sensor.value).toFixed(2).replace(/\.?0+$/, "") || sensor.value;
    const waterClass = (days) => days >= 4 ? "dash-ind-alert" : days >= 3 ? "dash-ind-warn" : "dash-ind-ok";
    const feedClass = (days) => days >= 6 ? "dash-ind-alert" : days >= 5 ? "dash-ind-warn" : "dash-ind-ok";
    const badgeHTML = (sensor) => {
        const tr = trend(sensor);
        return `<i class="fa-solid fa-droplet"></i> ${Number(sensor.value).toFixed(0)}${esc(sensor.unit || "")} <i class="fa-solid ${tr.icon} ${tr.cls}"></i>`;
    };

    /* ── Stream players: one plays at a time, page-wide ──────────── */
    const activePlayers = {};   // videoId → Video.js player

    function disposePlayer(videoId) {
        const player = activePlayers[videoId];
        if (player) {
            try { player.dispose(); } catch (_) { /* already disposed */ }
            delete activePlayers[videoId];
        }
    }

    // Dispose every player on unload so no stream connection lingers.
    window.addEventListener("beforeunload", () => {
        for (const id of Object.keys(activePlayers)) disposePlayer(id);
    });

    function streamCard(stream) {
        const card = el("div", "dash-stream-card");
        const imageUrl = `/uploads/streams/stream_${stream.id}_latest.jpg`;
        const videoId = `stream-${stream.id}`;

        const thumb = el("div", "dash-stream-thumb");
        thumb.id = `${videoId}-container`;

        function showThumbnail(src) {
            const img = document.createElement("img");
            img.src = src;
            img.alt = stream.name;
            img.loading = "lazy";
            img.addEventListener("error", () => { img.style.display = "none"; });
            thumb.appendChild(img);
            const overlay = el("div", "dash-stream-play");
            overlay.innerHTML = '<i class="fa-solid fa-circle-play"></i>';
            thumb.appendChild(overlay);
            return img;
        }
        showThumbnail(imageUrl).id = `${videoId}-img`;

        const label = el("div", "dash-stream-label");
        label.innerHTML = `
            <span class="dash-stream-name">${esc(stream.name)}</span>
            <div class="dash-stream-live"></div>
        `;

        card.appendChild(thumb);
        card.appendChild(label);

        // Back to the thumbnail, cache-busted for the latest grab.
        function collapsePlayer() {
            disposePlayer(videoId);
            thumb.innerHTML = "";
            thumb.classList.remove("dash-stream-thumb--playing");
            showThumbnail(imageUrl + "?t=" + Date.now());
        }

        thumb.addEventListener("click", () => {
            // While playing, Video.js has its own controls; only the stop
            // button collapses.
            if (activePlayers[videoId]) return;
            if (!stream.url || !stream.url.endsWith(".m3u8")) return;

            for (const id of Object.keys(activePlayers)) disposePlayer(id);
            document.querySelectorAll(".dash-stream-thumb--playing").forEach((other) => {
                const otherId = other.id?.replace("-container", "");
                if (otherId && otherId !== videoId) other.dispatchEvent(new CustomEvent("stream-collapse"));
            });

            thumb.classList.add("dash-stream-thumb--playing");
            thumb.innerHTML = "";

            const video = document.createElement("video");
            video.id = `${videoId}-player`;
            video.className = "video-js vjs-default-skin";
            video.controls = true;
            video.preload = "auto";
            video.setAttribute("playsinline", "");
            thumb.appendChild(video);

            const stopBtn = document.createElement("button");
            stopBtn.className = "dash-stream-stop";
            stopBtn.title = "Stop stream";
            stopBtn.innerHTML = '<i class="fa-solid fa-xmark"></i>';
            stopBtn.addEventListener("click", (ev) => {
                ev.stopPropagation();
                collapsePlayer();
            });
            thumb.appendChild(stopBtn);

            const player = videojs(`${videoId}-player`, { fluid: true, liveui: true, responsive: true });
            activePlayers[videoId] = player;
            player.src({ src: stream.url, type: "application/vnd.apple.mpegurl" });
            player.ready(function () { this.play(); });
        });

        thumb.addEventListener("stream-collapse", collapsePlayer);
        return card;
    }

    /* ── Pieces ──────────────────────────────────────────────────── */
    function zoneHeader(name, plantCount, sensorCount) {
        const div = el("div", "dash-zone-header");
        div.innerHTML = `
            <div class="dash-zone-icon"><i class="fa-solid fa-tent-arrows-down"></i></div>
            <span class="dash-zone-name">${esc(name)}</span>
            <div class="dash-zone-meta">
                ${plantCount > 0 ? `<span class="dash-zone-meta-item"><i class="fa-solid fa-seedling"></i> ${plantCount} ${t("title_plants", "plants").toLowerCase()}</span>` : ""}
                ${sensorCount > 0 ? `<span class="dash-zone-meta-item"><i class="fa-solid fa-microchip"></i> ${sensorCount} ${t("title_sensors", "sensors").toLowerCase()}</span>` : ""}
            </div>
        `;
        return div;
    }

    function groupHeader(icon, title, href, linkText) {
        const div = el("div", "dash-group-header");
        div.innerHTML = `
            <span class="dash-group-title"><i class="fa-solid ${icon}"></i> ${esc(title)}</span>
            <a href="${href}" class="dash-group-link">${esc(linkText)} <i class="fa-solid fa-arrow-right" style="font-size:0.65rem;margin-left:2px;"></i></a>
        `;
        return div;
    }

    function sensorChip(sensor) {
        const chip = el("div", "dash-sensor-chip");
        chip.style.cursor = "pointer";
        chip.dataset.id = sensor.id;
        const tr = trend(sensor);

        let typeDot = "";
        if ((sensor.type || "").startsWith("ACIP")) {
            typeDot = `<span class="dash-sensor-type-dot dash-dot-acip" title="AC Infinity"></span>`;
        } else if ((sensor.type || "").startsWith("Soil")) {
            typeDot = `<span class="dash-sensor-type-dot dash-dot-soil" title="EcoWitt Soil"></span>`;
        }

        chip.innerHTML = `
            <div class="dash-sensor-label-row">
                ${typeDot}
                <span class="dash-sensor-label">${esc(sensor.name)}</span>
            </div>
            <div class="dash-sensor-value">
                <span class="dash-sensor-reading">${fmtReading(sensor)}</span>
                <span class="dash-sensor-unit">${esc(sensor.unit || "")}</span>
            </div>
            <div class="dash-sensor-trend ${tr.cls}"><i class="fa-solid ${tr.icon}"></i></div>
        `;
        chip.addEventListener("click", () => { window.location.href = `/graph/${sensor.id}`; });
        return chip;
    }

    function plantCard(plant, linkedSensors) {
        const link = el("a", "dash-pc");
        link.href = `/plant/${plant.id}`;
        link.dataset.plantId = plant.id;

        const status = (plant.status || "").toLowerCase();
        const label = statusLabel(status) || plant.status || "";
        const waterDays = plant.days_since_last_watering ?? 0;
        const feedDays = plant.days_since_last_feeding ?? 0;
        const weekDay = `${t("title_week", "Wk")} ${plant.current_week} / ${t("title_day", "Day")} ${plant.current_day}`;
        const breederSep = plant.breeder_name ? ` · ${esc(plant.breeder_name)}` : "";

        let sensorBadges = "";
        if (linkedSensors && linkedSensors.length > 0) {
            const badges = linkedSensors.map((s) => {
                const tr = trend(s);
                return `<span class="dash-pc-sensor" data-sensor-id="${s.id}" title="${esc(s.name)}">
                    <i class="fa-solid fa-droplet"></i> ${Number(s.value).toFixed(0)}${esc(s.unit || "")}
                    <i class="fa-solid ${tr.icon} ${tr.cls}"></i>
                </span>`;
            }).join("");
            sensorBadges = `<div class="dash-pc-sensors">${badges}</div>`;
        }

        link.innerHTML = `
            <div class="dash-pc-top">
                <span class="dash-pc-name">${esc(plant.name)}</span>
                <span class="dash-pc-status dash-status-${status || "default"}">${esc(label)}</span>
            </div>
            <span class="dash-pc-strain">${esc(plant.strain_name || "")}${breederSep}</span>
            ${sensorBadges}
            <div class="dash-pc-bottom">
                <span class="dash-pc-stat"><i class="fa-solid fa-calendar-day"></i> ${weekDay}</span>
                <div class="dash-pc-indicators">
                    <span class="dash-pc-ind dash-pc-ind-water ${waterClass(waterDays)}"><i class="fa-solid fa-droplet"></i> ${waterDays}d</span>
                    <span class="dash-pc-ind dash-pc-ind-feed ${feedClass(feedDays)}"><i class="fa-solid fa-flask"></i> ${feedDays}d</span>
                </div>
            </div>
        `;
        return link;
    }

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

    /* ── Updates after a poll ────────────────────────────────────── */
    function update(box, data) {
        const lookup = data.sensorLookup();

        box.querySelectorAll(".dash-sensor-chip[data-id]").forEach((chip) => {
            const sensor = lookup[chip.dataset.id];
            if (!sensor) return;
            const reading = chip.querySelector(".dash-sensor-reading");
            const unit = chip.querySelector(".dash-sensor-unit");
            const trendEl = chip.querySelector(".dash-sensor-trend");
            const val = fmtReading(sensor);
            if (reading && reading.textContent !== String(val)) {
                reading.textContent = val;
                flash(chip, "dash-updated");
            }
            if (unit) unit.textContent = sensor.unit || "";
            if (trendEl) {
                const tr = trend(sensor);
                trendEl.className = `dash-sensor-trend ${tr.cls}`;
                trendEl.innerHTML = `<i class="fa-solid ${tr.icon}"></i>`;
            }
        });

        box.querySelectorAll(".dash-pc[data-plant-id]").forEach((card) => {
            const plantId = parseInt(card.dataset.plantId, 10);
            const plant = data.plants.find((p) => p.id === plantId);
            if (!plant) return;

            const waterDays = plant.days_since_last_watering ?? 0;
            const feedDays = plant.days_since_last_feeding ?? 0;
            const waterInd = card.querySelector(".dash-pc-ind-water");
            const feedInd = card.querySelector(".dash-pc-ind-feed");
            if (waterInd) {
                waterInd.className = `dash-pc-ind dash-pc-ind-water ${waterClass(waterDays)}`;
                waterInd.innerHTML = `<i class="fa-solid fa-droplet"></i> ${waterDays}d`;
            }
            if (feedInd) {
                feedInd.className = `dash-pc-ind dash-pc-ind-feed ${feedClass(feedDays)}`;
                feedInd.innerHTML = `<i class="fa-solid fa-flask"></i> ${feedDays}d`;
            }

            card.querySelectorAll(".dash-pc-sensors .dash-pc-sensor[data-sensor-id]").forEach((badge) => {
                const sensor = lookup[badge.dataset.sensorId];
                if (!sensor) return;
                const html = badgeHTML(sensor);
                if (badge.innerHTML !== html) {
                    badge.innerHTML = html;
                    flash(badge, "dash-badge-updated");
                }
            });
        });
    }

    IsleyDashboard.register("zones", {
        title: () => t("dash_widget_zones", "Zones"),
        icon: "fa-tent-arrows-down",
        hideWhenEmpty: true,
        create(widgetEl, config, data) {
            const box = el("div");
            const zones = data.zones();
            for (const name of Object.keys(zones)) box.appendChild(zoneSection(name, zones[name]));
            widgetEl.appendChild(box);
            return {
                update: (next) => update(box, next),
                // Stop any stream playing in this widget.
                destroy() {
                    box.querySelectorAll(".dash-stream-thumb").forEach((thumb) => {
                        disposePlayer(thumb.id.replace("-container", ""));
                    });
                },
            };
        },
    });
})();
