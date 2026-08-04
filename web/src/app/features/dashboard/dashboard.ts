import { DatePipe } from '@angular/common';
import {
  CdkDrag,
  CdkDragDrop,
  CdkDragHandle,
  CdkDropList,
  DropListOrientation,
  moveItemInArray,
} from '@angular/cdk/drag-drop';
import { Component, computed, inject, signal } from '@angular/core';
import { FormField, form } from '@angular/forms/signals';
import { MatButtonModule } from '@angular/material/button';
import { MatButtonToggleModule } from '@angular/material/button-toggle';
import { MatCardModule } from '@angular/material/card';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatChipListboxChange, MatChipsModule } from '@angular/material/chips';
import { MatDialog } from '@angular/material/dialog';
import { MatDividerModule } from '@angular/material/divider';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatMenuModule } from '@angular/material/menu';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatTooltipModule } from '@angular/material/tooltip';
import { firstValueFrom } from 'rxjs';

import { CommandTask, ProfileInput, Run, TaskInput } from '../../core/models';
import { ProfileStore } from '../../core/profile-store';
import {
  ConfirmationDialog,
  ConfirmationDialogData,
} from '../confirmation-dialog/confirmation-dialog';
import { ProfileDialog, ProfileDialogData } from '../profile-dialog/profile-dialog';
import {
  ParameterValuesDialog,
  ParameterValuesDialogData,
} from '../parameter-values-dialog/parameter-values-dialog';
import {
  SudoPasswordDialog,
  SudoPasswordDialogData,
} from '../sudo-password-dialog/sudo-password-dialog';
import { TaskDialog, TaskDialogData } from '../task-dialog/task-dialog';

@Component({
  selector: 'app-dashboard',
  imports: [
    DatePipe,
    CdkDrag,
    CdkDragHandle,
    CdkDropList,
    FormField,
    MatButtonModule,
    MatButtonToggleModule,
    MatCardModule,
    MatCheckboxModule,
    MatChipsModule,
    MatDividerModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    MatMenuModule,
    MatProgressSpinnerModule,
    MatTooltipModule,
  ],
  templateUrl: './dashboard.html',
  styleUrl: './dashboard.scss',
})
export class Dashboard {
  protected readonly store = inject(ProfileStore);
  protected readonly filterModel = signal({ query: '' });
  protected readonly filterForm = form(this.filterModel);
  protected readonly selectedTags = signal<string[]>([]);
  protected readonly runningOnly = signal(false);
  protected readonly viewMode = signal<TaskViewMode>(readTaskViewMode());
  protected readonly taskDropOrientation = computed<DropListOrientation>(() =>
    this.viewMode() === 'grid' ? 'mixed' : 'vertical',
  );
  protected readonly tasks = computed(() => this.store.selectedProfile()?.tasks ?? []);
  protected readonly availableTags = computed(() => {
    const tags = new Map<string, string>();
    for (const task of this.tasks()) {
      for (const tag of task.tags) {
        const key = tag.toLocaleLowerCase();
        if (!tags.has(key)) {
          tags.set(key, tag);
        }
      }
    }
    return [...tags.values()].sort((left, right) => left.localeCompare(right));
  });
  protected readonly activeTags = computed(() => {
    const available = new Set(this.availableTags().map((tag) => tag.toLocaleLowerCase()));
    return this.selectedTags().filter((tag) => available.has(tag.toLocaleLowerCase()));
  });
  protected readonly filteredTasks = computed(() => {
    const query = this.filterModel().query.trim().toLocaleLowerCase();
    const selectedTags = this.activeTags().map((tag) => tag.toLocaleLowerCase());
    return this.tasks().filter((task) => {
      const matchesQuery =
        !query ||
        task.name.toLocaleLowerCase().includes(query) ||
        task.description.toLocaleLowerCase().includes(query) ||
        task.command.toLocaleLowerCase().includes(query);
      const taskTags = new Set(task.tags.map((tag) => tag.toLocaleLowerCase()));
      return (
        matchesQuery &&
        selectedTags.every((tag) => taskTags.has(tag)) &&
        (!this.runningOnly() || this.store.isTaskRunning(task.id))
      );
    });
  });
  protected readonly hasFilters = computed(
    () =>
      this.filterModel().query.trim() !== '' || this.activeTags().length > 0 || this.runningOnly(),
  );
  private readonly dialogs = inject(MatDialog);

  protected clearSearch(): void {
    this.filterModel.update((value) => ({ ...value, query: '' }));
  }

  protected selectTags(change: MatChipListboxChange): void {
    const value = change.value;
    this.selectedTags.set(Array.isArray(value) ? value : value ? [String(value)] : []);
  }

  protected clearFilters(): void {
    this.clearSearch();
    this.selectedTags.set([]);
    this.runningOnly.set(false);
  }

  protected setViewMode(value: unknown): void {
    if (value !== 'grid' && value !== 'compact') {
      return;
    }
    this.viewMode.set(value);
    localStorage.setItem(TASK_VIEW_MODE_KEY, value);
  }

  protected async dropTask(event: CdkDragDrop<CommandTask[]>): Promise<void> {
    if (event.previousIndex === event.currentIndex || this.store.saving()) {
      return;
    }
    const reorderedVisibleTasks = [...event.container.data];
    moveItemInArray(reorderedVisibleTasks, event.previousIndex, event.currentIndex);
    await this.store.reorderTasks(this.mergeVisibleTaskOrder(reorderedVisibleTasks));
  }

