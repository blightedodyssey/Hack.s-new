# 1. The orchestrator's window runs whole in a background service

Date: 2026-12-30

## Context

The orchestrator has to go on when its terminal is closed, and the window is only to be a view of it. Until now one program owns everything that happens in a window, and ending it ends its tools.

## Decision

The service runs the window as it is, only without a terminal (`internal/service`). The program in the terminal draws the pictures it gets and sends back keys, pastes, clicks and the size.

Nothing is drawn while nobody looks, so nothing counts as seen then. Whoever looks anew has to see a question again before a yes counts.

It starts when it is first asked for and ends with its last window. Nothing is installed.

The idea of a server that owns the terminals, with a client that attaches, is that of [herdr](https://github.com/herdrdev/herdr) (Apache-2.0). No code is taken from it. That the socket belongs to the person alone, and that they are checked with `SO_PEERCRED`, is as in `internal/feed`.

What comes over the socket counts as the person's keys, and an agent runs as the same user. So the service turns away what an agent started: it knows that by the mark every tool gets (`internal/procs`), and by its own parentage, for which it adopts what loses its parent. This does not reach a program that an agent has someone else start, such as through `systemd-run`.

## Other way

The service could own only the agents and their work, and the window could stay a program of its own that draws from what the service tells it. That would mean writing the window anew, with all its rules about what counts as an answer. It was not worth that for one view.

## Consequences

- Every rule of the window holds in the service without being written twice.
- Ordinary windows (`borderline`) run as before, without a service.
- The service's environment is that of the terminal that started it.
- Only one terminal shows a window at a time.
