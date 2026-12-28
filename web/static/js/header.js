document.addEventListener("DOMContentLoaded", () => {
    const langMenu = document.getElementById("languageMenu");

    // Handle language selection
    langMenu.addEventListener("click", (e) => {
        const selectedLang = e.target.closest(".lang-select")?.getAttribute("data-lang");
        if (selectedLang && /^[a-zA-Z-]+$/.test(selectedLang)) {
            window.location.href = `/?lang=${encodeURIComponent(selectedLang)}`; // Reload page with new language
        }
    });
});
