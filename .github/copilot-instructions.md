- [x] Verify that the copilot-instructions.md file in the .github directory is created.

- [x] Clarify Project Requirements
      TaskPad is a Go and Angular monorepo. The backend persists profiles and executes Bash command tasks; the Angular frontend manages profiles, tasks, runs, and live SSE logs.

- [x] Scaffold the Project
      The Go module is at the repository root and the Angular 22 standalone application is under web/ with SCSS, routing, strict TypeScript, Vitest, Material M3, and an API proxy.

- [x] Customize the Project
      Implemented the profile/task/run domain, persistence, command runner, HTTP/SSE API, Angular management UI and dashboard, and embedded production assets.

- [x] Install Required Extensions
      No additional extensions are required.

- [x] Compile the Project
      The verification task builds and tests both the Go backend and Angular frontend.

- [x] Create and Run Task
      The TaskPad verification task runs root vet, test, frontend build, and binary build scripts.

- [x] Launch the Project
      Intentionally skipped automatic launch; run only when explicitly requested.

- [x] Ensure Documentation is Complete
      The README covers builds, configuration, security, backups, API behavior, and operational limitations.

- Work through each checklist item systematically.
- Keep communication concise and focused.
- Follow development best practices.
- Keep the Go and Angular layers strongly typed and independently testable.
- Bind the backend to a loopback address by default.
- Treat task commands as trusted local code and document that security boundary.
