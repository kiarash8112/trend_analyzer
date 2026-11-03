import { Component, input } from '@angular/core';
import { MarkedText } from '../../../shared/components/marked-text/marked-text';

/** A two-stop line: the problem people have, then this repo as the answer. */
@Component({
  selector: 'app-problem-answer',
  imports: [MarkedText],
  templateUrl: './problem-answer.html',
  styleUrl: './problem-answer.css',
})
export class ProblemAnswer {
  readonly problem = input.required<string>();
  readonly solution = input.required<string>();
  readonly repoName = input.required<string>();
}
