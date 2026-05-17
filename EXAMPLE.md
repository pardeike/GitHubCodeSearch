# Example: Find RimWorld Harmony Patches on TickManager.DoSingleTick

This is a repeatable research task for the GitHubCodeSearch MCP server:

> Use the MCP server to find which RimWorld mods do Harmony patches on the game
> method `DoSingleTick`, defined on `TickManager`.

Focused variant:

> Find patches on `TickManager.DoSingleTick` that are Harmony Prefixes and that
> return `bool`, because those Prefixes can potentially skip the original game
> method.

## Scope

- GitHub repository search is used only to discover candidate repositories.
- Final evidence comes from locally acquired repositories in the corpus.
- This example is not exhaustive for all RimWorld mods, Steam Workshop uploads,
  or closed-source packages. It is a GitHub-source research pass.
- `harmony_find_patches` is a pragmatic text analyzer. Treat it as a lead
  generator and audit final claims with `code_search` plus `evidence_get`.

## MCP Workflow

Start by checking the installed server and local corpus:

```json
{}
```

Tool: `corpus_status`

Shape a narrow discovery query without spending GitHub quota:

```json
{
  "query": "rimworld harmony",
  "terms": ["TickManager", "DoSingleTick"],
  "in": ["name", "description", "readme", "topics"],
  "languages": ["C#"],
  "forkMode": "include",
  "archived": false,
  "sort": "stars",
  "order": "desc",
  "limit": 30,
  "dryRun": true
}
```

This run produced:

```text
rimworld harmony TickManager DoSingleTick in:name,description,readme,topics language:C# fork:true archived:false
```

Then run the same request with `dryRun:false` and acquire the returned
candidate IDs:

```json
{
  "candidateIds": [
    "github:Dubwise56/Dubs-Performance-Analyzer",
    "github:simplyWiri/Dubs-Performance-Analyzer",
    "github:skyarkhangel/Dubs-Performance-Analyzer",
    "github:Cappuchinoo/Dubs-Performance-Analyzer",
    "github:Drunkender/Dubs-Performance-Analyzer",
    "github:UracosVereches/Dubs-Performance-Analyzer",
    "github:AmCh-Q/Dubs-Performance-Analyzer",
    "github:mrnamwen/Dubs-Performance-Analyzer"
  ],
  "maxRepos": 8
}
```

Tool: `corpus_acquire`

Also run a broader discovery query for likely RimWorld Harmony source repos:

```json
{
  "query": "rimworld harmony",
  "in": ["name", "description", "readme", "topics"],
  "languages": ["C#"],
  "forkMode": "exclude",
  "archived": false,
  "sort": "stars",
  "order": "desc",
  "limit": 30,
  "dryRun": true
}
```

This run produced:

```text
rimworld harmony in:name,description,readme,topics language:C# archived:false
```

Run it with `dryRun:false`, acquire relevant candidates, then search the local
corpus:

```json
{
  "query": "DoSingleTick",
  "mode": "literal",
  "limit": 120
}
```

Tool: `code_search`

Use the Harmony analyzer as an additional lead source:

```json
{
  "targetType": "Verse.TickManager",
  "targetMethod": "DoSingleTick",
  "patchKind": "Prefix",
  "skipOriginal": false,
  "limit": 120
}
```

Tool: `harmony_find_patches`

For the focused Prefix/boolean/skip-original variant, filter the analyzer to
Prefixes that may skip the original:

```json
{
  "targetType": "Verse.TickManager",
  "targetMethod": "DoSingleTick",
  "patchKind": "Prefix",
  "skipOriginal": true,
  "limit": 120
}
```

Tool: `harmony_find_patches`

Interpretation rule: a Harmony Prefix can skip the original only when it returns
`bool`; returning `false` skips and returning `true` allows the original. A
`void` Prefix cannot skip the original. A boolean Prefix still needs evidence
review, because it may always return `true`, always return `false`, return a
condition, or delegate the decision to another method.

