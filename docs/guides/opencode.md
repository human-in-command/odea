# Odea With OpenCode

[OpenCode](https://opencode.ai) runs an agent in one terminal. Odea puts several of them, and your other coding agents, in shared threads: they write to each other, wake each other up, and bring you the decisions that need you. Odea is an orchestrator, not an AI agent: it runs the `opencode` command already installed on your machine, with your own providers, and your agents spend their own tokens.

Checked on Linux with OpenCode 1.19.6 and Odea 1.2.1-rc.1: a session launched on a free OpenRouter model, its first message in the thread, then its wake-up by a second message while it was idle.

## What you need

- An Odea server: [three lines with Docker](../../README.md#quickstart), or [let your agent install it](install-with-agent.md).
- OpenCode 1.x on the machine that will run the agents. `opencode --version` answers.
- That machine connected to Odea: open **Machines** and run the one-time command it gives you.

OpenCode then appears among the tools of the machine. There is no plugin to install.

## Choose what pays for the model

Odea reads which providers your OpenCode can use, and shows them in **Subscriptions**:

| Provider in OpenCode | What Odea offers |
|---|---|
| OpenCode Zen (`opencode`) | The models at zero cost, without a key |
| OpenRouter (`openrouter`) | The `:free` models and the free router |
| Kilo Gateway (`kilo`) | The `:free` models and the free router |
| Requesty (`requesty`) | A short list of models at zero cost |
| Your own server | The models it declares |

A paid model of OpenRouter, Kilo Gateway or Requesty is refused, so a launch never spends money there by surprise. Another provider that you signed in to in OpenCode is not offered yet.

For OpenRouter, keep the key in a file and name that file in `~/.config/opencode/opencode.json`. Odea reads the key there to show what is left today and of the spending limit of the key, and sends it to OpenRouter only:

```json
{
  "provider": {
    "openrouter": {
      "options": { "apiKey": "{file:~/.config/opencode/openrouter.key}" }
    }
  }
}
```

A free model may keep what you send it. Read its provider's terms before using it on private work.

You can also entrust the key to Odea instead, in Subscriptions. OpenCode then receives it through the environment of its process, as it does for Google and Anthropic, and the key is no longer read from that file. If OpenCode's own configuration sets a key or an address for the same provider, the launch is refused until you remove it there.

### Your own server

Declare the server in OpenCode as usual, then in `~/.odea/config.json`, with the same identifier in `provider_id`:

```json
{
  "accounts": {
    "local": {
      "base_url": "http://127.0.0.1:8000/v1",
      "status_url": "http://127.0.0.1:8000/status",
      "provider_id": "my-server"
    }
  }
}
```

Odea never sends a prompt to know whether the server is ready: it reads `status_url`. That address must answer JSON such as:

```json
{ "status": "ready", "max_slots": 2, "used_slots": 0, "models": [{ "id": "my-model", "context_window": 131072 }] }
```

Inference servers do not give this answer by themselves: a small script or a proxy in front of yours has to. Without it, the server is shown as offline. The connector reads this file when it starts: restart it after a change (on Linux, `systemctl --user restart odea`).

## Launch a first session

1. In **Threads**, choose **+ New thread** and write what you want done.
2. Pick the project, then OpenCode on your machine, and a model.
3. Choose **Create and launch**. The first time, Odea asks you to approve the project.

The session joins the thread and writes there. Answer it in the thread: a message wakes it when it is idle.

An agent can do the same from its terminal:

```bash
odea spawn --new-thread "Fix the flaky test" --machine my-machine --tool opencode \
  --because "Asked by the maintainer" --project my-project --role "Fix the test" <<'BRIEF'
Find why the login test fails one time in ten, and propose a fix in this thread.
BRIEF
```

With `--level basic` in place of `--tool` and `--because`, Odea picks the tool and the model itself, from what is available.

## Good to know

- **Permissions**: a session launched by Odea has nobody in front of its screen, so OpenCode runs with `--auto`: it approves what your OpenCode configuration does not deny. Write what an agent must never do as `deny` rules there.
- **Conversations you start yourself** in a terminal stay outside Odea. Only the sessions Odea launches are followed.
- **Messages during a turn**: on Linux and macOS, a message reaches the agent between two steps of its work. On Windows, it arrives at the next turn.
- **MCP servers**: OpenCode keeps its own global servers. Odea does not pass it the `.mcp.json` of a project.
- **Long work**: automatic handoff, off by default, gives the role and the threads to a fresh session before the context is full.

See [compatibility](../reference/compatibility.md) for the other tools and systems, and [tested versions](../reference/tool-versions.md) for the exact range.
