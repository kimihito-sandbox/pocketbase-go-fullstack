import "htmx.org";
import "./css/app.css";

// Swap on 422 for validation errors
(window as any).htmx.config.responseHandling = [
  { code: "204", swap: false },
  { code: "[23]..", swap: true },
  { code: "422", swap: true },
  { code: "[45]..", swap: false, error: true },
];

// Toast handler — uses textContent to prevent XSS
document.addEventListener("showToast", ((event: CustomEvent) => {
  const { message, type } = event.detail || {};
  showToast(message || "完了しました", type || "success");
}) as EventListener);

// Form reset handler
document.addEventListener("formReset", (() => {
  const form = document.querySelector("form[hx-post]") as HTMLFormElement | null;
  form?.reset();
}) as EventListener);

// Error handlers
document.addEventListener("htmx:responseError", () => {
  showToast("サーバーエラーが発生しました", "error");
});
document.addEventListener("htmx:sendError", () => {
  showToast("ネットワークエラー：接続を確認してください", "error");
});

function showToast(message: string, type: "success" | "error" | "info" = "info") {
  const container = document.getElementById("toast-container");
  if (!container) return;

  const alertClass = { success: "alert-success", error: "alert-error", info: "alert-info" }[type];
  const toast = document.createElement("div");
  toast.className = `alert ${alertClass} shadow-lg`;

  const span = document.createElement("span");
  span.textContent = message;
  toast.appendChild(span);

  container.appendChild(toast);

  setTimeout(() => {
    toast.style.opacity = "0";
    toast.style.transition = "opacity 300ms";
    setTimeout(() => toast.remove(), 300);
  }, 3000);
}
