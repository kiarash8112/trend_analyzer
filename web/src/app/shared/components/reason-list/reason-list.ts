import { Component, input } from '@angular/core';
import { MarkedText } from '../marked-text/marked-text';

/** Numbered reasons, each on its own full-width line. */
@Component({
  selector: 'app-reason-list',
  imports: [MarkedText],
  templateUrl: './reason-list.html',
  styleUrl: './reason-list.css',
})
export class ReasonList {
  readonly reasons = input.required<string[]>();
}
