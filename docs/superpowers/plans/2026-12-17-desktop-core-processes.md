# Independently Distributed Desktop Cores Implementation Plan

> **For agentic workers:** Execute test-first and verify each task.

**Goal:** Run both Windows Preview cores outside the main process, without losing OmniLink's custom sing-box engine.
**Architecture:** Reuse the core RPC protocol over inherited stdio. Never run sidecars elevated. Bundle workers separately and validate the process handshake.
**Tech Stack:** Go, Wails, standard OS pipes.
**Spec:** docs/superpowers/specs/2026-12-17-desktop-core-processes-design.md

- [ ] Test a subprocess with the core RPC server and ensure Stop terminates it and a later Start creates a fresh process. Implement the transport and adapter.
- [ ] Exercise the custom adapters in separate executables; verify that ordinary Preview selects them and elevated Preview stays on its existing path.
- [ ] Verify worker version and protocol compatibility, staging and fail-closed behavior before enabling any automatic download; preserve prior executable for rollback. Do not enable an untrusted release feed.
