import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import {
  CommandTask,
  ProfileInput,
  ProfileResource,
  Run,
  RunStartOptions,
  TaskInput,
} from './models';

@Service()
export class Api {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = '/api/v1';

  async listProfiles(): Promise<ProfileResource[]> {
    const response = await firstValueFrom(
      this.http.get<{ profiles: ProfileResource[] }>(`${this.baseUrl}/profiles`),
    );
    return response.profiles;
  }

  createProfile(input: ProfileInput): Promise<ProfileResource> {
    return firstValueFrom(this.http.post<ProfileResource>(`${this.baseUrl}/profiles`, input));
  }

  updateProfile(id: string, etag: string, input: ProfileInput): Promise<ProfileResource> {
    return firstValueFrom(
      this.http.put<ProfileResource>(`${this.baseUrl}/profiles/${encodeURIComponent(id)}`, input, {
        headers: this.ifMatch(etag),
      }),
    );
  }

  async deleteProfile(id: string, etag: string): Promise<void> {
    await firstValueFrom(
      this.http.delete<void>(`${this.baseUrl}/profiles/${encodeURIComponent(id)}`, {
        headers: this.ifMatch(etag),
      }),
    );
  }

  createTask(profileId: string, etag: string, input: TaskInput): Promise<CommandTask> {
    return firstValueFrom(
      this.http.post<{ task: CommandTask }>(`${this.profileUrl(profileId)}/tasks`, input, {
        headers: this.ifMatch(etag),
      }),
    ).then((response) => response.task);
  }

  updateTask(
    profileId: string,
    taskId: string,
    etag: string,
    input: TaskInput,
  ): Promise<CommandTask> {
    return firstValueFrom(
      this.http.put<{ task: CommandTask }>(
        `${this.profileUrl(profileId)}/tasks/${encodeURIComponent(taskId)}`,
        input,
        { headers: this.ifMatch(etag) },
      ),
    ).then((response) => response.task);
  }

  async deleteTask(profileId: string, taskId: string, etag: string): Promise<void> {
    await firstValueFrom(
      this.http.delete<void>(`${this.profileUrl(profileId)}/tasks/${encodeURIComponent(taskId)}`, {
        headers: this.ifMatch(etag),
      }),
    );
  }

  reorderTasks(profileId: string, etag: string, taskIds: string[]): Promise<ProfileResource> {
    return firstValueFrom(
      this.http.put<ProfileResource>(
        `${this.profileUrl(profileId)}/tasks/order`,
        { taskIds },
        { headers: this.ifMatch(etag) },
      ),
    );
  }

  startRun(
    profileId: string,
    taskId: string,
    etag: string,
    options: RunStartOptions = {},
  ): Promise<Run> {
    const body: RunStartOptions = {};
    if (options.sudoPassword !== undefined) {
      body.sudoPassword = options.sudoPassword;
    }
    if (options.parameters && Object.keys(options.parameters).length > 0) {
      body.parameters = options.parameters;
    }
    return firstValueFrom(
      this.http.post<Run>(
        `${this.profileUrl(profileId)}/tasks/${encodeURIComponent(taskId)}/runs`,
        body,
        { headers: this.ifMatch(etag) },
      ),
    );
  }

  getRun(runId: string): Promise<Run> {
    return firstValueFrom(this.http.get<Run>(`${this.baseUrl}/runs/${encodeURIComponent(runId)}`));
  }

  async cancelRun(runId: string): Promise<void> {
    await firstValueFrom(
      this.http.delete<void>(`${this.baseUrl}/runs/${encodeURIComponent(runId)}`),
    );
  }

  async runHistory(profileId: string, taskId: string): Promise<Run[]> {
    const response = await firstValueFrom(
      this.http.get<{ runs: Run[] }>(
        `${this.profileUrl(profileId)}/tasks/${encodeURIComponent(taskId)}/runs`,
      ),
    );
    return response.runs;
  }

  private profileUrl(profileId: string): string {
    return `${this.baseUrl}/profiles/${encodeURIComponent(profileId)}`;
  }

  private ifMatch(etag: string): HttpHeaders {
    return new HttpHeaders({ 'If-Match': etag });
  }
}
