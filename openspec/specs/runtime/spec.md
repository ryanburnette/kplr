# Runtime lifecycle

## Purpose

Define how the CLI hands a workload to a runtime on a trusted host.
These requirements describe lifecycle behavior. Runtime adapters enforce
the sandbox differently, and each needs live tests of its own enforcement.

## Requirements

### Requirement: Separate inspection from execution

The CLI SHALL inspect a recipe without preparing the workload, building
an image, starting bridge workers or launching a sandbox.

#### Scenario: Inspect before provisioning the launcher

- **WHEN** a project declares a local launcher whose file is still missing
- **THEN** inspection reports the declared path without running the launcher

### Requirement: Prepare the launch plan

The selected runtime SHALL prepare the launch plan before other components
contribute their inputs. The CLI SHALL stop before launch if preparation fails.

#### Scenario: Missing project launcher

- **WHEN** a selected project launcher cannot be read during preparation
- **THEN** the CLI reports which component failed and does not invoke the runtime's launch operation

### Requirement: Build before execution

When the first argument to `run` is `--build`, the runtime SHALL build the
sandbox image before starting the workload. It SHALL consume the build flag
and preserve the remaining command arguments.

#### Scenario: Failed build

- **WHEN** the image build fails
- **THEN** the runtime reports failure without running an older image

#### Scenario: Missing named Apple Container input

- **WHEN** the build requests a named context that no component supplied
- **THEN** the runtime identifies the missing context before calling the builder

### Requirement: Establish the sandbox before running the workload

The runtime SHALL stop before starting the workload if required network
setup fails. Apple Container SHALL apply guest firewall rules before dropping
privileges and executing the workload. Colima Compose SHALL apply its VM
firewall before invoking the sandbox service.

#### Scenario: Invalid Apple Container network

- **WHEN** the newly created network has no usable private IPv4 gateway
- **THEN** the runtime refuses to start the container and attempts to delete the network

#### Scenario: Colima firewall failure

- **WHEN** the VM rejects the firewall configuration
- **THEN** the launcher exits unsuccessfully without invoking Compose run

### Requirement: Exit and cleanup

The runtime SHALL propagate the exit status returned by the workload runner.
On normal completion or a handled failure it SHALL attempt to release
per-launch resources it created. Persistent volumes and built images remain
available for reuse.

#### Scenario: Nonzero workload exit

- **WHEN** the workload runner returns status 7
- **THEN** the CLI returns status 7 after attempting cleanup

#### Scenario: Colima setup fails

- **WHEN** a build or firewall command fails after the launcher has installed its cleanup trap
- **THEN** the launcher attempts to remove its temporary directory before exiting
