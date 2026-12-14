# Axern Agent Contract

## Current Implementation

Use the [domain model](docs/product/domain-model.md) and [architecture index](docs/README.md#architecture) to check the behavior of this checkout. When comparing designs, distinguish current compatibility and safety requirements from choices under discussion.

- A Run binds an Environment to one Allocation. Process, file, terminal, SSH, and Tunnel access use its exact, never-reused Allocation ID. The SDK exposes this execution as a Sandbox.
- A Workspace retains files independently of execution and admits one fenced writer. Reusing files never redirects access from an earlier Allocation. Callers manage task and conversation state.
- The Linux node runs gVisor (`runsc`). Missing isolation, enforcement, or platform capabilities must fail closed.
- PostgreSQL holds authoritative control state. Node recovery records cannot grant execution authority. Update internal schema and its consumers together and preserve published compatibility requirements.
- Deployments use operator-supplied settings. Keep credentials and private account details out of source control.

## Working Rules

- Apply this contract repository-wide. Subtree `AGENTS.md` files add module-specific ownership and verification rules. Use the [Module Guide](.x/module-guide.md) to locate owners, [Coding Standards](.x/coding-standards.md) for implementation rules, and the [Stable Domain Model](docs/product/domain-model.md) for public identity or lifecycle changes.
- Keep behavior in its owning package, depend on narrow capabilities, and do not add catch-all helpers, bridge aliases, or parallel lifecycle paths.
- When a helper creates a resource and then waits for readiness, capture its acknowledged ID before waiting. If the helper owns cleanup, retain that ID until release succeeds or the API confirms absence. Cover interrupted cleanup through the public caller, including resources acquired during partial startup.
- Change durable contracts atomically across callers, generated code, tests, and their single authoritative document.

## Validation And Documentation

- Run `make verify-changed-plan` and `make verify-changed`. Run the applicable Linux or integration gates separately as described in the [Verification Tiers](docs/verification/local-full-verification.md). Protobuf generation must finish before consumers run.
- Keep local verification logs, generated audit snapshots, and task notes in the ignored repository-root `work/` directory or outside the checkout. Keep these files out of commits and GitHub PRs, including PR commit history. Report the tested commit, commands, and results in the PR description.
- Keep commands in READMEs or runbooks, current behavior in architecture documents, and version-specific changes in release notes. Run `make agent-doc-check` for Markdown changes.
