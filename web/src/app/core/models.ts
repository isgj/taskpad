export interface Profile {
  id: string;
  name: string;
  description: string;
  tasks: CommandTask[];
  createdAt: string;
  updatedAt: string;
}

export interface ProfileInput {
  name: string;
  description: string;
}

export interface ProfileResource {
  profile: Profile;
  etag: string;
}

export interface CommandTask {
  id: string;
  name: string;
  description: string;
  tags: string[];
  command: string;
  workingDirectory: string;
  environment: Record<string, string>;
  parameters?: TaskParameter[];
  timeoutSeconds: number;
  askForConfirmation: boolean;
  requiresSudo: boolean;
  enabled: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface TaskParameter {
  name: string;
  description: string;
  defaultValue: string;
  required: boolean;
  secret: boolean;
}

export interface TaskInput {
  name: string;
  description: string;
  tags: string[];
  command: string;
  workingDirectory: string;
  environment: Record<string, string>;
  parameters: TaskParameter[];
  timeoutSeconds: number;
  askForConfirmation: boolean;
  requiresSudo: boolean;
  enabled: boolean;
}

export type RunStatus = 'running' | 'succeeded' | 'failed' | 'canceled' | 'timed_out';

export interface TaskSnapshot {
  profileId: string;
  profileName: string;
  taskId: string;
  taskName: string;
  description: string;
  command: string;
  workingDirectory: string;
  environment: Record<string, string>;
  parameters?: TaskParameter[];
  timeoutSeconds: number;
  requiresSudo: boolean;
}

export interface RunStartOptions {
  sudoPassword?: string;
  parameters?: Record<string, string>;
}

export interface Run {
  id: string;
  task: TaskSnapshot;
  status: RunStatus;
  pid: number | null;
  startedAt: string;
  endedAt: string | null;
  exitCode: number | null;
  truncated: boolean;
}

export interface LogEntry {
  stream: 'stdout' | 'stderr';
  text: string;
}

export interface ApiErrorBody {
  error?: {
    code?: string;
    message?: string;
    field?: string;
  };
}
