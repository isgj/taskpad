import { Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';

import { CommandTask, TaskParameter } from '../../core/models';

export interface ParameterValuesDialogData {
  task: CommandTask;
}

@Component({
  selector: 'app-parameter-values-dialog',
  imports: [MatButtonModule, MatDialogModule, MatFormFieldModule, MatIconModule, MatInputModule],
  templateUrl: './parameter-values-dialog.html',
  styleUrl: './parameter-values-dialog.scss',
})
export class ParameterValuesDialog {
  private readonly dialogRef = inject(
    MatDialogRef<ParameterValuesDialog, Record<string, string> | null>,
  );
  protected readonly data = inject<ParameterValuesDialogData>(MAT_DIALOG_DATA);
  protected readonly parameters = this.data.task.parameters ?? [];
  protected readonly values = signal<Record<string, string>>(
    Object.fromEntries(
      this.parameters.map((parameter) => [parameter.name, parameter.defaultValue]),
    ),
  );
  protected readonly errors = signal<ReadonlySet<string>>(new Set());

  protected updateValue(parameter: TaskParameter, event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.values.update((current) => ({ ...current, [parameter.name]: value }));
    if (value !== '') {
      this.errors.update((current) => {
        const next = new Set(current);
        next.delete(parameter.name);
        return next;
      });
    }
  }

  protected submit(event: SubmitEvent): void {
    event.preventDefault();
    const missing = new Set(
      this.parameters
        .filter((parameter) => parameter.required && this.values()[parameter.name] === '')
        .map((parameter) => parameter.name),
    );
    this.errors.set(missing);
    if (missing.size === 0) {
      this.dialogRef.close({ ...this.values() });
    }
  }
}
