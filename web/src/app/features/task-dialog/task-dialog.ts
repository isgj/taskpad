import { Component, inject, signal } from '@angular/core';
import { COMMA, ENTER } from '@angular/cdk/keycodes';
import {
  FormField,
  applyEach,
  form,
  max,
  maxLength,
  min,
  pattern,
  required,
  submit,
} from '@angular/forms/signals';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatChipInputEvent, MatChipsModule } from '@angular/material/chips';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatDividerModule } from '@angular/material/divider';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatSlideToggleModule } from '@angular/material/slide-toggle';
import { MatTooltipModule } from '@angular/material/tooltip';

import { CommandTask, TaskInput, TaskParameter } from '../../core/models';

export interface TaskDialogData {
  task?: CommandTask;
}

interface TaskFormModel {
  name: string;
  description: string;
  tags: string[];
  command: string;
  workingDirectory: string;
  environment: EnvironmentEntry[];
  parameters: TaskParameter[];
  timeoutSeconds: number;
  askForConfirmation: boolean;
  requiresSudo: boolean;
  enabled: boolean;
}

interface EnvironmentEntry {
  key: string;
  value: string;
}

@Component({
  selector: 'app-task-dialog',
  imports: [
    FormField,
    MatButtonModule,
    MatCheckboxModule,
    MatChipsModule,
    MatDialogModule,
    MatDividerModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    MatSlideToggleModule,
    MatTooltipModule,
  ],
  templateUrl: './task-configuration.html',
  styleUrl: './task-dialog.scss',
})
export class TaskDialog {
  private readonly dialogRef = inject(MatDialogRef<TaskDialog, TaskInput>);
  protected readonly data = inject<TaskDialogData>(MAT_DIALOG_DATA);
  protected readonly environmentError = signal('');
  protected readonly parameterError = signal('');
  protected readonly tagError = signal('');
  protected readonly tagSeparators = [ENTER, COMMA] as const;
  protected readonly model = signal<TaskFormModel>({
    name: this.data.task?.name ?? '',
    description: this.data.task?.description ?? '',
    tags: [...(this.data.task?.tags ?? [])],
    command: this.data.task?.command ?? '',
    workingDirectory: this.data.task?.workingDirectory ?? '',
    environment: environmentEntries(this.data.task?.environment ?? {}),
    parameters: (this.data.task?.parameters ?? []).map((parameter) => ({ ...parameter })),
    timeoutSeconds: this.data.task?.timeoutSeconds ?? 0,
    askForConfirmation: this.data.task?.askForConfirmation ?? false,
    requiresSudo: this.data.task?.requiresSudo ?? false,
    enabled: this.data.task?.enabled ?? true,
  });
  protected readonly taskForm = form(this.model, (schema) => {
    required(schema.name, { message: 'Name is required' });
    maxLength(schema.name, 120);
    maxLength(schema.description, 4000);
    maxLength(schema.tags, 12, { message: 'Use at most 12 tags' });
    applyEach(schema.tags, (tag) => {
      required(tag, { message: 'Tag cannot be empty' });
      maxLength(tag, 32, { message: 'Tags must be 32 characters or fewer' });
      pattern(tag, /^[^,\r\n\0]+$/, { message: 'Tags cannot contain commas or line breaks' });
    });
    required(schema.command, { message: 'A Bash command is required' });
    maxLength(schema.command, 65536);
    maxLength(schema.workingDirectory, 4096);
    min(schema.timeoutSeconds, 0, { message: 'Timeout cannot be negative' });
    max(schema.timeoutSeconds, 86400, { message: 'Timeout cannot exceed 86,400 seconds' });
    applyEach(schema.environment, (entry) => {
      required(entry.key, { message: 'Variable name is required' });
      pattern(entry.key, /^[A-Za-z_][A-Za-z0-9_]*$/, {
        message: 'Use a valid shell variable name',
      });
      maxLength(entry.value, 65536, { message: 'Value is too long' });
    });
    maxLength(schema.parameters, 32, { message: 'Use at most 32 parameters' });
    applyEach(schema.parameters, (parameter) => {
      required(parameter.name, { message: 'Variable name is required' });
      pattern(parameter.name, /^[A-Za-z_][A-Za-z0-9_]*$/, {
        message: 'Use a valid shell variable name',
      });
      maxLength(parameter.description, 240, { message: 'Description is too long' });
      maxLength(parameter.defaultValue, 65536, { message: 'Default value is too long' });
      pattern(parameter.defaultValue, /^[^\0]*$/, {
        message: 'Default value cannot contain NUL bytes',
      });
    });
  });

