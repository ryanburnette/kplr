## ADDED Requirements

### Requirement: Independent repository bridges

A recipe SHALL be able to select any combination of Git transport, GitHub and Gitea. Each worker SHALL have its own token, endpoint and repository allowlist. Inspection SHALL identify each declared surface without contacting a forge.

#### Scenario: Forge only

- **WHEN** a recipe selects only `bridge/gh` for a GitHub repository with `pr_read`
- **THEN** the worker accepts an allowed GitHub PR query without SSH configuration
- **AND** it denies SSH, Tea, unauthorized operations and other repositories

#### Scenario: Separate clients and policies

- **WHEN** a recipe selects all three components
- **THEN** the built-in Git, gh and tea clients use their respective workers
- **AND** Git transport grants no forge access and forge workers reject requests for another tool including API requests

#### Scenario: Invalid scope

- **WHEN** a forge policy declares fetch, push or a destination for the wrong forge
- **THEN** recipe validation fails before launch

### Requirement: Combined policy compatibility

Existing combined Git policies and client bindings SHALL remain usable. Inspection SHALL identify legacy forge access.

#### Scenario: Existing combined policy

- **WHEN** Git grants fetch and GitHub PR reads without a separate GitHub component
- **THEN** the existing Git endpoint continues to support both operations

#### Scenario: Overlapping policies

- **WHEN** Git grants a forge operation and a separate component selects the same forge
- **THEN** the recipe is rejected with migration guidance
