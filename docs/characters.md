# Digital humans

A `.character` preset is a reusable digital human. Package [character](../character) reads it, assembles it with the [characters](https://github.com/TrogonEngine/characters) module and journals edits like scenes and screens. It reads part sources and never writes them.

| Field | Holds |
| --- | --- |
| `rig` | Rig ID, the shared bind pose and the slots. A slot's `attach` is its attachment choice: the joint its parts must be skinned to or nested under. An optional slot can stay empty, such as `glasses` |
| `library` | The project folder whose glTF/GLB files Studio offers for a swap |
| `parts` | Stable part IDs `source#node`, one per filled slot, in rig slot order. The source is a project-relative self-contained glTF or GLB. Each mesh node's `slot` extra names its slot. Morph names come from the mesh's `targetNames`, and rights from the file's `asset.copyright` |
| `weights` | Preset morph values from 0 to 1 |
| `lines` | Dialogue lines: text, an audio reference, the authored frame rate, length, a characters `Script` (speech visemes, expression tracks, blinks, gaze) and body joint tracks |

`character.Assemble` imports each source with `characters.ImportGLTF` against the preset's rig, then calls `characters.Assemble`. Every line must also compile with `Character.Perform`, and its body tracks must name skeleton joints. An edit that fails any of these records nothing. The error is the module's diagnostic, such as `bind pose … is incompatible with rig` or `missing required attachment to joint "head"`.

## In Studio

Run `go run ./cmd/editor -project character/testdata -scene level.scene -character guide.character`, then press C.

- Tab or Up/Down selects a slot. `[` and `]` try the previous or next library part for it, and clicking a part in the list tries that one. Del empties an optional slot. Each swap is one undo step. A morph weight that only the old part had is dropped in the same step and named in the status line. A refused part leaves the preset unchanged and shows the diagnostic. The next press moves past it.
- M selects a morph and −/+ (or the inspector's buttons) changes its value by 0.05, one undo step each.
- L selects a dialogue line and Play (F5 by default) auditions it. The audition runs like Play: a `project.Preview` steps it once per tick under recover. A failure ends it, and Ctrl commands wait for Stop. It holds its own copy of the preset and the assembled character. Space pauses, Left/Right step one authored frame and Home restarts. The panel shows the audio cursor, frame, active viseme, eye and head angles and the body joints. The figure shows parts as coloured blocks, and its eyes, lids, brows, mouth and head follow the sample.
- Ctrl+S saves the preset and edits in other open views. [Autosave](getting-started.md#settings) includes the preset even after you leave the character view. If the preset changed on disk, Studio stops the save and preserves both versions. Ctrl+Z/Y undo and redo its edits.

There is no audio device. The line's clock stands for the audio cursor. Frames depend only on that cursor, so replay, pause and seek show the same pose weights for the same time.

## Tests

- `character/testdata` holds the glTF fixtures and the preset. `TestFixtures` keeps them equal to their builders (`-update` rewrites them). There are two hair parts, glasses nested under the head, two clothing parts, a hair part on a skeleton whose head is 15 cm higher, and one skinned only to the hips.
- `character/character_test.go` assembles the fixture and swaps hair A for B. That swap is one journal record, and its undo restores the exact snapshot and file bytes. The other two hair parts and a misplaced part are refused with the module's diagnostics, and the preset and its journal stay unchanged. The test saves, then reopens in a fresh app and gets the same digest, part IDs, morph names and weights. It hashes every source file before and after. It plays both lines twice with identical samples per tick, and checks pause, resume and seeks to off-grid times against direct samples at the cursor. Each viseme shows within one authored frame of its cue. The preset, the journal and every file stay byte-identical.
- [`studio/character_test.go`](../studio/character_test.go) does the same through Studio's keys and clicks. It adds glasses, a refused empty head slot, morph buttons, the refusal of Ctrl commands during an audition, frame stepping, a failing copy that ends the audition, and checks the session file. The reopened Studio replays the same per-tick audition.

## Not yet

- CHARACTERS-03 remains open: RTX shading of digital humans from close-up to crowd scale, with human review. It needs RTX hardware. Studio draws a schematic figure, not shaded meshes.
- No audio plays. Lines reference audio but auditions are silent.
- Body tracks are per-joint yaw, pitch and roll keys, not animation module clips or skinning.
- Studio has no text fields for authoring lines or adding slots. Edit those in the `.character` file.
