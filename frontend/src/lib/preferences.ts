import * as React from 'react';
export interface Preferences {
  density: 'comfortable' | 'compact';
  collapsed: boolean;
}
const defaults: Preferences = {
  density: 'comfortable',
  collapsed: false,
};
const key = 'zappex.interface.v1';
function load(): Preferences {
  try {
    const value: unknown = JSON.parse(
      localStorage.getItem(key) ??
        localStorage.getItem('flashflow.interface.v1') ??
        'null',
    );
    if (!value || typeof value !== 'object') return defaults;
    return {
      ...defaults,
      ...('density' in value &&
      (value.density === 'comfortable' || value.density === 'compact')
        ? { density: value.density }
        : {}),
      collapsed:
        'collapsed' in value && typeof value.collapsed === 'boolean'
          ? value.collapsed
          : defaults.collapsed,
    };
  } catch {
    return defaults;
  }
}
export function usePreferences(): [Preferences, (value: Preferences) => void] {
  const [preferences, setPreferences] = React.useState(load);
  function save(value: Preferences): void {
    localStorage.setItem(key, JSON.stringify(value));
    setPreferences(value);
  }
  return [preferences, save];
}
