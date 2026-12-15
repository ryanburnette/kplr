## Context

Git streams an SSH session. Forge commands return a status and output. Both already use the same authenticated request format.

## Decisions

Register one worker per component. Give each a distinct endpoint, launch token and repository policy. A host-selected adapter must authorize the tool before parsing any operation, including API calls. Reuse the existing argument parsers and repository checks. Never accept an arbitrary host command.

Bind guest commands separately from host access. A dedicated client always uses its own endpoint. Old Git client bindings continue using the original endpoint for combined recipes. A local PR checkout still needs Git fetch access.

## Migration and risks

Reject a separate forge component while Git still declares operations for that forge. Otherwise removing permission from the new policy could leave the old path open. Move all operations for one forge and update its guest binding together. Rebuild the guest image. Reverting both changes restores the previous arrangement.

Project-provided host executables and new forge operations are outside this change.
