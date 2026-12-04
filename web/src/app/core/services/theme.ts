import { DestroyRef, Injectable, computed, effect, inject, signal } from '@angular/core';

type ThemePreference = 'system' | 'light' | 'dark';

const storageKey = 'trend-analyzer-theme';

@Injectable({ providedIn: 'root' })
export class Theme {
  private readonly media = matchMedia('(prefers-color-scheme: dark)');
  private readonly systemDark = signal(this.media.matches);
  private readonly selected = signal<ThemePreference>(this.readPreference());

  readonly resolved = computed(() => {
    const preference = this.selected();
    return preference === 'system' ? (this.systemDark() ? 'dark' : 'light') : preference;
  });

  constructor() {
    const onSystemChange = (event: MediaQueryListEvent) => this.systemDark.set(event.matches);
    this.media.addEventListener('change', onSystemChange);
    inject(DestroyRef).onDestroy(() => this.media.removeEventListener('change', onSystemChange));

    effect(() => this.apply());
  }

  toggle(): void {
    const value = this.resolved() === 'dark' ? 'light' : 'dark';
    this.selected.set(value);
    try {
      localStorage.setItem(storageKey, value);
    } catch {
      // The preference still applies for this session.
    }
  }

  apply(): void {
    document.documentElement.dataset['theme'] = this.resolved();
  }

  private readPreference(): ThemePreference {
    try {
      const value = localStorage.getItem(storageKey);
      if (value === 'light' || value === 'dark') return value;
    } catch {
      // The system preference works without storage.
    }
    return 'system';
  }
}