For final claims, fetch context for selected search or analyzer hits:

```json
{
  "hitId": "hit:c08544345431385faf0518c4",
  "contextLines": 20
}
```

Tool: `evidence_get`

## Confirmed Results From This Run

The following repositories had direct local evidence of Harmony patching
`TickManager.DoSingleTick` in the acquired corpus.

Observed RimWorld mod names from acquired `About.xml` metadata:

- `[D] Time Control (Continued)` / `[D] Time Control`
- `RimWorld Multiplayer`
- `Multiplayer`
- `RimThreaded`
- `No Pause Challenge`
- `Zombieland`
- `Dubs Performance Analyzer`

| Repository | Commit | Evidence | Patch shape | Notes |
| --- | --- | --- | --- | --- |
| `AndersonHK/DTimeControl` | `1949d326d45a12044317e743d8916a84524480fc` | `Source/Time Control/Core Patches/Patch_DoSingleTick_Prefix.cs:6`, hit `hit:c08544345431385faf0518c4` | Attribute Prefix | `bool Prefix(TickManager __instance)` calls `TimeControlBase.TickManagerTick(__instance)` and returns `false`, so it always skips the original. |
| `YaBoiBoots/Minecraft-Servers` | `89d76ba45ea6ec92fa3b00db59dba92a39723f7c` | `Source/Patches/Patch_TickManager.cs:21`, hit `hit:43d5cfabe4ac2c6acf5eab74` | Manual Harmony patch, Prefix plus Postfix | Patches `AccessTools.Method(typeof(TickManager), nameof(TickManager.DoSingleTick))`; `DoSingleTick_Prefix()` returns `true`, `false`, or `ShouldAdvanceTick()`, so skip behavior is conditional. |
| `bnelz/Multiplayer` | `8a9216df977a5a9b2043b966eae8945cb4321b43` | `Source/Client/Comp/MapAsyncTime.cs:184`, hit `hit:a461eb70410bce9f1867d0ee` | Attribute Prefix | `DoSingleTickShortcut.Prefix()` returns `true` when not in the time-controls shortcut case, otherwise may run `TickPatch.Tick()` and returns `false`, so skip behavior is conditional. |
| `cseelhoff/RimThreaded` | `c4e491805bd247ec8e38522157f876ad4ef73417` | `Source/RW_Patches/TickManager_Patch.cs:13`, hit `hit:a6889a4bbdcc725d27b42100` | Custom wrapper Prefix | `RimThreadedHarmony.Prefix(original, patched, nameof(DoSingleTick))` targets `TickManager`; patched `DoSingleTick(TickManager __instance)` returns `false`, so it skips the original. |
| `pardeike/NoPauseChallenge` | `1de35f123041fd748544ed91d75191650683abd2` | `Source/Main.cs:204`, hit `hit:182f7a65b8f1b36db95b50ea` | Attribute Prefix | `Prefix() => Main.CutSceneMap == null`; skip behavior is conditional. |
| `pardeike/Zombieland` | `9ee89710eb0ad2eac1cab90d216634f3ed39dfa1` | `Source/Patches.cs:449`, hit `hit:5fb6bc8f961e0af33baf4587` | Attribute Postfix | Patches `Verse.TickManager.DoSingleTick` and runs `ZombieTicker.DoSingleTick()` after the original. This is a patch, but not a Prefix skip. |
| `Dubwise56/Dubs-Performance-Analyzer` | `eb73e76f2484f4a2a8b3299454f80691f4879a59` | `Source/Window_Analyzer.cs:89`, hit `hit:28e35a7009f131b553b14b4b` | Manual Harmony patch, Prefix plus Postfix | Patches `AccessTools.Method(typeof(TickManager), nameof(TickManager.DoSingleTick))` with `H_DoSingleTickUpdate.Prefix` and `.Postfix`. The Prefix returns `void`, so it does not skip the original. |

