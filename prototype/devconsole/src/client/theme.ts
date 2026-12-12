/** Light / dark theme: remembered per browser, starting from the system preference. */

type Theme = "light" | "dark";
const KEY = "devconsole-theme";

function stored(): Theme | null {
  try {
    const v = window.localStorage.getItem(KEY);
    return v === "light" || v === "dark" ? v : null;
  } catch {
    return null;
  }
}

function current(): Theme {
  return stored() ?? (window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
}

function apply(theme: Theme): void {
  document.documentElement.dataset["theme"] = theme;
}

/** Sets the theme on the page before the first render. */
export function initTheme(): void {
  apply(current());
}

/** The "Dark mode" switch shown at the top of every screen. */
export function themeSwitch(): HTMLLabelElement {
  const input = document.createElement("input");
  input.type = "checkbox";
  input.setAttribute("role", "switch");
  input.checked = current() === "dark";
  input.addEventListener("change", () => {
    const theme: Theme = input.checked ? "dark" : "light";
    apply(theme);
    try {
      window.localStorage.setItem(KEY, theme);
    } catch {
      // Storage unavailable (private mode): the choice lasts for this page only.
    }
  });
  const label = document.createElement("label");
  label.className = "theme-switch";
  label.append(input, "Dark mode");
  return label;
}
