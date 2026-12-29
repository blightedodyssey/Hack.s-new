# 7. Limits and costs

Border-line itself costs nothing. The agents use your own plans with Anthropic, OpenAI and Google, under their terms.

## The numbers in a tile

![The bottom of Claude Code's tile: context 87%, 5h 42%, 7d 5%](pictures/numbers.svg)

| Number | What it means |
|---|---|
| `context 87%` | The conversation is 87% full. It comes with the first answer |
| `5h 42%` | You have used 42% of what your plan allows in 5 hours |
| `7d 5%` | The same for 7 days |

- Zoom the tile with `Ctrl+]` `z` to see also when a limit starts again, such as `resets 15:45`.
- The color warns you: `context` from 80% on, a limit from 75% on, and more strongly from 90% on.
- The limits are those of your whole plan. What you use in other programs counts too.
- Antigravity's tile and the tools' own CLIs can show less. Ask there with `/context` in Claude Code and `/status` in Codex.

## Use less

- **Start a new conversation for a new subject** with `Ctrl+]` `n`. Everything that was said goes along with each message, so a long conversation costs more.
- Ask one agent, not all. A message to all uses the limits of Claude Code and of Codex.
- Choose a smaller model for easy work with `Ctrl+]` `m`.
- Let an agent run tests with the starter skill ([chapter 6](6-skills-and-mcp-servers.md)), which shows it only what failed.
- Turn off MCP servers that a project does not need.

## When the conversation is full

Claude Code and Codex shorten the earlier part by themselves. The tile says so, and `context` goes down:

```
Claude Code shortened the earlier conversation to make room.
```

Details can get lost. So write important decisions into a file in the project, or tell the agent again.

## When a limit is used up

The tile or a notification says that a limit is used up, mostly with the time at which it starts again. You can:

- wait until then. The conversation and the copy stay as they are, also when you quit and come back with `borderline resume`,
- or go on with another agent: hand over the work with `Ctrl+]` `h` ([chapter 4](4-undo-and-handing-over.md#hand-work-over-to-another-agent)).

If the tool only says that the service is busy, it tries again by itself. You don't have to do anything.

## Plan or API key

You can pay for the tools with a plan, or by use with an API key.

- When Border-line finds a key such as `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` in your shell, it does not pass it on. The tile names what was left out.
- If you want to pay by use, set `use_api_keys = true` in the [settings](../settings.md) and start Border-line again.
- If Codex itself is signed in with an API key, its tile says that this is billed by use. To use your plan instead, sign out and in again with `borderline logout codex` and `borderline login codex`.

Look at the billing page of each provider now and then. Only that page says for certain what you pay.

**Messages:** [at the bottom of a tile](messages-window.md#at-the-bottom-of-a-tile-and-while-an-agent-works), [the agents and their tools](messages-agents.md)

**Next:** [when something goes wrong](8-when-something-goes-wrong.md)
