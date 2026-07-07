// Sifra client-side helpers: copy-to-clipboard with feedback, confirm dialogs.

document.addEventListener("click", (event) => {
  const copyBtn = event.target.closest("[data-copy-target]");
  if (copyBtn) {
    const target = document.querySelector(copyBtn.getAttribute("data-copy-target"));
    if (target) {
      navigator.clipboard.writeText(target.value ?? target.textContent).then(() => {
        const copiedLabel = copyBtn.getAttribute("data-copied-label");
        if (!copiedLabel || copyBtn.classList.contains("copied")) {
          return;
        }
        const originalLabel = copyBtn.textContent;
        copyBtn.textContent = copiedLabel;
        copyBtn.classList.add("copied");
        setTimeout(() => {
          copyBtn.textContent = originalLabel;
          copyBtn.classList.remove("copied");
        }, 1500);
      });
    }
    return;
  }

  const confirmBtn = event.target.closest("[data-confirm]");
  if (confirmBtn) {
    const message = confirmBtn.getAttribute("data-confirm");
    if (!window.confirm(message)) {
      event.preventDefault();
    }
  }
});
