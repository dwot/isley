// plant-watering.js — the plant page's watering-detection card: this
// plant's detected waterings waiting to be logged (suggestions.js) and the
// switch that turns detection on or off for this plant.
document.addEventListener("DOMContentLoaded", () => {
    const panel = document.getElementById("plantSuggestions");
    if (panel) {
        // Accepting adds to this plant's log and notebook: show them.
        IsleySuggestions.mount(panel, { plantId: Number(panel.dataset.plantId), onChange: () => location.reload() });
    }

    const toggle = document.getElementById("plantDetectWatering");
    if (!toggle) return;
    toggle.addEventListener("change", async () => {
        toggle.disabled = true;
        try {
            const res = await fetch(`/plants/${toggle.dataset.plantId}/watering-detection`, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ enabled: toggle.checked }),
            });
            if (!res.ok) throw new Error(res.statusText);
            uiMessages.showToast(toggle.checked
                ? uiMessages.t("watering_detection_plant_on", "Watering detection is on for this plant.")
                : uiMessages.t("watering_detection_plant_off", "Watering detection is off for this plant."), "success");
        } catch (e) {
            toggle.checked = !toggle.checked;
            uiMessages.showToast(uiMessages.t("failed_to_save_settings", "Failed to save settings."), "danger");
        }
        toggle.disabled = false;
    });
});
