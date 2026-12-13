# First usable release

1. Validate a no-CGO native window and GPU path for Linux, macOS and Windows. Prefer Vulkan; record driver/runtime requirements and any compromises.
2. Provide an immediate-mode frame API: application-owned values, stable interaction identities, responsive logical coordinates, theme defaults, text and common controls.
3. Expose a custom drawing surface and a native graphics escape hatch. Build a runnable TODO example that exercises layout, input and rendering.
4. Run interaction tests, build with CGO disabled for each target, and smoke-test a native window wherever the environment permits.
5. Deliver setup/API instructions and a handoff recording actual verification, known gaps and next steps. A full production editor is a long-term use case, not the first release's acceptance test.

## Replaceable backends (after snapshot 0860b16)

Use Go build constraints: native by default, `-tags sdl3` for the existing runtime. Keep one widget tree, input model, text metrics and canvas demo. Implement Goi's native rendering and input integration on GoGPU's Go window and wgpu platform bindings. Check both dependency graphs, cross-build both configurations and exercise both on Linux before updating the handoff.