Additional acquired Dubs Performance Analyzer forks with the same direct patch
pattern:

- `AmCh-Q/Dubs-Performance-Analyzer`
- `Cappuchinoo/Dubs-Performance-Analyzer`
- `Drunkender/Dubs-Performance-Analyzer`
- `UracosVereches/Dubs-Performance-Analyzer`
- `mrnamwen/Dubs-Performance-Analyzer`
- `simplyWiri/Dubs-Performance-Analyzer`
- `skyarkhangel/Dubs-Performance-Analyzer`

## Prefixes That Can Skip The Original

For the focused variant, count only Prefix patches with `bool` return behavior
that may skip `TickManager.DoSingleTick`. From this run, the confirmed set is:

| Repository | Evidence | Skip behavior |
| --- | --- | --- |
| `AndersonHK/DTimeControl` | `Source/Time Control/Core Patches/Patch_DoSingleTick_Prefix.cs:6`, hit `hit:c08544345431385faf0518c4` | Always skips: `Prefix(...)` returns `false`. |
| `YaBoiBoots/Minecraft-Servers` | `Source/Patches/Patch_TickManager.cs:21`, hit `hit:43d5cfabe4ac2c6acf5eab74` | Conditional skip: `DoSingleTick_Prefix()` can return `true`, `false`, or `ShouldAdvanceTick()`. |
| `bnelz/Multiplayer` | `Source/Client/Comp/MapAsyncTime.cs:184`, hit `hit:a461eb70410bce9f1867d0ee` | Conditional skip: `DoSingleTickShortcut.Prefix()` returns `true` outside the shortcut case and `false` after handling the shortcut. |
| `cseelhoff/RimThreaded` | `Source/RW_Patches/TickManager_Patch.cs:13`, hit `hit:a6889a4bbdcc725d27b42100` | Always skips: the wrapper Prefix target `DoSingleTick(TickManager __instance)` returns `false`. |
| `pardeike/NoPauseChallenge` | `Source/Main.cs:204`, hit `hit:182f7a65b8f1b36db95b50ea` | Conditional skip: `Prefix() => Main.CutSceneMap == null`. |

Do not include these in the Prefix/boolean/skip-original subset:

- `pardeike/Zombieland`: patches `DoSingleTick`, but the matching patch is a
  Postfix.
- `Dubwise56/Dubs-Performance-Analyzer` and same-pattern forks: patch
  `DoSingleTick`, but `H_DoSingleTickUpdate.Prefix()` returns `void`, so it
  cannot skip the original.

## Non-Counts From This Run

These repositories had `DoSingleTick` text hits, but the acquired evidence did
not show a direct Harmony patch on `TickManager.DoSingleTick`:

- `rwmt/Multiplayer`: local hits were calls or helper wrappers, not a direct
  Harmony patch in this pass.
- `kbatbouta/RimWorld-RocketMan`: local hits were GUI method names such as
  `DoSingleTickIncrementsControls`.
- `pardeike/CameraPlus`: local hit was a `Notes.txt` mention.

## Analyzer Notes

This research pass exposed a duplicate-suppression bug in
`harmony_find_patches`: hits with identical path and line spans across forks
could be collapsed into one result. The fix is to include `repo.FullName` in
the analyzer dedupe key. A regression test now acquires the same fixture under
`fixture/mod` and `fixture/mod-fork` and expects both Harmony hits.

The analyzer can still produce broad-context false positives when an unrelated
Prefix is near a matching `DoSingleTick` patch. Keep using `evidence_get` for
final classification.

## Verification

Checks run during the implementation pass:

```bash
go test ./internal/mcp -run TestAcquireSearchEvidenceAndHarmonyFlow -v
go test ./...
go vet ./...
scripts/deploy-codex-mcp.sh
```

The deploy script completed successfully and printed `OK`.
