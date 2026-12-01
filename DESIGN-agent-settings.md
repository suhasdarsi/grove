# Agent settings: name, description, avatar, reasoning level

Every agent, including the built-in `@agent`, gets one settings form with a
name, description, avatar, model and reasoning level.

## Form

The form is laid out in this order: Identity, then Model, then Access.

- **Identity**
  - Avatar: a 30 px preview, an "Avatar emoji" field, "Choose image…", and "Remove avatar" (one action, shown only when an avatar is set).
  - Display name.
  - Mention handle. The built-in agent shows `@agent` as fixed text, with the reason underneath.
  - Description. This is the existing Role field, relabelled; the stored field is unchanged.
  - Instructions, or a link to the agent note.
- **Model**
  - Engine track (named agents only; the built-in agent always runs on Codex).
  - Provider status, the model list or a typed model ID, and the **Reasoning** track (`settingsSegment`).
  - The Reasoning track shows Default plus only the levels the model reports. Default's caption names the model's own default ("Default sends no level; Codex sample default uses Medium.").
  - A saved level the model no longer reports is marked "not reported for this model", with "Use default" next to it.
  - A model with no levels says so. A typed model ID shows no levels, because Grove cannot know them.
  - Changing the model clears a level the new model does not support. Changing the engine clears both the model and the level.
- **Access** (named agents only): note access, memory and apps. These are unchanged.

Buttons follow DESIGN.md 0.14:

- "Save agent" is the only solid button.
- "New agent", "Choose image…", "Remove avatar", "Archive", "Cancel" and "Connection settings" are outlined.

Every control is a labelled, focusable element. The emoji field is labelled "Avatar emoji". The avatar mark is an image labelled "Avatar".

## Where the avatar shows

The avatar is a small round mark before the @handle in each of these places:

- the Agents list (18 px)
- the agent note title (20 px)
- reply rows (14 px)
- the reply caption under agent actions (14 px)

With no avatar, nothing is drawn, so the layout is exactly what it was before. A missing image file keeps its place as an empty ring.

## What is saved where

| What | Where | Field |
|---|---|---|
| Named agent avatar and reasoning level | `actions.json` in Grove's app-support folder, in `daily/<graph sha>/` | `Agents[id].Avatar`, `Agents[id].Effort` (both omitempty) |
| Built-in agent's name, description, avatar, model and level | same file | `DefaultAgent {Name, Role, Avatar, Model, Effort}` (omitempty; removed when it matches the defaults again) |
| Picked avatar image | the graph: `assets/grove-images/<sha256>.png\|jpg` | `Avatar = "image:<file name>"` |
| Reasoning level for a run | run record | `agentRun.Effort` (omitempty) |

- **Avatar storage.** An emoji is stored as the text itself. An image is copied into the graph when it is picked (content-addressed, so the same image is stored once), so it travels with the graph and no temp path is ever stored.
- **Compatibility.** All new fields are additive. A 0.10.2 `actions.json` loads unchanged, and saving it again without edits writes no new keys (tested). Older Grove builds decode with plain `json.Unmarshal`, so they ignore the new fields.

## Reasoning level on runs

- **Codex.** `model/list` gives `supportedReasoningEfforts` and `defaultReasoningEffort`. Named agents send `effort` on `turn/start` from the snapshot taken when the run is submitted. The built-in agent sends it from its saved settings when the run starts.
- **Claude.** `/v1/models` gives `capabilities.effort`. The request carries `output_config: {effort}`.
- **Default** sends no field at all.
- **Rejections.** If the provider rejects the level, the run shows a fixed error: "Codex/Claude rejected the reasoning level. Choose another in Agent settings." Upstream text is still never shown.

## ContextVersion

`ContextVersion` is the sha256 of the context text, which includes the description (Role). Avatar, name, model and reasoning level are not part of it.

- Editing a named agent's description starts one fresh provider thread, as it already did.
- The built-in agent's context now reads its edited description, so editing that description also starts one fresh thread. Before this change, its description could not be edited.

## Choices that differ from the brief

- **Built-in agent's handle and engine are fixed** (`@agent`, Codex). Older notes keep resolving, and the task hand-off path stays Codex-only.
- **No Access section for the built-in agent.** Adding one would change its behaviour.
- **The built-in agent gains a model choice**, because its reasoning levels depend on the model.
- **Images are copied when picked, not when saved.** If the form is cancelled after choosing an image, the copied file stays in `assets/grove-images` as an unreferenced file.
