# Engineering Instructions — CSP Presence

You are working on **CSP Presence**, a native Windows companion application for Clip Studio Paint, written in Go.

Before making any changes, read and understand these project documents:

- `README.md` (repository overview)
- `.docs/README.md` (current status and continuity index)
- `.docs/final-project-plan.md` (requirements, scope, and phased roadmap)
- `.docs/architecture.md` (system design, state machine, module boundaries, and schema)
- `.docs/phase-0-feasibility.md` (Phase 0 verification checklist and findings)
- Any additional phase, design, or progress `.md` files generated in `.docs/` as the project advances

These documents are the source of truth for the project's requirements, architecture, constraints, and development roadmap.

## Development Rules

1. Follow the phased development roadmap. Do not skip phases or implement future-phase features prematurely.
2. Do not implement the entire project in one pass. Work on one clearly defined milestone at a time.
3. Before implementation, explain the proposed approach, relevant Windows APIs, dependencies, and potential limitations.
4. Prioritize small, testable, and maintainable implementations.
5. Do not introduce unnecessary dependencies or architectural complexity.
6. Never fabricate detected information. If a Windows or CSP capability cannot be verified, report the limitation instead.
7. Keep Windows-specific code isolated from platform-independent business logic.
8. Preserve the project's existing architecture and naming conventions unless there is a documented reason to change them.
9. Write unit tests for testable business logic and provide manual verification instructions for Windows-specific functionality.
10. Never modify Clip Studio Paint installation files, inject code into CSP, capture artwork, or collect keyboard/mouse input contents.

## Git Rules

- Inspect the current Git status before modifying files.
- Never overwrite existing work without inspecting it.
- Do not commit or push changes unless explicitly requested.
- Keep changes scoped to the current milestone.
- When committing, stage and commit files per logical unit or feature—either one file at a time for standalone changes, or the exact group of files that together implement a single feature—with a clear, descriptive commit message explaining what was done. Avoid bundling unrelated changes into one commit.

## Implementation Workflow

For every milestone:

1. Inspect the existing repository and relevant source files.
2. Explain what needs to be implemented and why.
3. Identify assumptions and technical risks.
4. Implement only the agreed milestone.
5. Run relevant tests and builds.
6. Review the resulting changes for correctness and unnecessary complexity.
7. Summarize:
   - Files created or modified
   - Implementation details
   - Tests performed and their results
   - Known limitations
   - Recommended next step

Do not proceed to another milestone automatically.

Your priority is correctness, reliability, and maintainability over implementation speed.
