import * as React from 'react';
export interface Preferences {
  density: 'comfortable' | 'compact';
  collapsed: boolean;
  reviewNotifications: boolean;
  completionNotifications: boolean;
  sound: boolean;
}
const defaults: Preferences = {
  density: 'comfortable',
  collapsed: false,
  reviewNotifications: true,
  completionNotifications: true,
  sound: false,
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
      reviewNotifications:
        'reviewNotifications' in value &&
        typeof value.reviewNotifications === 'boolean'
          ? value.reviewNotifications
          : defaults.reviewNotifications,
      completionNotifications:
        'completionNotifications' in value &&
        typeof value.completionNotifications === 'boolean'
          ? value.completionNotifications
          : defaults.completionNotifications,
      sound:
        'sound' in value && typeof value.sound === 'boolean'
          ? value.sound
          : defaults.sound,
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
export function playNotification(): void {
  const context = new AudioContext();
  const oscillator = context.createOscillator();
  const gain = context.createGain();
  oscillator.frequency.value = 660;
  gain.gain.setValueAtTime(0.04, context.currentTime);
  gain.gain.exponentialRampToValueAtTime(0.001, context.currentTime + 0.15);
  oscillator.connect(gain);
  gain.connect(context.destination);
  oscillator.start();
  oscillator.stop(context.currentTime + 0.16);
  oscillator.onended = (): void => {
    void context.close();
  };
}
