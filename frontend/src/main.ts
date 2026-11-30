// Entrada principal frontend gato-cara
import "./styles.css";
import { isForMe, Target } from "./types";
import { mountCorner } from "./corner";
import { mountCard } from "./card";

// Reexporta tipos para que estén disponibles en el bundle
export { isForMe };
export type { Target };

// Detecta qué ventana montar
function detectView(): "corner" | "card" {
  const params = new URLSearchParams(window.location.search);
  const viewParam = params.get("view");
  if (viewParam === "corner") return "corner";

  const hash = window.location.hash;
  if (hash === "#corner") return "corner";

  return "card";
}

// Monta la vista correspondiente cuando el DOM esté listo
async function main() {
  const app = document.getElementById("app");
  if (!app) {
    console.error("Elemento #app no encontrado");
    return;
  }

  const view = detectView();

  try {
    if (view === "corner") {
      await mountCorner(app);
    } else {
      await mountCard(app);
    }
  } catch (error) {
    console.error("Error al montar la vista:", error);
  }
}

// Inicia apenas el DOM esté disponible (cubre readyState interactive/complete en WebView2)
if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", () => {
    void main();
  });
} else {
  void main();
}
