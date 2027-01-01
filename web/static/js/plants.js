document.addEventListener("DOMContentLoaded", () => {
    const cardsContainer = document.getElementById("plantsCards");
    const tableWrap = document.getElementById("plantsTable");
    const tableBody = document.getElementById("plantsTableBody");
    const emptyState = document.getElementById("emptyState");
    const searchInput = document.getElementById("searchPlants");
    const filterZone = document.getElementById("filterZone");
    const filterZoneGroup = document.getElementById("filterZoneGroup");
    const filterBreeder = document.getElementById("filterBreeder");
    const filterBreederGroup = document.getElementById("filterBreederGroup");
    const filterStatus = document.getElementById("filterStatus");
    const filterStatusGroup = document.getElementById("filterStatusGroup");
    const sortBy = document.getElementById("sortBy");
    const clearBtn = document.getElementById("clearFilters");
    const resultCount = document.getElementById("resultCount");
    const viewButtons = document.querySelectorAll(".view-button");
    const headerDynamic1 = document.getElementById("dynamicHeader1");
    const headerDynamic2 = document.getElementById("dynamicHeader2");
    const headerActions = document.getElementById("dynamicHeaderActions");

    // The page says whether this visitor may edit, and the statuses a plant
    // can be given.
    const page = document.getElementById("plantsPage");
    const canEdit = page.dataset.canEdit === "true";
    // Harvest weights arrive in grams; this is the unit to show them in first.
    const weightUnit = page.dataset.weightUnit || "g";
    let parsedStatusOptions = [];
    try { parsedStatusOptions = JSON.parse(page.dataset.statuses || "[]"); } catch (e) { /* none */ }
    const statusOptions = Array.isArray(parsedStatusOptions) ? parsedStatusOptions : [];
    const statusIdByName = new Map(statusOptions.map(s => [s.status, s.id]));

    let currentView = "living";
    let allPlants = [];

    // ----- Table header sort click -----
    const sortableTable = new IsleySortableTable(sortBy, {
        prefix: "pt",
        headerToDropdown: {
            name:   { asc: "name-asc",   desc: "name-desc" },
            strain: { asc: "strain-asc", desc: "strain-desc" },
            zone:   { asc: "zone-asc",   desc: "zone-desc" },
            status: { asc: "status-asc", desc: "status-desc" },
            // col1 is harvest weight in the harvested view, plant age otherwise
            col1:   () => currentView === "harvested"
                        ? { asc: "weight-asc", desc: "weight-desc" }
                        : { asc: "day-asc",    desc: "day-desc" },
            col2:   { asc: "day-asc", desc: "day-desc" },
        },
        dropdownToHeader: {
            name: "name", strain: "strain", zone: "zone", status: "status", weight: "col1",
            day: () => currentView === "harvested" ? "col2"
                     : currentView === "dead"      ? "col1"
                     : ["col1", "col2"],
        },
        onChange: applyFilters,
    });

    list.layoutToggle({ cardsEl: cardsContainer, tableEl: tableWrap, storageKey: "plantsLayout" });

    // ----- Fetch plants -----
    async function fetchPlants(view, checkIfEmpty = false) {
        cardsContainer.innerHTML = `<div class="text-center py-5" style="flex-basis:100%"><div class="spinner-border text-primary" role="status"></div></div>`;
        tableBody.innerHTML = `<tr><td colspan="7" class="text-center py-4"><div class="spinner-border text-primary" role="status"></div></td></tr>`;
        try {
            const res = await fetch(`/plants/${view}`);
            allPlants = await res.json() || [];

            // If this is the initial load and there are no living plants, switch to harvested
            if (checkIfEmpty && allPlants.length === 0 && view === "living") {
                currentView = "harvested";
                viewButtons.forEach(b => b.classList.remove("active"));
                viewButtons.forEach(b => {
                    if (b.dataset.view === "harvested") b.classList.add("active");
                });
                return fetchPlants("harvested", false);
            }

            updateHeaders(view);
            // updateHeaders rewrites the dynamic column labels, so redraw the sort arrows.
            sortableTable.refreshIcons();
            populateFilters();
            applyFilters();
        } catch (e) {
            cardsContainer.innerHTML = `<p class="text-danger text-center" style="flex-basis:100%">${esc(uiMessages.t('failed_to_load_plants', 'Failed to load plants.'))}</p>`;
            tableBody.innerHTML = `<tr><td colspan="7" class="text-danger text-center">${esc(uiMessages.t('failed_to_load_plants', 'Failed to load plants.'))}</td></tr>`;
        }
    }

    // ----- Update table headers based on view -----
    // A harvest weight that flips between grams and ounces when clicked
    // (weight-units.js does the flipping).
    function weightStat(grams) {
        if (!grams) return "—";
        const hint = esc(uiMessages.t("weight_toggle_hint", ""));
        return `<span class="isley-weight-toggle" role="button" tabindex="0" data-isley-weight data-grams="${grams}" data-unit="${weightUnit}" title="${hint}">${IsleyWeight.format(grams, weightUnit)}</span>`;
    }

    const sortIcon = ' <i class="fa-solid fa-sort ms-1 text-muted"></i>';
    function updateHeaders(view) {
        if (view === "harvested") {
            headerDynamic1.innerHTML = uiMessages.t("harvest_weight") + sortIcon;
            headerDynamic2.innerHTML = uiMessages.t("harvest_date") + sortIcon;
            headerDynamic2.style.display = "";
            if (headerActions) headerActions.style.display = "";
        } else if (view === "dead") {
            headerDynamic1.innerHTML = uiMessages.t("dead_date") + sortIcon;
            headerDynamic2.style.display = "none";
            if (headerActions) headerActions.style.display = "none";
        } else {
            headerDynamic1.innerHTML = uiMessages.t("current_week") + sortIcon;
            headerDynamic2.innerHTML = uiMessages.t("current_day") + sortIcon;
            headerDynamic2.style.display = "";
            if (headerActions) headerActions.style.display = "";
        }
    }

    // ----- Populate filter dropdowns -----
    function populateFilters() {
        // Zone filter — only relevant for living plants
        if (currentView === "living") {
            filterZoneGroup.style.display = "";
            populateFilter(filterZone, allPlants, "zone_name");
        } else {
            filterZoneGroup.style.display = "none";
            filterZone.value = "";
        }

        populateFilter(filterBreeder, allPlants, "breeder_name");
        populateFilter(filterStatus, allPlants, "status", undefined, statusLabel);

        // Hide sort options that only make sense in one view; fall back to Name A–Z if one is selected
        const viewOnlySorts = { "water-desc": "living", "weight-desc": "harvested", "weight-asc": "harvested" };
        Object.entries(viewOnlySorts).forEach(([value, view]) => {
            const opt = sortBy.querySelector(`option[value="${value}"]`);
            if (opt) opt.style.display = currentView === view ? "" : "none";
        });
        if (viewOnlySorts[sortBy.value] && viewOnlySorts[sortBy.value] !== currentView) {
            sortableTable.resetToDefault("name-asc");
        }
    }

    // ----- Filter + Sort -----
    // The value a sort key stands for. The header columns col1 and col2, and
    // the "day" dropdown option, mean different things in different views
    // (see headerToDropdown/dropdownToHeader above), so they resolve here.
    function plantSortValue(p, key) {
        switch (key) {
            case "name":   return p.name;
            case "strain": return p.strain_name;
            case "zone":   return p.zone_name;
            case "status": return p.status;
            case "weight": return p.harvest_weight;
            // A plant that has never been watered counts as the longest ago.
            case "water":  return p.days_since_last_watering ?? Infinity;
            case "day":    return currentView === "harvested" || currentView === "dead" ? p.harvest_date : p.current_day;
            case "col1":   return currentView === "dead" ? p.harvest_date
                                : currentView === "harvested" ? p.harvest_weight
                                : p.current_day;
            case "col2":   return currentView === "harvested" ? p.harvest_date : p.current_day;
            default:       return null;
        }
    }

    function applyFilters() {
        let data = [...allPlants];
        const query = searchInput.value.toLowerCase().trim();
        const zone = filterZone.value;
        const breeder = filterBreeder.value;
        const status = filterStatus.value;

        data = list.filterByText(data, query, ["name", "strain_name", "breeder_name", "zone_name"]);
        data = list.filterBySelect(data, zone, "zone_name");
        data = list.filterBySelect(data, breeder, "breeder_name");
        data = list.filterBySelect(data, status, "status");

        // Use table header sort if active, otherwise use dropdown
        const { key: sortKey, asc: sortAsc } = sortableTable.getSort();
        data = list.sort(data, sortKey, sortAsc, plantSortValue);

        resultCount.textContent = pluralize(data.length, "plant");

        if (data.length === 0) {
            cardsContainer.innerHTML = "";
            tableBody.innerHTML = "";
            emptyState.style.display = "flex";
            return;
        }
        emptyState.style.display = "none";
        renderCards(data);
        renderTable(data);
    }

    // ----- Status badge helper -----
    const statusLabel = (status) => uiMessages.t(`${String(status).toLowerCase()}_label`, status);
    function statusBadge(status) {
        const cls = {
            "Germination": "pc-status-germ",
            "Seedling": "pc-status-seed",
            "Vegetative": "pc-status-veg",
            "Flowering": "pc-status-flower",
            "Drying": "pc-status-dry",
            "Curing": "pc-status-cure",
            "Success": "pc-status-harvest",
            "Dead": "pc-status-dead"
        }[status] || "pc-status-default";
        return `<span class="pc-status-badge ${cls}">${esc(statusLabel(status))}</span>`;
    }

    // ----- Render card grid -----
    function renderCards(data) {
        cardsContainer.innerHTML = data.map(p => {
            const dayInfo = currentView === "harvested"
                ? `<span class="pc-stat"><i class="fa-solid fa-weight-scale me-1"></i>${weightStat(p.harvest_weight)}</span>`
                : currentView === "dead"
                ? `<span class="pc-stat"><i class="fa-solid fa-calendar-xmark me-1"></i>${IsleyTime.formatDate(p.harvest_date) || "—"}</span>`
                : `<span class="pc-stat"><i class="fa-solid fa-calendar-day me-1"></i>${esc(uiMessages.t('title_day', 'Day'))} ${p.current_day || "—"}</span>
                   <span class="pc-stat"><i class="fa-solid fa-clock me-1"></i>${esc(uiMessages.t('title_week', 'Week'))} ${p.current_week || "—"}</span>`;

            const waterInfo = (currentView === "living" && p.days_since_last_watering != null && p.days_since_last_watering >= 0)
                ? `<span class="pc-water-indicator${IsleyCare.waterLevel(p.days_since_last_watering) !== "ok" ? " pc-water-warn" : ""}"><i class="fa-solid fa-droplet me-1"></i>${p.days_since_last_watering}d</span>`
                : "";

            const feedInfo = (currentView === "living" && p.days_since_last_feeding != null && p.days_since_last_feeding >= 0)
                ? `<span class="pc-feed-indicator${IsleyCare.feedLevel(p.days_since_last_feeding) !== "ok" ? " pc-feed-warn" : ""}"><i class="fa-solid fa-flask me-1"></i>${p.days_since_last_feeding}d</span>`
                : "";

            const typeBadge = p.autoflower
                ? `<span class="strain-badge-auto" style="font-size:0.65rem;padding:0.15em 0.5em"><i class="fa-solid fa-bolt me-1"></i>${esc(uiMessages.t('title_auto', 'Auto'))}</span>`
                : p.flowering_type === "fast"
                ? `<span class="strain-badge-fast" style="font-size:0.65rem;padding:0.15em 0.5em"><i class="fa-solid fa-forward me-1"></i>${esc(uiMessages.t('badge_fast', 'Fast'))}</span>`
                : `<span class="strain-badge-photo" style="font-size:0.65rem;padding:0.15em 0.5em"><i class="fa-solid fa-sun me-1"></i>${esc(uiMessages.t('badge_photo', 'Photo'))}</span>`;

            const cloneBadge = p.clone
                ? `<span class="pc-clone-badge"><i class="fa-solid fa-clone me-1"></i>${esc(uiMessages.t('plant_preview_clone', 'Clone'))}</span>`
                : "";

            const isTerminal = /^(dead|success|drying|curing)$/i.test(p.status);
            const flowerDays = (p.flowering_days && !isTerminal)
                ? `<span class="pc-stat pc-flower-days"><i class="fa-solid fa-fire me-1"></i>F${p.flowering_days}</span>`
                : "";

            const quickActions = (canEdit && currentView === "living") ? `
                <div class="pc-quick-actions">
                    <button type="button" class="pc-action-btn plant-status-edit" data-id="${p.id}" data-status-id="${statusIdByName.get(p.status) || ""}" data-name="${encodeURIComponent(p.name || "")}" title="${esc(uiMessages.t("change_status"))}">
                        <i class="fa-solid fa-pen-to-square"></i>
                    </button>
                    <button type="button" class="pc-action-btn plant-measurement-add" data-id="${p.id}" data-name="${encodeURIComponent(p.name || "")}" title="${esc(uiMessages.t("add_measurement"))}">
                        <i class="fa-solid fa-ruler-combined"></i>
                    </button>
                    <button type="button" class="pc-action-btn plant-activity-add" data-id="${p.id}" data-name="${encodeURIComponent(p.name || "")}" title="${esc(uiMessages.t("add_activity"))}">
                        <i class="fa-solid fa-clipboard-list"></i>
                    </button>
                </div>` : "";

            return `
            <div class="pc-card-link" data-href="/plant/${p.id}">
                <div class="pc-card">
                    <div class="pc-card-header">
                        <div class="pc-card-title-row">
                            <h2 class="h5 pc-name">${esc(p.name)}</h2>
                            ${quickActions}
                        </div>
                        <div class="pc-subtitle">
                            <span class="pc-strain">${esc(p.strain_name || uiMessages.t('title_unknown', 'Unknown'))}</span>
                            <span class="pc-breeder">${esc(p.breeder_name || "")}</span>
                        </div>
                    </div>
                    <div class="pc-card-body">
                        <div class="pc-info-row">
                            <span class="pc-zone"><i class="fa-solid fa-location-dot me-1"></i>${esc(p.zone_name || "—")}</span>
                            ${statusBadge(p.status)}
                        </div>
                        <div class="pc-info-row">
                            ${cloneBadge}
                            ${typeBadge}
                            ${flowerDays}
                        </div>
                    </div>
                    <div class="pc-card-footer">
                        <div class="pc-meta-left">
                            ${dayInfo}
                        </div>
                        <div class="pc-meta-right">
                            ${waterInfo}
                            ${feedInfo}
                        </div>
                    </div>
                </div>
            </div>`;
        }).join("");
    }

    // ----- Render table -----
    function renderTable(data) {
        tableBody.innerHTML = data.map(p => {
            let col1 = "", col2 = "";
            if (currentView === "harvested") {
                col1 = weightStat(p.harvest_weight);
                col2 = IsleyTime.formatDate(p.harvest_date) || "—";
            } else if (currentView === "dead") {
                col1 = IsleyTime.formatDate(p.harvest_date) || "—";
                col2 = "";
            } else {
                col1 = `${esc(uiMessages.t('title_week', 'Week'))} ${p.current_week || "—"}`;
                col2 = `${esc(uiMessages.t('title_day', 'Day'))} ${p.current_day || "—"}`;
            }

            const waterBadge = (currentView === "living" && p.days_since_last_watering != null && p.days_since_last_watering >= 0)
                ? `<span class="pc-water-indicator${IsleyCare.waterLevel(p.days_since_last_watering) !== "ok" ? " pc-water-warn" : ""}" style="font-size:0.72rem;margin-left:0.5rem"><i class="fa-solid fa-droplet me-1"></i>${p.days_since_last_watering}d</span>`
                : "";

            let actionsHtml = "";
            if (canEdit && currentView === "living") {
                actionsHtml = `
                <td class="text-center">
                    <div class="d-inline-flex gap-1">
                        <button type="button" class="btn btn-sm btn-outline-secondary btn-icon-action plant-status-edit" data-id="${p.id}" data-status-id="${statusIdByName.get(p.status) || ""}" data-name="${encodeURIComponent(p.name || "")}">
                            <i class="fa-solid fa-pen-to-square"></i>
                        </button>
                        <button type="button" class="btn btn-sm btn-outline-primary btn-icon-action plant-measurement-add" data-id="${p.id}" data-name="${encodeURIComponent(p.name || "")}">
                            <i class="fa-solid fa-ruler-combined"></i>
                        </button>
                        <button type="button" class="btn btn-sm btn-outline-success btn-icon-action plant-activity-add" data-id="${p.id}" data-name="${encodeURIComponent(p.name || "")}">
                            <i class="fa-solid fa-clipboard-list"></i>
                        </button>
                    </div>
                </td>`;
            } else if (canEdit && currentView === "harvested") {
                actionsHtml = `
                <td class="text-center">
                    <button type="button" class="btn btn-sm btn-outline-secondary btn-icon-action plant-status-edit" data-id="${p.id}" data-status-id="${statusIdByName.get(p.status) || ""}" data-name="${encodeURIComponent(p.name || "")}">
                        <i class="fa-solid fa-pen-to-square"></i>
                    </button>
                </td>`;
            }

            return `<tr class="pt-row" data-href="/plant/${p.id}">
                <td>
                    <a href="/plant/${p.id}" class="pt-plant-name">${esc(p.name)}</a>
                    ${p.clone ? `<span class="pc-clone-badge ms-1" style="font-size:0.65rem">${esc(uiMessages.t('plant_preview_clone', 'Clone'))}</span>` : ""}
                    ${waterBadge}
                </td>
                <td class="pt-cell-strain">
                    ${esc(p.strain_name || "")}
                    ${p.strain_url ? ` <a href="${esc(p.strain_url)}" target="_blank" class="text-muted" style="font-size:0.75rem"><i class="fa-solid fa-arrow-up-right-from-square"></i></a>` : ""}
                    <div class="pt-short-desc">${esc(p.breeder_name || "")}</div>
                </td>
                <td>${esc(p.zone_name || "")}</td>
                <td>${statusBadge(p.status)}</td>
                <td>${col1}</td>
                <td${currentView === 'dead' ? ' style="display:none"' : ''}>${col2}</td>
                ${actionsHtml}
            </tr>`;
        }).join("");
    }

    // ----- Card click delegation -----
    cardsContainer.addEventListener("click", (e) => {
        // Quick action button clicks should not navigate
        if (e.target.closest(".pc-action-btn")) return;
        const card = e.target.closest(".pc-card-link");
        if (card && card.dataset.href) {
            window.location = card.dataset.href;
        }
    });

    // ----- Table row click delegation -----
    tableWrap.addEventListener("click", (e) => {
        if (e.target.closest(".btn-icon-action") || e.target.closest("a")) return;
        const row = e.target.closest(".pt-row");
        if (row && row.dataset.href) {
            window.location = row.dataset.href;
        }
    });

    // ----- Quick action modal handling -----
    const quickStatusModalEl = document.getElementById("quickStatusModal");
    const quickStatusForm = document.getElementById("quickStatusForm");
    const quickStatusPlantIdInput = document.getElementById("quickStatusPlantId");
    const quickStatusPlantNameInput = document.getElementById("quickStatusPlantName");
    const quickStatusSelect = document.getElementById("quickStatusSelect");
    const quickStatusDate = document.getElementById("quickStatusDate");
    const quickStatusModal = quickStatusModalEl && window.bootstrap ? new bootstrap.Modal(quickStatusModalEl) : null;

    const quickMeasurementModalEl = document.getElementById("quickMeasurementModal");
    const quickMeasurementForm = document.getElementById("quickMeasurementForm");
    const quickMeasurementPlantIdInput = document.getElementById("quickMeasurementPlantId");
    const quickMeasurementPlantNameInput = document.getElementById("quickMeasurementPlantName");
    const quickMeasurementModal = quickMeasurementModalEl && window.bootstrap ? new bootstrap.Modal(quickMeasurementModalEl) : null;

    const quickActivityModalEl = document.getElementById("quickActivityModal");
    const quickActivityForm = document.getElementById("quickActivityForm");
    const quickActivityPlantIdInput = document.getElementById("quickActivityPlantId");
    const quickActivityPlantNameInput = document.getElementById("quickActivityPlantName");
    const quickActivityModal = quickActivityModalEl && window.bootstrap ? new bootstrap.Modal(quickActivityModalEl) : null;

    // Delegate quick action handlers (works for both card and table views)
    document.addEventListener("click", (e) => {
        const statusBtn = e.target.closest(".plant-status-edit");
        if (statusBtn && quickStatusModal) {
            e.stopPropagation();
            quickStatusPlantIdInput.value = statusBtn.dataset.id;
            quickStatusPlantNameInput.value = decodeURIComponent(statusBtn.dataset.name || "");
            if (statusBtn.dataset.statusId) quickStatusSelect.value = statusBtn.dataset.statusId;
            quickStatusDate.value = IsleyTime.nowInput();
            quickStatusModal.show();
            return;
        }

        const measBtn = e.target.closest(".plant-measurement-add");
        if (measBtn && quickMeasurementModal) {
            e.stopPropagation();
            quickMeasurementPlantIdInput.value = measBtn.dataset.id;
            quickMeasurementPlantNameInput.value = decodeURIComponent(measBtn.dataset.name || "");
            document.getElementById("quickMeasurementValue").value = "";
            document.getElementById("quickMeasurementDate").value = IsleyTime.nowInput();
            quickMeasurementModal.show();
            return;
        }

        const actBtn = e.target.closest(".plant-activity-add");
        if (actBtn && quickActivityModal) {
            e.stopPropagation();
            quickActivityPlantIdInput.value = actBtn.dataset.id;
            quickActivityPlantNameInput.value = decodeURIComponent(actBtn.dataset.name || "");
            document.getElementById("quickActivityNote").value = "";
            document.getElementById("quickActivityDate").value = IsleyTime.nowInput();
            quickActivityModal.show();
            return;
        }
    });

    // Quick status form submission
    if (canEdit && quickStatusForm) {
        quickStatusForm.addEventListener("submit", (e) => {
            e.preventDefault();
            const plantId = Number(quickStatusPlantIdInput.value);
            const statusId = Number(quickStatusSelect.value);
            const date = quickStatusDate.value;
            if (!plantId || !statusId) return;

            fetch("/plant/status", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ plant_id: plantId, status_id: statusId, date: date || IsleyTime.nowInput() }),
            })
            .then(r => { if (!r.ok) throw new Error(); return r.json(); })
            .then(() => { if (quickStatusModal) quickStatusModal.hide(); fetchPlants(currentView); })
            .catch(() => uiMessages.showToast(uiMessages.t("failed_to_change_status", "Failed to update status"), "danger"));
        });
    }

    // Quick measurement form submission
    if (canEdit && quickMeasurementForm) {
        quickMeasurementForm.addEventListener("submit", (e) => {
            e.preventDefault();
            const plantId = Number(quickMeasurementPlantIdInput.value);
            const metricId = Number(document.getElementById("quickMeasurementMetric").value);
            const value = Number(document.getElementById("quickMeasurementValue").value);
            const date = document.getElementById("quickMeasurementDate").value;
            if (!plantId || !metricId || Number.isNaN(value)) return;

            fetch("/plantMeasurement", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ plant_id: plantId, metric_id: metricId, value: value, date: date || IsleyTime.nowInput() }),
            })
            .then(r => { if (!r.ok) throw new Error(); return r.json(); })
            .then(() => { if (quickMeasurementModal) quickMeasurementModal.hide(); fetchPlants(currentView); })
            .catch(() => uiMessages.showToast(uiMessages.t("failed_to_add_measurement", "Failed to add measurement"), "danger"));
        });
    }

    // Quick activity form submission
    if (canEdit && quickActivityForm) {
        quickActivityForm.addEventListener("submit", (e) => {
            e.preventDefault();
            const plantId = Number(quickActivityPlantIdInput.value);
            const activityId = Number(document.getElementById("quickActivityName").value);
            const note = document.getElementById("quickActivityNote").value;
            const date = document.getElementById("quickActivityDate").value;
            if (!plantId || !activityId) return;

            fetch("/plantActivity", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ plant_id: plantId, activity_id: activityId, note: note, date: date || IsleyTime.nowInput() }),
            })
            .then(r => { if (!r.ok) throw new Error(); return r.json(); })
            .then(() => { if (quickActivityModal) quickActivityModal.hide(); fetchPlants(currentView); })
            .catch(() => uiMessages.showToast(uiMessages.t("failed_to_add_activity", "Failed to add activity"), "danger"));
        });
    }

    // ----- Event listeners -----
    searchInput.addEventListener("input", debounce(applyFilters, 200));
    filterZone.addEventListener("change", applyFilters);
    filterBreeder.addEventListener("change", applyFilters);
    filterStatus.addEventListener("change", applyFilters);

    clearBtn.addEventListener("click", () => {
        clearFilters({
            searchInput,
            selects: [filterZone, filterBreeder, filterStatus],
            sortableTable,
            defaultSort: "name-asc"
        });
        applyFilters();
    });

    viewButtons.forEach(btn => {
        btn.addEventListener("click", () => {
            currentView = btn.dataset.view;
            viewButtons.forEach(b => b.classList.remove("active"));
            btn.classList.add("active");
            sortableTable.resetToDefault(); // no forced value — let the water-desc/view logic below decide
            fetchPlants(currentView);
        });
    });

    // ----- Initial load -----
    // Column headers and button titles are translated, so wait for those.
    uiMessages.ready.then(() => fetchPlants(currentView, true));
});