  protected canMoveTask(task: CommandTask, offset: -1 | 1): boolean {
    const index = this.tasks().findIndex((candidate) => candidate.id === task.id);
    return index >= 0 && index + offset >= 0 && index + offset < this.tasks().length;
  }

  protected async moveTask(task: CommandTask, offset: -1 | 1): Promise<void> {
    if (!this.canMoveTask(task, offset) || this.store.saving()) {
      return;
    }
    const taskIds = this.tasks().map((candidate) => candidate.id);
    const currentIndex = taskIds.indexOf(task.id);
    moveItemInArray(taskIds, currentIndex, currentIndex + offset);
    await this.store.reorderTasks(taskIds);
  }

  protected async createProfile(): Promise<void> {
    const result = await firstValueFrom(
      this.dialogs
        .open<ProfileDialog, ProfileDialogData, ProfileInput>(ProfileDialog, {
          data: {},
          width: '34rem',
        })
        .afterClosed(),
    );
    if (result) {
      await this.store.createProfile(result);
    }
  }

  protected async createTask(): Promise<void> {
    const result = await firstValueFrom(
      this.dialogs
        .open<TaskDialog, TaskDialogData, TaskInput>(TaskDialog, {
          data: {},
          width: '52rem',
          maxWidth: '96vw',
          maxHeight: '92vh',
        })
        .afterClosed(),
    );
    if (result) {
      await this.store.createTask(result);
    }
  }

  protected async editTask(task: CommandTask): Promise<void> {
    const result = await firstValueFrom(
      this.dialogs
        .open<TaskDialog, TaskDialogData, TaskInput>(TaskDialog, {
          data: { task },
          width: '52rem',
          maxWidth: '96vw',
          maxHeight: '92vh',
        })
        .afterClosed(),
    );
    if (result) {
      await this.store.updateTask(task.id, result);
    }
  }

  protected async deleteTask(task: CommandTask): Promise<void> {
    const confirmed = await firstValueFrom(
      this.dialogs
        .open<ConfirmationDialog, ConfirmationDialogData, boolean>(ConfirmationDialog, {
          data: {
            title: 'Delete task?',
            message: `“${task.name}” will be deleted. Retained run history is not affected.`,
            confirmLabel: 'Delete task',
            confirmIcon: 'delete',
            destructive: true,
          },
          width: '30rem',
          maxWidth: 'calc(100vw - 2rem)',
        })
        .afterClosed(),
    );
    if (confirmed) {
      await this.store.deleteTask(task.id);
    }
  }

  protected async toggleTaskRun(task: CommandTask, activeRun: Run | null): Promise<void> {
    if (activeRun) {
      await this.store.cancelRun(activeRun.id);
      return;
    }
    const parameterValues = await this.promptForParameters(task);
    if (parameterValues === null) {
      return;
    }
    if (task.requiresSudo) {
      const sudoPassword = await firstValueFrom(
        this.dialogs
          .open<SudoPasswordDialog, SudoPasswordDialogData, string>(SudoPasswordDialog, {
            data: { taskName: task.name, command: task.command },
            width: '32rem',
            maxWidth: 'calc(100vw - 2rem)',
          })
          .afterClosed(),
      );
      if (!sudoPassword) {
        return;
      }
      await this.store.startRun(task, { sudoPassword, parameters: parameterValues });
      return;
    }
    if (task.askForConfirmation) {
      const confirmed = await firstValueFrom(
        this.dialogs
          .open<ConfirmationDialog, ConfirmationDialogData, boolean>(ConfirmationDialog, {
            data: {
              title: 'Run task?',
              message: `Start “${task.name}”?`,
              confirmLabel: 'Run task',
              confirmIcon: 'play_arrow',
            },
            width: '30rem',
            maxWidth: 'calc(100vw - 2rem)',
          })
          .afterClosed(),
      );
      if (!confirmed) {
        return;
      }
    }
    await this.store.startRun(task, { parameters: parameterValues });
  }

  private async promptForParameters(task: CommandTask): Promise<Record<string, string> | null> {
    if ((task.parameters?.length ?? 0) === 0) {
      return {};
    }
    const result = await firstValueFrom(
      this.dialogs
        .open<ParameterValuesDialog, ParameterValuesDialogData, Record<string, string> | null>(
          ParameterValuesDialog,
          {
            data: { task },
            width: '32rem',
            maxWidth: 'calc(100vw - 2rem)',
          },
        )
        .afterClosed(),
    );
    return result ?? null;
  }

  private mergeVisibleTaskOrder(visibleTasks: CommandTask[]): string[] {
    const visibleTaskIds = new Set(visibleTasks.map((task) => task.id));
    let visibleIndex = 0;
    return this.tasks().map((task) =>
      visibleTaskIds.has(task.id) ? visibleTasks[visibleIndex++].id : task.id,
    );
  }
}

type TaskViewMode = 'grid' | 'compact';

const TASK_VIEW_MODE_KEY = 'taskpad.taskViewMode';

function readTaskViewMode(): TaskViewMode {
  return localStorage.getItem(TASK_VIEW_MODE_KEY) === 'compact' ? 'compact' : 'grid';
}
