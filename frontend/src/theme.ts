// Light or dark colours. Dark is the default; the choice is kept on this
// computer and applied before the first paint.
export type Theme = 'dark' | 'light';

const KEY = 'pw-theme';

export function getTheme(): Theme {
  try {
    return localStorage.getItem(KEY) === 'light' ? 'light' : 'dark';
  } catch {
    return 'dark';
  }
}

export function applyTheme(t: Theme) {
  if (t === 'light') document.documentElement.dataset.theme = 'light';
  else delete document.documentElement.dataset.theme;
}

export function setTheme(t: Theme) {
  try {
    localStorage.setItem(KEY, t);
  } catch {
    // the choice lasts until the app closes
  }
  applyTheme(t);
}