  protected addTag(event: MatChipInputEvent): void {
    const tag = event.value.trim();
    event.chipInput.clear();
    if (!tag) {
      return;
    }
    const tags = this.model().tags;
    switch (true) {
      case tag.length > 32:
        this.tagError.set('Tags must be 32 characters or fewer');
        return;
      case tags.length >= 12:
        this.tagError.set('Use at most 12 tags');
        return;
      case tags.some((current) => current.toLocaleLowerCase() === tag.toLocaleLowerCase()):
        this.tagError.set(`“${tag}” is already added`);
        return;
    }
    this.tagError.set('');
    this.model.update((value) => ({ ...value, tags: [...value.tags, tag] }));
  }

  protected removeTag(index: number): void {
    this.tagError.set('');
    this.model.update((value) => ({
      ...value,
      tags: value.tags.filter((_, tagIndex) => tagIndex !== index),
    }));
  }

  protected addEnvironmentEntry(): void {
    this.model.update((value) => ({
      ...value,
      environment: [...value.environment, { key: '', value: '' }],
    }));
  }

  protected removeEnvironmentEntry(index: number): void {
    this.model.update((value) => ({
      ...value,
      environment: value.environment.filter((_, entryIndex) => entryIndex !== index),
    }));
    this.environmentError.set('');
  }

  protected addParameter(): void {
    this.model.update((value) => ({
      ...value,
      parameters: [
        ...value.parameters,
        { name: '', description: '', defaultValue: '', required: false, secret: false },
      ],
    }));
  }

  protected removeParameter(index: number): void {
    this.model.update((value) => ({
      ...value,
      parameters: value.parameters.filter((_, parameterIndex) => parameterIndex !== index),
    }));
    this.parameterError.set('');
  }

  protected setParameterRequired(index: number, required: boolean): void {
    this.updateParameter(index, (parameter) => ({ ...parameter, required }));
  }

  protected setParameterSecret(index: number, secret: boolean): void {
    this.updateParameter(index, (parameter) => ({
      ...parameter,
      secret,
      defaultValue: secret ? '' : parameter.defaultValue,
    }));
  }

  protected setEnabled(enabled: boolean): void {
    this.model.update((value) => ({ ...value, enabled }));
  }

  protected setAskForConfirmation(askForConfirmation: boolean): void {
    this.model.update((value) => ({ ...value, askForConfirmation }));
  }

  protected setRequiresSudo(requiresSudo: boolean): void {
    this.model.update((value) => ({ ...value, requiresSudo }));
  }

  protected save(event: SubmitEvent): void {
    event.preventDefault();
    submit(this.taskForm, async () => {
      try {
        this.environmentError.set('');
        this.parameterError.set('');
        const value = this.model();
        const environment = toEnvironment(value.environment);
        const parameters = toParameters(value.parameters);
        this.dialogRef.close({
          name: value.name.trim(),
          description: value.description.trim(),
          tags: [...value.tags],
          command: value.command,
          workingDirectory: value.workingDirectory.trim(),
          environment,
          parameters,
          timeoutSeconds: value.timeoutSeconds,
          askForConfirmation: value.askForConfirmation,
          requiresSudo: value.requiresSudo,
          enabled: value.enabled,
        });
      } catch (error: unknown) {
        const message = error instanceof Error ? error.message : 'Invalid task configuration';
        if (message.startsWith('Parameter')) {
          this.parameterError.set(message);
        } else {
          this.environmentError.set(message);
        }
      }
    });
  }

  private updateParameter(
    index: number,
    update: (parameter: TaskParameter) => TaskParameter,
  ): void {
    this.model.update((value) => ({
      ...value,
      parameters: value.parameters.map((parameter, parameterIndex) =>
        parameterIndex === index ? update(parameter) : parameter,
      ),
    }));
  }
}

function environmentEntries(environment: Record<string, string>): EnvironmentEntry[] {
  return Object.entries(environment)
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([key, value]) => ({ key, value }));
}

function toEnvironment(entries: EnvironmentEntry[]): Record<string, string> {
  const environment: Record<string, string> = {};
  for (const entry of entries) {
    const key = entry.key.trim();
    if (Object.hasOwn(environment, key)) {
      throw new Error(`Environment variable ${key} is defined more than once`);
    }
    environment[key] = entry.value;
  }
  return environment;
}

function toParameters(parameters: TaskParameter[]): TaskParameter[] {
  const names = new Set<string>();
  return parameters.map((parameter) => {
    const name = parameter.name.trim();
    if (names.has(name)) {
      throw new Error(`Parameter ${name} is defined more than once`);
    }
    if (parameter.secret && parameter.defaultValue !== '') {
      throw new Error(`Parameter ${name} cannot store a default when marked secret`);
    }
    names.add(name);
    return {
      ...parameter,
      name,
      description: parameter.description.trim(),
    };
  });
}
