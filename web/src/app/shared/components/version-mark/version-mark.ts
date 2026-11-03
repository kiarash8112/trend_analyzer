import { Component, input } from '@angular/core';
import { VersionMark as VersionMarkValue } from '../../../core/utils/marks';

/** A version, or a range of versions, as a git tag. */
@Component({
  selector: 'app-version-mark',
  templateUrl: './version-mark.html',
  styleUrl: './version-mark.css',
})
export class VersionMark {
  readonly mark = input.required<VersionMarkValue>();
}
