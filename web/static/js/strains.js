document.addEventListener("DOMContentLoaded", () => {
    const cardsContainer = document.getElementById("strainsCards");
    const tableWrap = document.getElementById("strainsTable");
    const tableBody = document.getElementById("strainsTableBody");
    const emptyState = document.getElementById("emptyState");
    const searchInput = document.getElementById("searchStrains");
    const filterBreeder = document.getElementById("filterBreeder");
    const filterType = document.getElementById("filterType");
    const filterFeminized = document.getElementById("filterFeminized");
    // The THC and CBD filters, each a from-to pair in percent.
    const percentFilters = [["thc", "Thc"], ["cbd", "Cbd"]].map(([key, id]) => ({
        key,
        min: document.getElementById(`filter${id}Min`),
        max: document.getElementById(`filter${id}Max`),
    }));
    const percentInputs = percentFilters.flatMap(f => [f.min, f.max]);
    const sortBy = document.getElementById("sortBy");
    const clearBtn = document.getElementById("clearFilters");
    const resultCount = document.getElementById("resultCount");
    const viewButtons = document.querySelectorAll(".view-button");

    // ----- Table header sort click -----
    const sortableTable = new IsleySortableTable(sortBy, {
        prefix: "st",
        headerToDropdown: {
            name:    { asc: "name-asc", desc: "name-desc" },
            breeder: { asc: "breeder-asc", desc: "breeder-desc" },
            indica:  { asc: "sativa-desc", desc: "indica-desc" },
            seeds:   { asc: "seeds-asc", desc: "seeds-desc" },
            cycle_time: { asc: "cycle_time-asc", desc: "cycle_time-desc" },
            feminized: { asc: "feminized-asc", desc: "feminized-desc" },
        },
        dropdownToHeader: { name: "name", breeder: "breeder", indica: "indica", sativa: { key: "indica", invert: true }, seeds: "seeds", cycle_time: "cycle_time", feminized: "feminized" },
        onChange: applyFilters,
    });

    let currentView = "in-stock";
    let allStrains = [];

    // Delegated click handler for strain table rows (replaces inline onclick)
    tableBody.addEventListener("click", (e) => {
        const row = e.target.closest("tr[data-strain-id]");
        if (row) window.location = "/strain/" + row.dataset.strainId;
    });

    list.layoutToggle({ cardsEl: cardsContainer, tableEl: tableWrap, storageKey: "strainsLayout" });

    // ----- Fetch strains -----
    async function fetchStrains(view) {
        cardsContainer.innerHTML = `<div class="text-center py-5" style="flex-basis:100%"><div class="spinner-border text-primary" role="status"></div></div>`;
        tableBody.innerHTML = `<tr><td colspan="9" class="text-center py-4"><div class="spinner-border text-primary" role="status"></div></td></tr>`;
        try {
            const res = await fetch(`/strains/${view}`);
            allStrains = await res.json() || [];
            populateBreederFilter();
            applyFilters();
        } catch (e) {
            cardsContainer.innerHTML = `<p class="text-danger text-center" style="flex-basis:100%">${esc(uiMessages.t('failed_to_load_strains', 'Failed to load strains.'))}</p>`;
            tableBody.innerHTML = `<tr><td colspan="9" class="text-danger text-center">${esc(uiMessages.t('failed_to_load_strains', 'Failed to load strains.'))}</td></tr>`;
        }
    }

    // ----- Populate breeder dropdown -----
    function populateBreederFilter() {
        populateFilter(filterBreeder, allStrains, "breeder");
    }

    // A cycle time of 0 means "not known": null makes list.sort put it last.
    function sortValue(s, key) {
        if (key === "seeds") return s.seed_count;
        if (key === "cycle_time") return s.cycle_time > 0 ? s.cycle_time : null;
        return s[key];
    }

    // "63 days", or "" when the cycle time is not known.
    function cycleText(s) {
        return s.cycle_time > 0
            ? esc(uiMessages.t('dash_n_days', '{n} days').replace('{n}', s.cycle_time))
            : "";
    }

    // A strain's THC or CBD as [low, high], or null when not known. With one
    // figure on record, that one is both.
    function percentRange(s, key) {
        const low = s[`${key}_min`] ?? s[`${key}_max`];
        const high = s[`${key}_max`] ?? s[`${key}_min`];
        return low == null ? null : [low, high];
    }

    // "18–24%", "22%", or "" when not known.
    function percentText(s, key) {
        const range = percentRange(s, key);
        if (!range) return "";
        return range[0] === range[1] ? `${range[0]}%` : `${range[0]}–${range[1]}%`;
    }

    // Keeps strains whose content overlaps the range asked for. Once a bound
    // is set, a strain with no figure is out.
    function filterByPercent(data, { key, min, max }) {
        if (min.value === "" && max.value === "") return data;
        const from = min.value === "" ? 0 : Number(min.value);
        const to = max.value === "" ? 100 : Number(max.value);
        return data.filter(s => {
            const range = percentRange(s, key);
            return range !== null && range[1] >= from && range[0] <= to;
        });
    }

    // ----- Filter + Sort -----
    function applyFilters() {
        let data = [...allStrains];
        const query = searchInput.value.toLowerCase().trim();
        const breeder = filterBreeder.value;
        const type = filterType.value;
        const feminized = filterFeminized.value;

        data = list.filterByText(data, query, ["name", "breeder", "short_desc", "lineage"]);
        data = list.filterBySelect(data, breeder, "breeder");
        data = list.filterBySelect(data, type, "flowering_type");
        data = percentFilters.reduce(filterByPercent, data);
        if (feminized === "feminized") {
            data = data.filter(s => s.feminized);
        } else if (feminized === "regular") {
            data = data.filter(s => !s.feminized);
        }

        // Use table header sort if active, otherwise use dropdown
        const { key, asc } = sortableTable.getSort();
        data = list.sort(data, key, asc, sortValue);

        resultCount.textContent = pluralize(data.length, "strain");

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

    function renderBadges(s) {
        const typeBadge = s.autoflower
            ? `<span class="strain-badge-auto"><i class="fa-solid fa-bolt me-1"></i>${esc(uiMessages.t('title_auto', 'Auto'))}</span>`
            : s.flowering_type === "fast"
            ? `<span class="strain-badge-fast"><i class="fa-solid fa-forward me-1"></i>${esc(uiMessages.t('badge_fast', 'Fast'))}</span>`
            : `<span class="strain-badge-photo"><i class="fa-solid fa-sun me-1"></i>${esc(uiMessages.t('badge_photo', 'Photo'))}</span>`;
        const femBadge = s.feminized
            ? `<span class="strain-badge-feminized"><i class="fa-solid fa-venus me-1"></i>${esc(uiMessages.t('badge_fem', 'Fem'))}</span>`
            : `<span class="strain-badge-regular"><i class="fa-solid fa-venus-mars me-1"></i>${esc(uiMessages.t('badge_reg', 'Reg'))}</span>`;
        return { typeBadge, femBadge };
    }

    // ----- Render card grid -----
    function renderCards(data) {
        cardsContainer.innerHTML = data.map(s => {
            const { typeBadge, femBadge } = renderBadges(s);

            const dominance = s.indica > s.sativa ? "Indica" : s.sativa > s.indica ? "Sativa" : esc(uiMessages.t('strain_hybrid', 'Hybrid'));

            const seedBadge = s.seed_count > 0
                ? `<span class="badge bg-success">${s.seed_count}</span>`
                : `<span class="badge bg-secondary">0</span>`;

            const lineageHtml = s.lineage
                ? `<div class="sc-lineage"><i class="fa-solid fa-sitemap me-1"></i>${esc(s.lineage)}</div>`
                : "";

            const shortDesc = s.short_desc
                ? `<p class="sc-desc">${esc(s.short_desc)}</p>`
                : "";

            const percents = [["THC", percentText(s, "thc")], ["CBD", percentText(s, "cbd")]]
                .filter(([, text]) => text)
                .map(([name, text]) => `<span>${name} ${text}</span>`);
            const cannabinoidHtml = percents.length
                ? `<div class="sc-cannabinoids">${percents.join("")}</div>`
                : "";

            const linkIcon = s.url
                ? `<span class="sc-ext-link" data-href="${esc(s.url)}" title="${esc(uiMessages.t('strain_breeder_page', 'Breeder page'))}"><i class="fa-solid fa-arrow-up-right-from-square"></i></span>`
                : "";

            const cycleHtml = cycleText(s)
                ? `<span class="sc-cycle" title="${esc(uiMessages.t('cycle_time', 'Cycle Time'))}"><i class="fa-solid fa-clock me-1" aria-hidden="true"></i>${cycleText(s)}</span>`
                : "";

            return `
            <div class="sc-card-link" data-href="/strain/${s.id}">
                <div class="sc-card">
                    <div class="sc-card-header">
                        <div class="sc-card-title-row">
                            <h2 class="h5 sc-name">${esc(s.name)}</h2>
                            ${linkIcon}
                        </div>
                        <div class="sc-subtitle-row">
                            <span class="sc-breeder">${esc(s.breeder || uiMessages.t('title_unknown', 'Unknown'))}</span>
                            ${cycleHtml}
                        </div>
                    </div>
                    <div class="sc-card-body">
                        ${shortDesc}
                        ${cannabinoidHtml}
                        ${lineageHtml}
                    </div>
                    <div class="sc-card-footer">
                        <div class="sc-meta-left">
                            ${typeBadge}
                            ${femBadge}
                            <span class="sc-dominance">${dominance} ${s.indica}/${s.sativa}</span>
                        </div>
                        <div class="sc-ratio-mini">
                            <div class="sc-ratio-mini-fill" style="width:${s.indica}%"></div>
                        </div>
                        <div class="sc-meta-right">
                            <i class="fa-solid fa-seedling me-1"></i>${seedBadge}
                        </div>
                    </div>
                </div>
            </div>`;
        }).join("");
    }

    // ----- Render table -----
    function renderTable(data) {
        tableBody.innerHTML = data.map(s => {
            const { typeBadge, femBadge } = renderBadges(s);

            const seedBadge = s.seed_count > 0
                ? `<span class="badge bg-success">${s.seed_count}</span>`
                : `<span class="badge bg-secondary">0</span>`;

            const dash = '<span class="text-muted">—</span>';

            const extLink = s.url
                ? ` <a href="${esc(s.url)}" target="_blank" class="text-muted" style="font-size:0.75rem"><i class="fa-solid fa-arrow-up-right-from-square"></i></a>`
                : "";

            return `<tr class="st-row" data-strain-id="${s.id}">
                <td>
                    <a href="/strain/${s.id}" class="st-strain-name">${esc(s.name)}</a>${extLink}
                    ${s.short_desc ? `<div class="st-short-desc">${esc(s.short_desc)}</div>` : ""}
                </td>
                <td class="st-cell-breeder">${esc(s.breeder || "")}</td>
                <td class="st-cell-lineage">${s.lineage ? esc(s.lineage) : '<span class="text-muted">—</span>'}</td>
                <td class="text-center text-nowrap">${typeBadge}</td>
                <td class="text-center text-nowrap">${femBadge}</td>
                <td>
                    <div class="st-ratio-wrap">
                        <div class="sc-ratio-mini" style="width:60px">
                            <div class="sc-ratio-mini-fill" style="width:${s.indica}%"></div>
                        </div>
                        <span class="st-ratio-label">${s.indica}/${s.sativa}</span>
                    </div>
                </td>
                <td class="text-nowrap">${percentText(s, "thc") || dash} / ${percentText(s, "cbd") || dash}</td>
                <td class="text-center text-nowrap">${cycleText(s) || '<span class="text-muted">—</span>'}</td>
                <td class="text-center">${seedBadge}</td>
            </tr>`;
        }).join("");
    }

    // ----- Card click delegation -----
    cardsContainer.addEventListener("click", (e) => {
        // External link click
        const extLink = e.target.closest(".sc-ext-link");
        if (extLink) {
            e.stopPropagation();
            window.open(extLink.dataset.href, "_blank");
            return;
        }
        // Card click → navigate to strain
        const card = e.target.closest(".sc-card-link");
        if (card && card.dataset.href) {
            window.location = card.dataset.href;
        }
    });

    // ----- Event listeners -----
    searchInput.addEventListener("input", debounce(applyFilters, 200));
    filterBreeder.addEventListener("change", applyFilters);
    filterType.addEventListener("change", applyFilters);
    filterFeminized.addEventListener("change", applyFilters);
    percentInputs.forEach(input => input.addEventListener("input", debounce(applyFilters, 200)));

    clearBtn.addEventListener("click", () => {
        clearFilters({
            searchInput,
            selects: [filterBreeder, filterType, filterFeminized],
            inputs: percentInputs,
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
            sortableTable.resetToDefault();
            fetchStrains(currentView);
        });
    });

    // ----- Initial load -----
    uiMessages.ready.then(() => fetchStrains(currentView));
});
