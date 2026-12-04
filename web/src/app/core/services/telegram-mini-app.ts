import { Location } from '@angular/common';
import { effect, inject, Injectable, Injector } from '@angular/core';
import { NavigationEnd, NavigationStart, Router } from '@angular/router';
import { Theme } from './theme';

interface TelegramWebApp {
  ready(): void;
  expand(): void;
  isVersionAtLeast(version: string): boolean;
  setHeaderColor(color: string): void;
  setBackgroundColor(color: string): void;
  openLink(url: string): void;
  BackButton: {
    show(): void;
    hide(): void;
    onClick(callback: () => void): void;
  };
}

/** Fits the site to Telegram when it runs as a Mini App; does nothing in a normal browser. */
@Injectable({ providedIn: 'root' })
export class TelegramMiniApp {
  private readonly injector = inject(Injector);
  private readonly theme = inject(Theme);
  private readonly router = inject(Router);
  private readonly location = inject(Location);

  start(): void {
    const app = (window as { Telegram?: { WebApp?: TelegramWebApp } }).Telegram?.WebApp;
    if (!app) return;

    app.ready();
    app.expand();
    if (app.isVersionAtLeast('6.9')) {
      effect(() => {
        this.theme.apply();
        const styles = getComputedStyle(document.documentElement);
        app.setHeaderColor(styles.getPropertyValue('--surface').trim());
        app.setBackgroundColor(styles.getPropertyValue('--paper').trim());
      }, { injector: this.injector });
    }
    if (app.isVersionAtLeast('6.1')) {
      this.syncBackButton(app);
      this.openExternalLinksInBrowser(app);
    }
  }

  /** Mini Apps have no browser controls, so Telegram's back button walks the in-app history. */
  private syncBackButton(app: TelegramWebApp): void {
    app.BackButton.onClick(() => this.location.back());

    let depth = -1; // the first navigation lands on the entry page, depth 0
    let wentBack = false;
    this.router.events.subscribe((event) => {
      if (event instanceof NavigationStart) {
        wentBack = event.navigationTrigger === 'popstate';
      } else if (event instanceof NavigationEnd) {
        depth += wentBack ? -1 : 1;
        if (depth > 0) app.BackButton.show();
        else app.BackButton.hide();
      }
    });
  }

  /** Otherwise GitHub and source links replace the app inside Telegram's webview. */
  private openExternalLinksInBrowser(app: TelegramWebApp): void {
    document.addEventListener(
      'click',
      (event) => {
        const link = (event.target as Element).closest?.('a');
        if (link && link.origin !== location.origin && /^https?:$/.test(link.protocol)) {
          event.preventDefault();
          app.openLink(link.href);
        }
      },
      { capture: true },
    );
  }
}
