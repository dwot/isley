document.addEventListener("DOMContentLoaded", () => {
    const form = document.getElementById("addStrainForm");
    const editBreederSelect = document.getElementById("editBreederSelect");
    const editNewBreederInput = document.getElementById("editNewBreederInput");
    const editIndicaSativaSlider = document.getElementById("editIndicaSativaSlider");
    const editIndicaLabel = document.getElementById("editIndicaLabel");
    const editSativaLabel = document.getElementById("editSativaLabel");
    const editRatioFill = document.getElementById("editRatioFill");
    const descriptionTextarea = document.getElementById("editStrainDescription");
    const markdownPreview = document.getElementById("markdownPreview");

    // --- Breeder select: show/hide new breeder input ---
    if (editBreederSelect) {
        editBreederSelect.addEventListener("change", () => {
            if (editBreederSelect.value === "new") {
                editNewBreederInput.classList.remove("d-none");
            } else {
                editNewBreederInput.classList.add("d-none");
            }
        });
    }

    // --- Indica/Sativa slider with live ratio bar preview ---
    if (editIndicaSativaSlider) {
        editIndicaSativaSlider.addEventListener("input", () => {
            const indica = editIndicaSativaSlider.value;
            const sativa = 100 - indica;
            if (editIndicaLabel) editIndicaLabel.textContent = `Indica: ${indica}%`;
            if (editSativaLabel) editSativaLabel.textContent = `Sativa: ${sativa}%`;
            if (editRatioFill) editRatioFill.style.width = `${indica}%`;
        });
    }

    // A THC or CBD box: its number, or null when it is empty.
    function percent(id) {
        const value = document.getElementById(id).value;
        return value === "" ? null : Number(value);
    }

    // --- Markdown live preview ---
    IsleyMarkdown.attachPreview(descriptionTextarea, markdownPreview);

    // --- Form submission (POST to create new strain) ---
    if (form) {
        form.addEventListener("submit", (e) => {
            e.preventDefault();

            const payload = {
                name: document.getElementById("editStrainName").value,
                breeder_id: editBreederSelect.value === "new" ? null : parseInt(editBreederSelect.value, 10),
                new_breeder: editBreederSelect.value === "new" ? document.getElementById("editNewBreederName").value : null,
                indica: parseInt(editIndicaSativaSlider.value, 10),
                sativa: 100 - parseInt(editIndicaSativaSlider.value, 10),
                flowering_type: document.getElementById("editFloweringType").value,
                feminized: document.getElementById("editFeminized").value === "true",
                seed_count: parseInt(document.getElementById("editSeedCount").value, 10),
                description: descriptionTextarea.value,
                short_desc: document.getElementById("editStrainShortDescription").value,
                cycle_time: parseInt(document.getElementById("editCycleTime").value, 10),
                thc_min: percent("editThcMin"),
                thc_max: percent("editThcMax"),
                cbd_min: percent("editCbdMin"),
                cbd_max: percent("editCbdMax"),
                url: document.getElementById("editUrl").value
            };

            fetch("/strains", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify(payload),
            })
                .then(async response => {
                    if (!response.ok) {
                        let serverMsg = "";
                        try { const data = await response.json(); serverMsg = (data && data.error) || ""; } catch (e) {}
                        const err = new Error(serverMsg || "Failed to add strain");
                        err.serverMessage = serverMsg;
                        throw err;
                    }
                    return response.json();
                })
                .then(data => {
                    // Redirect to the new strain's detail page
                    window.location.href = `/strain/${data.id}`;
                })
                .catch(error => {
                    console.error("Error adding strain:", error);
                    if (typeof uiMessages !== 'undefined') {
                        const msg = (error && error.serverMessage) || uiMessages.t('strain_add_fail') || 'Failed to add strain';
                        uiMessages.showToast(msg, 'danger');
                    }
                });
        });
    }
});
