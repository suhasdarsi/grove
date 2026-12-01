# Agents in Grove

Create or open a named agent from **Agents**. Its typed note contains editable Instructions, Memory, and Skills, plus a live list of its threads. **Agent settings** holds the role, provider, model, assigned apps, and permissions. The built-in `@agent` has its own note and can still handle tasks directly. Today’s automatic review and planning use their existing context. Existing profiles create their agent note on first use. Grove keeps the stable profile ID and existing threads. A handle change keeps the old handle as an alias.

### From a note

Type the request in a child block, then press Enter. A pasted or previously saved mention stays inert.

- `@editor Draft a short announcement` starts a thread.
- **Continue thread** inserts `@editor + ` so you can type the follow-up.
- `@editor /edit Tighten this headline` proposes a replacement for the source block. Review the before and after text, then Apply or Dismiss. Undo restores the original.
- `@editor /app wiki Summarize the checklist` reads the operation saved in **Settings → Apps**. Enable agent reads and assign the app first. A turn can select one app read and receives its bounded text. App writes are unavailable.

### Memory and skills

- `@editor remember that release summaries use bullets` saves the fact in that agent’s Memory. You can open its note, edit entries directly, or undo the change.
- `@editor correct release summaries use bullets -> release summaries use numbered lists` changes an exact matching entry in place.
- `@editor forget release summaries use numbered lists` removes an exact matching leaf entry. Multiple matches require you to choose which one to remove in the agent note.
- `@editor /feedback The previous draft was too wordy` asks for a reusable memory suggestion. Saving or dismissing that suggestion is a separate action.

Each request reads the current Instructions and the first 100 Memory blocks or 12 KB, whichever comes first, in outline order. The Memory heading shows how many fit. Use `/skill Release summary: Draft the intro` to load a named skill's text. Skills supply guidance. The status records the instructions, memory, skill, and app used. Changing memory or instructions starts fresh provider context on the next turn in an existing Grove thread. Other agents and unrelated threads receive their own context. Forgetting changes future requests. Earlier provider transcripts follow their provider’s retention policy.

### Providers

Codex uses the local app-server with the ChatGPT sign-in in **Settings → Agent**. Grove can load the signed-in model list, use the provider default, or take a manually supplied model ID.

For Claude, create a workspace-scoped developer API key in Claude Console. Set it as `GROVE_ANTHROPIC_API_KEY` in the environment that launches Grove, then restart Grove. **Settings → Agent** verifies the key and loads the available models. Claude API usage is billed by Anthropic. This provider continues a thread by sending up to six recent exchanges from its current scope. App reads use Grove’s local Codex connection bridge.
