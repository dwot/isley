document.addEventListener("DOMContentLoaded", () => {
    const editStrainForm = document.getElementById("editStrainForm");
    const deleteStrainButton = document.getElementById("deleteStrainButton");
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

    // --- Form submission ---
    if (editStrainForm) {
        editStrainForm.addEventListener("submit", (e) => {
            e.preventDefault();

            const strainId = document.getElementById("editStrainId").value;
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

            fetch(`/strains/${strainId}`, {
                method: "PUT",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify(payload),
            })
                .then(async response => {
                    if (!response.ok) {
                        let serverMsg = "";
                        try { const data = await response.json(); serverMsg = (data && data.error) || ""; } catch (e) {}
                        const err = new Error(serverMsg || "Failed to update strain");
                        err.serverMessage = serverMsg;
                        throw err;
                    }
                    // Save lineage if the editor is present
                    if (typeof window.saveLineage === "function") {
                        return window.saveLineage().then(() => strainId);
                    }
                    return strainId;
                })
                .then(id => {
                    // Redirect back to the strain detail page
                    if (id && /^\d+$/.test(String(id))) {
                        window.location.href = `/strain/${id}`;
                    }
                })
                .catch(error => {
                    console.error("Error updating strain:", error);
                    if (typeof uiMessages !== 'undefined') {
                        const msg = (error && error.serverMessage) || uiMessages.t('update_error') || 'Update failed';
                        uiMessages.showToast(msg, 'danger');
                    }
                });
        });
    }

    // --- Delete ---
    if (deleteStrainButton) {
        deleteStrainButton.addEventListener("click", () => {
            const strainId = document.getElementById("editStrainId").value;

            const doDelete = () => {
                fetch(`/strains/${strainId}`, { method: "DELETE" })
                    .then(async response => {
                        if (!response.ok) {
                            // The server says why (a strain with plants can't go).
                            let serverMsg = "";
                            try { const data = await response.json(); serverMsg = (data && data.error) || ""; } catch (e) {}
                            throw new Error(serverMsg);
                        }
                        window.location.href = "/strains";
                    })
                    .catch(error => {
                        console.error("Error deleting strain:", error);
                        if (typeof uiMessages !== 'undefined') {
                            uiMessages.showToast(error.message || uiMessages.t('delete_error') || 'Delete failed', 'danger');
                        }
                    });
            };

            uiMessages.confirmDelete(uiMessages.t('confirm_delete_strain', 'Are you sure you want to delete this strain?'), uiMessages.t('delete_strain', 'Delete Strain')).then(confirmed => {
                if (confirmed) doDelete();
            });
        });
    }
});
