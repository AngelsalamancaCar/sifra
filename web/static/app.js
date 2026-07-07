// Cartera client-side helpers: copy-to-clipboard, confirm dialogs.

document.addEventListener("click", (event) => {
  const copyBtn = event.target.closest("[data-copy-target]");
  if (copyBtn) {
    const target = document.querySelector(copyBtn.getAttribute("data-copy-target"));
    if (target) {
      navigator.clipboard.writeText(target.value ?? target.textContent);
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
