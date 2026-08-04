import { HttpErrorResponse } from '@angular/common/http';
import { Service, computed, inject, signal } from '@angular/core';
import { MatSnackBar } from '@angular/material/snack-bar';

import { Api } from './api';
import {
  ApiErrorBody,
  CommandTask,
  ProfileInput,
  ProfileResource,
  Run,
  RunStartOptions,
  TaskInput,
} from './models';

@Service()
export class ProfileStore {
  private readonly api = inject(Api);
  private readonly snackBar = inject(MatSnackBar);
  private readonly resourcesState = signal<ProfileResource[]>([]);
  private readonly selectedIdState = signal('');
  private readonly loadingState = signal(false);
  private readonly initializedState = signal(false);
  private readonly savingState = signal(false);
  private readonly activeRunsState = signal<ReadonlyMap<string, Run>>(new Map());
  private readonly latestRunsState = signal<ReadonlyMap<string, Run>>(new Map());
  private readonly cancelingRunIdsState = signal<ReadonlySet<string>>(new Set());
  private readonly selectedRunState = signal<Run | null>(null);
  private readonly runDrawerOpenState = signal(false);
  private readonly polledRunIds = new Set<string>();

  readonly resources = this.resourcesState.asReadonly();
  readonly profiles = computed(() => this.resourcesState().map((resource) => resource.profile));
  readonly selectedResource = computed(
    () =>
      this.resourcesState().find((resource) => resource.profile.id === this.selectedIdState()) ??
      null,
  );
  readonly selectedProfile = computed(() => this.selectedResource()?.profile ?? null);
  readonly loading = this.loadingState.asReadonly();
  readonly initialized = this.initializedState.asReadonly();
  readonly saving = this.savingState.asReadonly();
  readonly activeRuns = this.activeRunsState.asReadonly();
  readonly latestRuns = this.latestRunsState.asReadonly();
  readonly selectedRun = this.selectedRunState.asReadonly();
  readonly runDrawerOpen = this.runDrawerOpenState.asReadonly();

  async initialize(): Promise<void> {
    if (this.initializedState() || this.loadingState()) {
      return;
    }
    const savedSelection = localStorage.getItem('taskpad.profileId') ?? '';
    this.selectedIdState.set(savedSelection);
    await this.reload();
    this.initializedState.set(true);
  }

  async reload(): Promise<void> {
    this.loadingState.set(true);
    this.snackBar.dismiss();
    try {
      const resources = await this.api.listProfiles();
      this.resourcesState.set(resources);
      const selectedExists = resources.some(
        (resource) => resource.profile.id === this.selectedIdState(),
      );
      if (!selectedExists) {
        this.selectProfile(resources[0]?.profile.id ?? '');
      }
      await this.restoreRunState(resources);
    } catch (error: unknown) {
      this.captureError(error, { label: 'Retry', action: () => void this.reload() });
    } finally {
      this.loadingState.set(false);
    }
  }

  selectProfile(id: string): void {
    this.selectedIdState.set(id);
    if (id) {
      localStorage.setItem('taskpad.profileId', id);
    } else {
      localStorage.removeItem('taskpad.profileId');
    }
  }

  async createProfile(input: ProfileInput): Promise<boolean> {
    return this.save(async () => {
      const resource = await this.api.createProfile(input);
      this.resourcesState.update((resources) => [...resources, resource]);
      this.selectProfile(resource.profile.id);
    });
  }

  async updateProfile(input: ProfileInput): Promise<boolean> {
    const resource = this.selectedResource();
    if (!resource) {
      return false;
    }
    return this.updateProfileById(resource.profile.id, input);
  }

  async updateProfileById(profileId: string, input: ProfileInput): Promise<boolean> {
    const resource = this.resourcesState().find((candidate) => candidate.profile.id === profileId);
    if (!resource) {
      return false;
    }
    return this.save(async () => {
      const updated = await this.api.updateProfile(resource.profile.id, resource.etag, input);
      this.replaceResource(updated);
    });
  }

  async deleteSelectedProfile(): Promise<boolean> {
    const resource = this.selectedResource();
    if (!resource) {
      return false;
    }
    return this.deleteProfile(resource.profile.id);
  }

