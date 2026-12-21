// The installation's theme (US-R384) on the page. The API serves five tokens,
// each with one meaning; theme.css derives every other colour from them, so
// applying a theme is setting these five variables and nothing else.

/** The theme as GET /api/v1/installation(/theme) serves it. */
export interface InstallationTheme {
  ink: string
  selection: string
  selectionSoft: string
  accent: string
  success: string
}

/** Each token and the CSS variable theme.css reads it from. */
export const THEME_VARIABLES: Record<keyof InstallationTheme, string> = {
  ink: '--rz-theme-ink',
  selection: '--rz-theme-selection',
  selectionSoft: '--rz-theme-selection-soft',
  accent: '--rz-theme-accent',
  success: '--rz-theme-success',
}

const HEX = /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i

/** The variables to set for a theme. A token that is missing or not a colour
 *  is left out, so theme.css's default for it stays: the server already
 *  checked the values, and this keeps a bad answer from blanking a colour. */
export function themeVariables(theme: Partial<Record<keyof InstallationTheme, unknown>> | null | undefined): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [token, variable] of Object.entries(THEME_VARIABLES) as [keyof InstallationTheme, string][]) {
    const v = theme?.[token]
    if (typeof v === 'string' && HEX.test(v)) out[variable] = v
  }
  return out
}

/** Sets the theme's variables on `el` (the page's root by default) and removes
 *  any it does not set, so a second call never keeps a colour from the first. */
export function applyTheme(theme: Partial<Record<keyof InstallationTheme, unknown>> | null | undefined, el: HTMLElement = document.documentElement): void {
  const vars = themeVariables(theme)
  for (const variable of Object.values(THEME_VARIABLES)) {
    if (vars[variable]) el.style.setProperty(variable, vars[variable])
    else el.style.removeProperty(variable)
  }
}
