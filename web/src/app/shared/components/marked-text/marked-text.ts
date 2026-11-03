import { Component, computed, inject, input } from '@angular/core';
import { RepoMarks } from '../../../core/services/repo-marks';
import { markText } from '../../../core/utils/marks';
import { DateMark } from '../date-mark/date-mark';
import { VersionMark } from '../version-mark/version-mark';

/** Analysis text with its dates and versions shown as marks. */
@Component({
  selector: 'app-marked-text',
  imports: [DateMark, VersionMark],
  templateUrl: './marked-text.html',
})
export class MarkedText {
  readonly text = input.required<string>();
  /** Off where a reader cannot act on a date, such as the route's own labels. */
  readonly linked = input(true);

  private readonly repoMarks = inject(RepoMarks, { optional: true });

  protected readonly parts = computed(() => markText(this.text(), this.repoMarks?.repoName()));
}
