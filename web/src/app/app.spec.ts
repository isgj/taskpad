import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { CdkDragDrop, CdkDropList } from '@angular/cdk/drag-drop';
import { TestbedHarnessEnvironment } from '@angular/cdk/testing/testbed';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { MatButtonHarness } from '@angular/material/button/testing';
import { MatButtonToggleHarness } from '@angular/material/button-toggle/testing';
import { MatCheckboxHarness } from '@angular/material/checkbox/testing';
import { MatChipOptionHarness } from '@angular/material/chips/testing';
import { MatDialogHarness } from '@angular/material/dialog/testing';
import { MatSnackBarHarness } from '@angular/material/snack-bar/testing';
import { App } from './app';
import { CommandTask, Run } from './core/models';
import { ProfileStore } from './core/profile-store';
import { Dashboard } from './features/dashboard/dashboard';

describe('App', () => {
  beforeEach(async () => {
    localStorage.removeItem('taskpad.theme');
    localStorage.removeItem('taskpad.taskViewMode');
    document.documentElement.dataset['theme'] = 'light';
    await TestBed.configureTestingModule({
      imports: [App, Dashboard],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();
  });

  it('should create the app', async () => {
    const fixture = TestBed.createComponent(App);
    TestBed.inject(HttpTestingController).expectOne('/api/v1/profiles').flush({ profiles: [] });
    await fixture.whenStable();
    const app = fixture.componentInstance;
    expect(app).toBeTruthy();
  });

  it('should render the TaskPad brand', async () => {
    const fixture = TestBed.createComponent(App);
    TestBed.inject(HttpTestingController).expectOne('/api/v1/profiles').flush({ profiles: [] });
    await fixture.whenStable();
    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.querySelector('.brand')?.textContent).toContain('TaskPad');
  });

  it('should apply the saved theme preference', async () => {
    localStorage.setItem('taskpad.theme', 'dark');
    TestBed.createComponent(App);
    TestBed.inject(HttpTestingController).expectOne('/api/v1/profiles').flush({ profiles: [] });
    await new Promise<void>((resolve) => window.setTimeout(resolve));

    expect(document.documentElement.dataset['theme']).toBe('dark');
  });

  it('should use the system theme without a saved preference', async () => {
    TestBed.createComponent(App);
    TestBed.inject(HttpTestingController).expectOne('/api/v1/profiles').flush({ profiles: [] });
    await new Promise<void>((resolve) => window.setTimeout(resolve));

    expect(document.documentElement.dataset['theme']).toBe('system');
  });

  it('should restore active runs when the app initializes', async () => {
    TestBed.createComponent(App);
    const http = TestBed.inject(HttpTestingController);
    const run: Run = {
      id: 'run-id',
      task: {
        profileId: 'profile-id',
        profileName: 'Development',
        taskId: 'task-id',
        taskName: 'Watch',
        description: '',
        command: 'watch build',
        workingDirectory: '',
        environment: {},
        timeoutSeconds: 0,
        requiresSudo: false,
      },
      status: 'running',
      pid: 123,
      startedAt: '2026-07-13T00:00:00Z',
      endedAt: null,
      exitCode: null,
      truncated: false,
    };

    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [
              {
                id: 'task-id',
                name: 'Watch',
                description: '',
                tags: [],
                command: 'watch build',
                workingDirectory: '',
                environment: {},
                timeoutSeconds: 0,
                requiresSudo: false,
                askForConfirmation: false,
                enabled: true,
                createdAt: '2026-07-13T00:00:00Z',
                updatedAt: '2026-07-13T00:00:00Z',
              },
            ],
            createdAt: '2026-07-13T00:00:00Z',
            updatedAt: '2026-07-13T00:00:00Z',
          },
          etag: 'etag',
        },
      ],
    });
    await new Promise<void>((resolve) => window.setTimeout(resolve));
    http.expectOne('/api/v1/profiles/profile-id/tasks/task-id/runs').flush({ runs: [run] });
    await new Promise<void>((resolve) => window.setTimeout(resolve));

    const store = TestBed.inject(ProfileStore);
    expect(store.isTaskRunning('task-id')).toBe(true);
    expect(store.runForTask('task-id')).toEqual(run);
    expect(store.latestRunForTask('task-id')).toEqual(run);

    store.recordRunStatus({
      ...run,
      status: 'succeeded',
      endedAt: '2026-07-13T00:00:01Z',
      exitCode: 0,
    });
  });

  it('should retain the selected run when the log drawer is hidden', async () => {
    const fixture = TestBed.createComponent(App);
    TestBed.inject(HttpTestingController).expectOne('/api/v1/profiles').flush({ profiles: [] });
    await fixture.whenStable();
    const store = TestBed.inject(ProfileStore);
    const run: Run = {
      id: 'run-id',
      task: {
        profileId: 'profile-id',
        profileName: 'Development',
        taskId: 'task-id',
        taskName: 'Watch',
        description: '',
        command: 'watch build',
        workingDirectory: '',
        environment: {},
        timeoutSeconds: 0,
        requiresSudo: false,
      },
      status: 'running',
      pid: 123,
      startedAt: '2026-07-13T00:00:00Z',
      endedAt: null,
      exitCode: null,
      truncated: false,
    };

    store.openRun(run);
    store.closeRun();

    expect(store.runDrawerOpen()).toBe(false);
    expect(store.selectedRun()).toBe(run);
  });

  it('should keep the log drawer closed when a task starts', async () => {
    const fixture = TestBed.createComponent(App);
    const http = TestBed.inject(HttpTestingController);
    const task: CommandTask = {
      id: 'task-id',
      name: 'Watch',
      description: '',
      tags: [],
      command: 'watch build',
      workingDirectory: '',
      environment: {},
      timeoutSeconds: 0,
      requiresSudo: false,
      askForConfirmation: false,
      enabled: true,
      createdAt: '2026-07-13T00:00:00Z',
      updatedAt: '2026-07-13T00:00:00Z',
    };
    const run: Run = {
      id: 'run-id',
      task: {
        profileId: 'profile-id',
        profileName: 'Development',
        taskId: task.id,
        taskName: task.name,
        description: task.description,
        command: task.command,
        workingDirectory: task.workingDirectory,
        environment: task.environment,
        timeoutSeconds: task.timeoutSeconds,
        requiresSudo: task.requiresSudo,
      },
      status: 'running',
      pid: 123,
      startedAt: '2026-07-13T00:00:00Z',
      endedAt: null,
      exitCode: null,
      truncated: false,
    };

    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [],
            createdAt: '2026-07-13T00:00:00Z',
            updatedAt: '2026-07-13T00:00:00Z',
          },
          etag: 'etag',
        },
      ],
    });
    await fixture.whenStable();

    const store = TestBed.inject(ProfileStore);
    const started = store.startRun(task);
    const startRequest = http.expectOne('/api/v1/profiles/profile-id/tasks/task-id/runs');
    expect(startRequest.request.headers.get('If-Match')).toBe('etag');
    expect(startRequest.request.body).toEqual({});
    startRequest.flush(run);
    await started;

    expect(store.runForTask(task.id)).toEqual(run);
    expect(store.latestRunForTask(task.id)).toEqual(run);
    expect(store.runDrawerOpen()).toBe(false);
    expect(store.selectedRun()).toBeNull();

    const cancellation = store.cancelRun(run.id);
    const duplicateCancellation = store.cancelRun(run.id);
    expect(store.isRunCanceling(run.id)).toBe(true);
    http.expectOne('/api/v1/runs/run-id').flush(null, { status: 202, statusText: 'Accepted' });
    await Promise.all([cancellation, duplicateCancellation]);
    expect(store.isRunCanceling(run.id)).toBe(true);

    store.recordRunStatus({
      ...run,
      status: 'succeeded',
      endedAt: '2026-07-13T00:00:01Z',
      exitCode: 0,
    });
    expect(store.latestRunForTask(task.id)?.status).toBe('succeeded');
    expect(store.isRunCanceling(run.id)).toBe(false);
  });

  it('should confirm configured task runs before starting them', async () => {
    const fixture = TestBed.createComponent(Dashboard);
    const http = TestBed.inject(HttpTestingController);
    const store = TestBed.inject(ProfileStore);
    const timestamp = '2026-07-13T00:00:00Z';
    const task: CommandTask = {
      id: 'task-id',
      name: 'Production deploy',
      description: '',
      tags: [],
      command: 'deploy production',
      workingDirectory: '',
      environment: {},
      timeoutSeconds: 0,
      requiresSudo: false,
      askForConfirmation: true,
      enabled: true,
      createdAt: timestamp,
      updatedAt: timestamp,
    };
    const initialization = store.initialize();
    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [task],
            createdAt: timestamp,
            updatedAt: timestamp,
          },
          etag: 'etag',
        },
      ],
    });
    await new Promise<void>((resolve) => window.setTimeout(resolve));
    http.expectOne('/api/v1/profiles/profile-id/tasks/task-id/runs').flush({ runs: [] });
    await initialization;
    await fixture.whenStable();

    const dashboardLoader = TestbedHarnessEnvironment.loader(fixture);
    const rootLoader = TestbedHarnessEnvironment.documentRootLoader(fixture);
    const runButton = await dashboardLoader.getHarness(
      MatButtonHarness.with({ selector: 'button[aria-label="Run Production deploy"]' }),
    );

    await runButton.click();
    let dialog = await rootLoader.getHarness(MatDialogHarness);
    expect(await dialog.getTitleText()).toBe('Run task?');
    expect(await dialog.getContentText()).toContain('Production deploy');
    http.expectNone('/api/v1/profiles/profile-id/tasks/task-id/runs');
    await (await dialog.getHarness(MatButtonHarness.with({ text: 'Cancel' }))).click();
    await fixture.whenStable();
    http.expectNone('/api/v1/profiles/profile-id/tasks/task-id/runs');
    await new Promise<void>((resolve) => window.setTimeout(resolve, 200));
    expect(await rootLoader.getAllHarnesses(MatDialogHarness)).toHaveLength(0);

    await runButton.click();
    dialog = await rootLoader.getHarness(MatDialogHarness);
    await (await dialog.getHarness(MatButtonHarness.with({ text: /Run task/ }))).click();
    await fixture.whenStable();
    await new Promise<void>((resolve) => window.setTimeout(resolve, 200));
    const startRequest = http.expectOne('/api/v1/profiles/profile-id/tasks/task-id/runs');
    expect(startRequest.request.headers.get('If-Match')).toBe('etag');
    expect(startRequest.request.body).toEqual({});
    startRequest.flush({
      id: 'run-id',
      task: {
        profileId: 'profile-id',
        profileName: 'Development',
        taskId: task.id,
        taskName: task.name,
        description: task.description,
        command: task.command,
        workingDirectory: task.workingDirectory,
        environment: task.environment,
        timeoutSeconds: task.timeoutSeconds,
        requiresSudo: task.requiresSudo,
      },
      status: 'succeeded',
      pid: null,
      startedAt: timestamp,
      endedAt: timestamp,
      exitCode: 0,
      truncated: false,
    });
    await fixture.whenStable();

    expect(store.latestRunForTask(task.id)?.id).toBe('run-id');
  });

  it('should collect task parameters before starting a run', async () => {
    const fixture = TestBed.createComponent(Dashboard);
    const http = TestBed.inject(HttpTestingController);
    const store = TestBed.inject(ProfileStore);
    const timestamp = '2026-07-13T00:00:00Z';
    const task: CommandTask = {
      id: 'parameter-task-id',
      name: 'Deploy release',
      description: '',
      tags: [],
      command: 'deploy "$CHANNEL"',
      workingDirectory: '',
      environment: {},
      parameters: [
        {
          name: 'CHANNEL',
          description: 'Release channel',
          defaultValue: '',
          required: true,
          secret: false,
        },
        {
          name: 'TOKEN',
          description: 'Deployment token',
          defaultValue: '',
          required: true,
          secret: true,
        },
      ],
      timeoutSeconds: 0,
      requiresSudo: false,
      askForConfirmation: false,
      enabled: true,
      createdAt: timestamp,
      updatedAt: timestamp,
    };
    const initialization = store.initialize();
    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [task],
            createdAt: timestamp,
            updatedAt: timestamp,
          },
          etag: 'parameter-etag',
        },
      ],
    });
    await new Promise<void>((resolve) => window.setTimeout(resolve));
    http.expectOne('/api/v1/profiles/profile-id/tasks/parameter-task-id/runs').flush({ runs: [] });
    await initialization;
    await fixture.whenStable();

    const dashboardLoader = TestbedHarnessEnvironment.loader(fixture);
    const rootLoader = TestbedHarnessEnvironment.documentRootLoader(fixture);
    const runButton = await dashboardLoader.getHarness(
      MatButtonHarness.with({ selector: 'button[aria-label="Run Deploy release"]' }),
    );
    await runButton.click();
    const dialog = await rootLoader.getHarness(MatDialogHarness);
    expect(await dialog.getTitleText()).toBe('Deploy release');

    const inputs = [
      ...document.querySelectorAll<HTMLInputElement>('mat-dialog-container .parameter-input'),
    ];
    expect(inputs).toHaveLength(2);
    inputs[0].value = 'stable';
    inputs[0].dispatchEvent(new Event('input', { bubbles: true }));
    inputs[1].value = 'temporary token';
    inputs[1].dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    await (await dialog.getHarness(MatButtonHarness.with({ text: /Continue/ }))).click();
    await fixture.whenStable();
    await new Promise<void>((resolve) => window.setTimeout(resolve, 200));
    expect(await rootLoader.getAllHarnesses(MatDialogHarness)).toHaveLength(0);

    const startRequest = http.expectOne('/api/v1/profiles/profile-id/tasks/parameter-task-id/runs');
    expect(startRequest.request.body).toEqual({
      parameters: { CHANNEL: 'stable', TOKEN: 'temporary token' },
    });
    startRequest.flush({
      id: 'parameter-run-id',
      task: {
        profileId: 'profile-id',
        profileName: 'Development',
        taskId: task.id,
        taskName: task.name,
        description: task.description,
        command: task.command,
        workingDirectory: task.workingDirectory,
        environment: task.environment,
        parameters: task.parameters,
        timeoutSeconds: task.timeoutSeconds,
        requiresSudo: false,
      },
      status: 'succeeded',
      pid: null,
      startedAt: timestamp,
      endedAt: timestamp,
      exitCode: 0,
      truncated: false,
    });
    await fixture.whenStable();

    expect(store.latestRunForTask(task.id)?.id).toBe('parameter-run-id');
  });

  it('should ignore a canceled parameter prompt', async () => {
    const fixture = TestBed.createComponent(Dashboard);
    const http = TestBed.inject(HttpTestingController);
    const store = TestBed.inject(ProfileStore);
    const timestamp = '2026-07-13T00:00:00Z';
    const task: CommandTask = {
      id: 'parameter-task-id',
      name: 'Deploy release',
      description: '',
      tags: [],
      command: 'deploy "$CHANNEL"',
      workingDirectory: '',
      environment: {},
      parameters: [
        {
          name: 'CHANNEL',
          description: 'Release channel',
          defaultValue: '',
          required: true,
          secret: false,
        },
      ],
      timeoutSeconds: 0,
      requiresSudo: false,
      askForConfirmation: false,
      enabled: true,
      createdAt: timestamp,
      updatedAt: timestamp,
    };
    const initialization = store.initialize();
    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [task],
            createdAt: timestamp,
            updatedAt: timestamp,
          },
          etag: 'parameter-etag',
        },
      ],
    });
    await new Promise<void>((resolve) => window.setTimeout(resolve));
    http.expectOne('/api/v1/profiles/profile-id/tasks/parameter-task-id/runs').flush({ runs: [] });
    await initialization;
    await fixture.whenStable();

    const dashboardLoader = TestbedHarnessEnvironment.loader(fixture);
    const rootLoader = TestbedHarnessEnvironment.documentRootLoader(fixture);
    const runButton = await dashboardLoader.getHarness(
      MatButtonHarness.with({ selector: 'button[aria-label="Run Deploy release"]' }),
    );
    await runButton.click();
    const dialog = await rootLoader.getHarness(MatDialogHarness);
    await (await dialog.getHarness(MatButtonHarness.with({ text: 'Cancel' }))).click();
    await fixture.whenStable();

    http.expectNone('/api/v1/profiles/profile-id/tasks/parameter-task-id/runs');
    expect(await rootLoader.getAllHarnesses(MatSnackBarHarness)).toHaveLength(0);
  });

  it('should request an ephemeral password for sudo task runs', async () => {
    const fixture = TestBed.createComponent(Dashboard);
    const http = TestBed.inject(HttpTestingController);
    const store = TestBed.inject(ProfileStore);
    const timestamp = '2026-07-13T00:00:00Z';
    const task: CommandTask = {
      id: 'sudo-task-id',
      name: 'Restart service',
      description: '',
      tags: [],
      command: 'systemctl restart taskpad-worker',
      workingDirectory: '',
      environment: {},
      timeoutSeconds: 0,
      requiresSudo: true,
      askForConfirmation: true,
      enabled: true,
      createdAt: timestamp,
      updatedAt: timestamp,
    };
    const initialization = store.initialize();
    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [task],
            createdAt: timestamp,
            updatedAt: timestamp,
          },
          etag: 'sudo-etag',
        },
      ],
    });
    await new Promise<void>((resolve) => window.setTimeout(resolve));
    http.expectOne('/api/v1/profiles/profile-id/tasks/sudo-task-id/runs').flush({ runs: [] });
    await initialization;
    await fixture.whenStable();

    const dashboardLoader = TestbedHarnessEnvironment.loader(fixture);
    const rootLoader = TestbedHarnessEnvironment.documentRootLoader(fixture);
    const runButton = await dashboardLoader.getHarness(
      MatButtonHarness.with({ selector: 'button[aria-label="Run Restart service"]' }),
    );
    expect(
      fixture.nativeElement
        .querySelector('.task-card.requires-sudo .task-icon')
        ?.getAttribute('aria-label'),
    ).toBe('Sudo task');

    await runButton.click();
    let dialog = await rootLoader.getHarness(MatDialogHarness);
    expect(await dialog.getTitleText()).toBe('Run with sudo?');
    expect(await dialog.getContentText()).toContain(task.command);
    http.expectNone('/api/v1/profiles/profile-id/tasks/sudo-task-id/runs');
    await (await dialog.getHarness(MatButtonHarness.with({ text: 'Cancel' }))).click();
    await fixture.whenStable();
    http.expectNone('/api/v1/profiles/profile-id/tasks/sudo-task-id/runs');
    await new Promise<void>((resolve) => window.setTimeout(resolve, 200));
    expect(await rootLoader.getAllHarnesses(MatDialogHarness)).toHaveLength(0);

    await runButton.click();
    dialog = await rootLoader.getHarness(MatDialogHarness);
    const passwordInput = document.querySelector<HTMLInputElement>(
      'mat-dialog-container .sudo-password-input',
    )!;
    passwordInput.value = 'temporary secret';
    passwordInput.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    expect(passwordInput.value).toBe('temporary secret');
    expect(passwordInput.checkValidity()).toBe(true);
    expect(passwordInput.form?.checkValidity()).toBe(true);
    const sudoButton = document.querySelector<HTMLButtonElement>(
      'mat-dialog-container button[type="submit"]',
    )!;
    expect(sudoButton.disabled).toBe(false);
    await (await dialog.getHarness(MatButtonHarness.with({ text: /Run with sudo/ }))).click();
    await fixture.whenStable();
    await new Promise<void>((resolve) => window.setTimeout(resolve, 200));
    expect(await rootLoader.getAllHarnesses(MatDialogHarness)).toHaveLength(0);

    const startRequest = http.expectOne('/api/v1/profiles/profile-id/tasks/sudo-task-id/runs');
    expect(startRequest.request.headers.get('If-Match')).toBe('sudo-etag');
    expect(startRequest.request.body).toEqual({ sudoPassword: 'temporary secret' });
    startRequest.flush({
      id: 'sudo-run-id',
      task: {
        profileId: 'profile-id',
        profileName: 'Development',
        taskId: task.id,
        taskName: task.name,
        description: task.description,
        command: task.command,
        workingDirectory: task.workingDirectory,
        environment: task.environment,
        timeoutSeconds: task.timeoutSeconds,
        requiresSudo: true,
      },
      status: 'succeeded',
      pid: null,
      startedAt: timestamp,
      endedAt: timestamp,
      exitCode: 0,
      truncated: false,
    });
    await fixture.whenStable();

    expect(store.latestRunForTask(task.id)?.id).toBe('sudo-run-id');
  });

  it('should show rejected task runs in a Material snackbar', async () => {
    const fixture = TestBed.createComponent(App);
    const http = TestBed.inject(HttpTestingController);
    const task: CommandTask = {
      id: 'task-id',
      name: 'Watch',
      description: '',
      tags: [],
      command: 'watch build',
      workingDirectory: '',
      environment: {},
      timeoutSeconds: 0,
      requiresSudo: false,
      askForConfirmation: false,
      enabled: true,
      createdAt: '2026-07-13T00:00:00Z',
      updatedAt: '2026-07-13T00:00:00Z',
    };

    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [],
            createdAt: '2026-07-13T00:00:00Z',
            updatedAt: '2026-07-13T00:00:00Z',
          },
          etag: 'etag',
        },
      ],
    });
    await fixture.whenStable();

    const run = TestBed.inject(ProfileStore).startRun(task);
    const startRequest = http.expectOne('/api/v1/profiles/profile-id/tasks/task-id/runs');
    expect(startRequest.request.headers.get('If-Match')).toBe('etag');
    expect(startRequest.request.body).toEqual({});
    startRequest.flush(
      { error: { code: 'active_run', message: 'task already has an active run' } },
      { status: 409, statusText: 'Conflict' },
    );
    await run;
    await fixture.whenStable();

    const loader = TestbedHarnessEnvironment.documentRootLoader(fixture);
    const snackbar = await loader.getHarness(MatSnackBarHarness);
    expect(await snackbar.getMessage()).toBe('task already has an active run');
    expect(await snackbar.getActionDescription()).toBe('Dismiss');
  });

  it('should discover tasks with search, tags, and compact view', async () => {
    const fixture = TestBed.createComponent(Dashboard);
    const http = TestBed.inject(HttpTestingController);
    const store = TestBed.inject(ProfileStore);
    const initialization = store.initialize();
    const timestamp = '2026-07-13T00:00:00Z';
    http.expectOne('/api/v1/profiles').flush({
      profiles: [
        {
          profile: {
            id: 'profile-id',
            name: 'Development',
            description: '',
            tasks: [
              {
                id: 'build-id',
                name: 'Build',
                description: 'Compile the application',
                tags: ['CI', 'Go'],
                command: 'go build ./...',
                workingDirectory: '',
                environment: {},
                timeoutSeconds: 0,
                requiresSudo: false,
                askForConfirmation: false,
                enabled: true,
                createdAt: timestamp,
                updatedAt: timestamp,
              },
              {
                id: 'deploy-id',
                name: 'Deploy',
                description: 'Apply the manifests',
                tags: ['Kubernetes'],
                command: 'kubectl apply -f deploy',
                workingDirectory: '',
                environment: {},
                timeoutSeconds: 0,
                requiresSudo: false,
                askForConfirmation: false,
                enabled: true,
                createdAt: timestamp,
                updatedAt: timestamp,
              },
            ],
            createdAt: timestamp,
            updatedAt: timestamp,
          },
          etag: 'etag',
        },
      ],
    });
    await new Promise<void>((resolve) => window.setTimeout(resolve));
    http.expectOne('/api/v1/profiles/profile-id/tasks/build-id/runs').flush({ runs: [] });
    http.expectOne('/api/v1/profiles/profile-id/tasks/deploy-id/runs').flush({ runs: [] });
    await initialization;
    await fixture.whenStable();

    const element = fixture.nativeElement as HTMLElement;
    const taskNames = () =>
      [...element.querySelectorAll('.task-card h2')].map((heading) => heading.textContent?.trim());
    expect(taskNames()).toEqual(['Build', 'Deploy']);
    expect(element.querySelector('.command-summary')).toBeNull();
    expect(element.textContent).not.toContain('go build ./...');
    expect(element.textContent).not.toContain('kubectl apply -f deploy');

    store.recordRunStatus({
      id: 'build-run-id',
      task: {
        profileId: 'profile-id',
        profileName: 'Development',
        taskId: 'build-id',
        taskName: 'Build',
        description: 'Compile the application',
        command: 'go build ./...',
        workingDirectory: '',
        environment: {},
        timeoutSeconds: 0,
        requiresSudo: false,
      },
      status: 'running',
      pid: 123,
      startedAt: timestamp,
      endedAt: null,
      exitCode: null,
      truncated: false,
    });
    const dashboardLoader = TestbedHarnessEnvironment.loader(fixture);
    const runningOnly = await dashboardLoader.getHarness(
      MatCheckboxHarness.with({ label: 'Running only' }),
    );
    await runningOnly.check();
    await fixture.whenStable();
    expect(taskNames()).toEqual(['Build']);
    await runningOnly.uncheck();
    await fixture.whenStable();
    expect(taskNames()).toEqual(['Build', 'Deploy']);

    const search = element.querySelector<HTMLInputElement>('input[type="search"]')!;
    search.value = 'kubectl';
    search.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    expect(taskNames()).toEqual(['Deploy']);

    element.querySelector<HTMLButtonElement>('button[aria-label="Clear task search"]')!.click();
    await fixture.whenStable();
    const kubernetesTag = await dashboardLoader.getHarness(
      MatChipOptionHarness.with({ text: 'Kubernetes' }),
    );
    await kubernetesTag.select();
    await fixture.whenStable();
    expect(taskNames()).toEqual(['Deploy']);

    const viewToggles = await dashboardLoader.getAllHarnesses(MatButtonToggleHarness);
    const compactView = (
      await Promise.all(
        viewToggles.map(async (toggle) => ({ toggle, label: await toggle.getAriaLabel() })),
      )
    ).find((candidate) => candidate.label === 'Compact view')!.toggle;
    await compactView.check();
    await fixture.whenStable();
    expect(element.querySelector('.task-grid')?.classList.contains('compact-view')).toBe(true);
    const compactCard = element.querySelector<HTMLElement>('.task-card');
    expect(
      compactCard?.querySelector('.task-card-header .compact-task-tags')?.textContent,
    ).toContain('Kubernetes');
    const actionButtons = [
      ...(compactCard?.querySelectorAll<HTMLButtonElement>('mat-card-actions button') ?? []),
    ];
    expect(actionButtons.at(-1)?.getAttribute('aria-label')).toBe('Actions for Deploy');
    expect(localStorage.getItem('taskpad.taskViewMode')).toBe('compact');
  });

  it('should reorder tasks in grid and compact views', async () => {
    const fixture = TestBed.createComponent(Dashboard);
    const http = TestBed.inject(HttpTestingController);
    const store = TestBed.inject(ProfileStore);
    const timestamp = '2026-07-13T00:00:00Z';
    const tasks: CommandTask[] = ['Build', 'Test', 'Deploy'].map((name) => ({
      id: `${name.toLocaleLowerCase()}-id`,
      name,
      description: '',
      tags: [],
      command: name.toLocaleLowerCase(),
      workingDirectory: '',
      environment: {},
      timeoutSeconds: 0,
      requiresSudo: false,
      askForConfirmation: false,
      enabled: true,
      createdAt: timestamp,
      updatedAt: timestamp,
    }));
    const profile = {
      id: 'profile-id',
      name: 'Development',
      description: '',
      tasks,
      createdAt: timestamp,
      updatedAt: timestamp,
    };
    const initialization = store.initialize();
    http.expectOne('/api/v1/profiles').flush({
      profiles: [{ profile, etag: 'etag-1' }],
    });
    await new Promise<void>((resolve) => window.setTimeout(resolve));
    for (const task of tasks) {
      http.expectOne(`/api/v1/profiles/profile-id/tasks/${task.id}/runs`).flush({ runs: [] });
    }
    await initialization;
    await fixture.whenStable();

    const dropList = fixture.debugElement
      .query(By.directive(CdkDropList))
      .injector.get<CdkDropList<CommandTask[]>>(CdkDropList);
    const emitDrop = (previousIndex: number, currentIndex: number) => {
      dropList.dropped.emit({
        previousIndex,
        currentIndex,
        previousContainer: dropList,
        container: dropList,
        item: null,
        isPointerOverContainer: true,
        distance: { x: 0, y: 0 },
        dropPoint: { x: 0, y: 0 },
        event: new MouseEvent('mouseup'),
      } as unknown as CdkDragDrop<CommandTask[]>);
    };

    expect(dropList.orientation).toBe('mixed');
    expect(fixture.nativeElement.querySelectorAll('.task-drag-handle')).toHaveLength(3);
    emitDrop(0, 2);
    const gridRequest = http.expectOne('/api/v1/profiles/profile-id/tasks/order');
    expect(gridRequest.request.headers.get('If-Match')).toBe('etag-1');
    expect(gridRequest.request.body).toEqual({
      taskIds: ['test-id', 'deploy-id', 'build-id'],
    });
    gridRequest.flush({
      profile: { ...profile, tasks: [tasks[1], tasks[2], tasks[0]] },
      etag: 'etag-2',
    });
    await fixture.whenStable();

    const loader = TestbedHarnessEnvironment.loader(fixture);
    const compactView = (
      await Promise.all(
        (await loader.getAllHarnesses(MatButtonToggleHarness)).map(async (toggle) => ({
          toggle,
          label: await toggle.getAriaLabel(),
        })),
      )
    ).find((candidate) => candidate.label === 'Compact view')!.toggle;
    await compactView.check();
    await fixture.whenStable();
    expect(dropList.orientation).toBe('vertical');

    emitDrop(2, 0);
    const compactRequest = http.expectOne('/api/v1/profiles/profile-id/tasks/order');
    expect(compactRequest.request.headers.get('If-Match')).toBe('etag-2');
    expect(compactRequest.request.body).toEqual({
      taskIds: ['build-id', 'test-id', 'deploy-id'],
    });
    compactRequest.flush({ profile, etag: 'etag-3' });
    await fixture.whenStable();

    expect(store.selectedProfile()?.tasks.map((task) => task.name)).toEqual([
      'Build',
      'Test',
      'Deploy',
    ]);
  });
});
