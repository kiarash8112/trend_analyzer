import { Component, computed, inject, input } from '@angular/core';
import { RepoMarks } from '../../../core/services/repo-marks';
import { DateMark as DateMarkValue } from '../../../core/utils/marks';

/**
 * A date as a metro stop. The dot is filled when the date is a stop on this repo's route, and
 * pointing at a filled one lights that stop up.
 */
@Component({
  selector: 'app-date-mark',
  templateUrl: './date-mark.html',
  styleUrl: './date-mark.css',
  host: { '[class.on-route]': 'stop() !== null' },
})
export class DateMark {
  readonly mark = input.required<DateMarkValue>();
  /** Off where a reader cannot act on it, such as the route's own labels. */
  readonly linked = input(true);

  private readonly repoMarks = inject(RepoMarks, { optional: true });

  protected readonly stop = computed(() => this.repoMarks?.stopFor(this.mark()) ?? null);
  protected readonly canPoint = computed(() => this.linked() && this.stop() !== null);

  protected point(): void {
    if (this.canPoint()) this.repoMarks!.activeDay.set(this.stop());
  }

  protected leave(): void {
    if (this.canPoint()) this.repoMarks!.activeDay.set(null);
  }
}
