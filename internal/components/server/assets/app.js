htmx.config.includeIndicatorStyles = false;
htmx.config.historyCacheSize = 0;
htmx.config.responseHandling = [
  { code: "204", swap: false },
  { code: "[23]..", swap: true },
  { code: "[45]..", swap: true, error: true },
  { code: "...", swap: false },
];

document.addEventListener("change", (event) => {
  const form = event.target.form;
  if (form && form.hasAttribute("data-submit-on-change")) {
    form.requestSubmit();
  }
});

htmx.onLoad((content) => {
  if (navigator.clipboard) {
    content.querySelectorAll("[data-copy]").forEach((button) => {
      button.hidden = false;
    });
  }
});

document.addEventListener("click", (event) => {
  const button = event.target.closest("[data-copy]");
  if (!button) {
    return;
  }
  const field = document.getElementById(button.dataset.copy);
  navigator.clipboard.writeText(field.value).then(
    () => {
      button.textContent = "Copied";
      button.parentElement.querySelector("[role=status]").textContent = "Copied to the clipboard";
    },
    () => field.select(),
  );
});

document.addEventListener("focusin", (event) => {
  if (event.target.matches("input.copy")) {
    event.target.select();
  }
});
