import { Component, input } from '@angular/core';
import { TimelineEvent } from '../../../core/models/report';
import { markDay } from '../../../core/utils/marks';
import { DateMark } from '../date-mark/date-mark';
import { MarkedText } from '../marked-text/marked-text';

/** Every dated event, behind a disclosure. */
@Component({
  selector: 'app-event-list',
  imports: [DateMark, MarkedText],
  templateUrl: './event-list.html',
  styleUrl: './event-list.css',
})
export class EventList {
  readonly events = input.required<TimelineEvent[]>();

  protected readonly markDay = markDay;
}