  async deleteProfile(profileId: string): Promise<boolean> {
    const resource = this.resourcesState().find((candidate) => candidate.profile.id === profileId);
    if (!resource) {
      return false;
    }
    return this.save(async () => {
      await this.api.deleteProfile(resource.profile.id, resource.etag);
      this.resourcesState.update((resources) =>
        resources.filter((candidate) => candidate.profile.id !== resource.profile.id),
      );
      if (this.selectedIdState() === resource.profile.id) {
        this.selectProfile(this.resourcesState()[0]?.profile.id ?? '');
      }
    });
  }

  async createTask(input: TaskInput): Promise<boolean> {
    const resource = this.selectedResource();
    if (!resource) {
      return false;
    }
    return this.save(async () => {
      await this.api.createTask(resource.profile.id, resource.etag, input);
      await this.reloadAfterMutation(resource.profile.id);
    });
  }

  async updateTask(taskId: string, input: TaskInput): Promise<boolean> {
    const resource = this.selectedResource();
    if (!resource) {
      return false;
    }
    return this.save(async () => {
      await this.api.updateTask(resource.profile.id, taskId, resource.etag, input);
      await this.reloadAfterMutation(resource.profile.id);
    });
  }

  async deleteTask(taskId: string): Promise<boolean> {
    const resource = this.selectedResource();
    if (!resource) {
      return false;
    }
    return this.save(async () => {
      await this.api.deleteTask(resource.profile.id, taskId, resource.etag);
      await this.reloadAfterMutation(resource.profile.id);
    });
  }

  async reorderTasks(taskIds: string[]): Promise<boolean> {
    const resource = this.selectedResource();
    if (!resource || sameOrder(resource.profile.tasks, taskIds)) {
      return !!resource;
    }
    const tasksById = new Map(resource.profile.tasks.map((task) => [task.id, task]));
    if (
      taskIds.length !== tasksById.size ||
      new Set(taskIds).size !== taskIds.length ||
      taskIds.some((taskId) => !tasksById.has(taskId))
    ) {
      return false;
    }

    const optimisticResource: ProfileResource = {
      ...resource,
      profile: {
        ...resource.profile,
        tasks: taskIds.map((taskId) => tasksById.get(taskId)!),
      },
    };
    this.replaceResource(optimisticResource);
    return this.save(async () => {
      try {
        const updated = await this.api.reorderTasks(resource.profile.id, resource.etag, taskIds);
        this.replaceResource(updated);
      } catch (error: unknown) {
        if (this.selectedResource()?.etag === resource.etag) {
          this.replaceResource(resource);
        }
        throw error;
      }
    });
  }

  async startRun(task: CommandTask, options: RunStartOptions = {}): Promise<Run | null> {
    const resource = this.selectedResource();
    if (!resource) {
      return null;
    }
    this.snackBar.dismiss();
    try {
      const run = await this.api.startRun(resource.profile.id, task.id, resource.etag, options);
      this.recordRunStatus(run);
      this.startPolling(run);
      return run;
    } catch (error: unknown) {
      this.captureError(error);
      return null;
    }
  }

  async cancelRun(runId: string): Promise<void> {
    if (this.isRunCanceling(runId)) {
      return;
    }
    this.setRunCanceling(runId, true);
    this.snackBar.dismiss();
    try {
      await this.api.cancelRun(runId);
    } catch (error: unknown) {
      this.setRunCanceling(runId, false);
      this.captureError(error);
    }
  }

  recordRunStatus(run: Run): void {
    this.latestRunsState.update((current) => {
      const next = new Map(current);
      next.set(run.task.taskId, run);
      return next;
    });
    if (run.status !== 'running') {
      this.setRunCanceling(run.id, false);
    }
    this.activeRunsState.update((current) => {
      const next = new Map(current);
      if (run.status === 'running') {
        next.set(run.task.taskId, run);
      } else {
        next.delete(run.task.taskId);
      }
      return next;
    });
    if (this.selectedRunState()?.id === run.id) {
      this.selectedRunState.set(run);
    }
  }

  isTaskRunning(taskId: string): boolean {
    return this.activeRunsState().get(taskId)?.status === 'running';
  }

  runForTask(taskId: string): Run | null {
    return this.activeRunsState().get(taskId) ?? null;
  }

  latestRunForTask(taskId: string): Run | null {
    return this.latestRunsState().get(taskId) ?? null;
  }

