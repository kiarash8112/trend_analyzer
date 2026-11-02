import { Component, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';
import { TelegramMiniApp } from './core/services/telegram-mini-app';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet],
  template: '<router-outlet />',
})
export class App {
  constructor() {
    inject(TelegramMiniApp).start();
  }
}
