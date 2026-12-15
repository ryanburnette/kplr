## Why

A recipe that needs GitHub pull requests currently has to configure the Git transport bridge and provide an SSH port. Reviewers cannot tell which commands share a credential boundary from the component list.

## What Changes

- Add optional, independent `bridge/gh` and `bridge/tea` components and guest clients.
- Keep fetch and push on `bridge/git`. Preserve existing combined policies for older recipes and identify them during inspection.
- Share authenticated request handling across built-in adapters. Bind each worker to its own allowed commands.

## Capabilities

### Modified Capabilities

- `recipes` gains independent repository surfaces and migration checks.

## Impact

This changes recipe validation, inspection, worker preparation and guest builds. Existing manifests keep their version. No new public CLI commands or host credentials are required.