  isRunCanceling(runId: string): boolean {
    return this.cancelingRunIdsState().has(runId);
  }

  openRun(run: Run): void {
    this.selectedRunState.set(run);
    this.runDrawerOpenState.set(true);
  }

  closeRun(): void {
    this.runDrawerOpenState.set(false);
  }

  private async save(action: () => Promise<void>): Promise<boolean> {
    this.savingState.set(true);
    this.snackBar.dismiss();
    try {
      await action();
      return true;
    } catch (error: unknown) {
      this.captureError(error);
      return false;
    } finally {
      this.savingState.set(false);
    }
  }

  private async reloadAfterMutation(selectedId: string): Promise<void> {
    const resources = await this.api.listProfiles();
    this.resourcesState.set(resources);
    this.selectProfile(selectedId);
    await this.restoreRunState(resources);
  }

  private async restoreRunState(resources: ProfileResource[]): Promise<void> {
    const histories = await Promise.all(
      resources.flatMap((resource) =>
        resource.profile.tasks.map((task) => this.api.runHistory(resource.profile.id, task.id)),
      ),
    );
    const latestRuns = histories
      .map((history) => history[0] ?? null)
      .filter((run): run is Run => run !== null);
    const activeRuns = histories
      .map((history) => history.find((run) => run.status === 'running') ?? null)
      .filter((run): run is Run => run !== null);

    this.latestRunsState.set(new Map(latestRuns.map((run) => [run.task.taskId, run])));
    this.activeRunsState.set(new Map(activeRuns.map((run) => [run.task.taskId, run])));
    for (const run of activeRuns) {
      this.startPolling(run);
    }
  }

  private startPolling(run: Run): void {
    if (this.polledRunIds.has(run.id)) {
      return;
    }
    this.polledRunIds.add(run.id);
    void this.pollRun(run.id, run.task.taskId).finally(() => this.polledRunIds.delete(run.id));
  }

  private replaceResource(updated: ProfileResource): void {
    this.resourcesState.update((resources) =>
      resources.map((resource) =>
        resource.profile.id === updated.profile.id ? updated : resource,
      ),
    );
  }

  private async pollRun(runId: string, taskId: string): Promise<void> {
    while (this.activeRunsState().has(taskId)) {
      await new Promise<void>((resolve) => window.setTimeout(resolve, 1500));
      if (this.activeRunsState().get(taskId)?.id !== runId) {
        return;
      }
      try {
        const run = await this.api.getRun(runId);
        this.recordRunStatus(run);
      } catch {
        this.setRunCanceling(runId, false);
        this.activeRunsState.update((current) => {
          const next = new Map(current);
          next.delete(taskId);
          return next;
        });
      }
    }
  }

  private captureError(error: unknown, recovery?: ErrorRecovery): void {
    let message: string;
    let isStaleEdit = false;
    if (error instanceof HttpErrorResponse) {
      const body = error.error as ApiErrorBody | undefined;
      const code = body?.error?.code ?? '';
      isStaleEdit = code === 'stale_edit';
      message = body?.error?.message ?? `Request failed (${error.status})`;
    } else {
      message = error instanceof Error ? error.message : 'An unexpected error occurred';
    }

    const errorRecovery = isStaleEdit
      ? { label: 'Reload latest', action: () => void this.reload() }
      : recovery;
    const notification = this.snackBar.open(message, errorRecovery?.label ?? 'Dismiss', {
      duration: errorRecovery ? 10000 : 7000,
      horizontalPosition: 'end',
      verticalPosition: 'bottom',
      panelClass: 'error-snackbar',
      politeness: 'assertive',
    });
    if (errorRecovery) {
      notification.onAction().subscribe(() => errorRecovery.action());
    }
  }

  private setRunCanceling(runId: string, canceling: boolean): void {
    this.cancelingRunIdsState.update((current) => {
      const next = new Set(current);
      if (canceling) {
        next.add(runId);
      } else {
        next.delete(runId);
      }
      return next;
    });
  }
}

interface ErrorRecovery {
  label: string;
  action: () => void;
}

function sameOrder(tasks: CommandTask[], taskIds: string[]): boolean {
  return (
    tasks.length === taskIds.length && tasks.every((task, index) => task.id === taskIds[index])
  );
}
