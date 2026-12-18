# Digital humans

A `.character` preset is a reusable digital human. Package [character](../character) reads it, assembles it with the [characters](https://github.com/TrogonEngine/characters) module and journals edits like scenes and screens. It reads part sources and never writes them.

| Field | Holds |
| --- | --- |
| `rig` | Rig ID, the shared bind pose and the slots. A slot's `attach` is its attachment choice: the joint its parts must be skinned to or nested under. An optional slot can stay empty, such as `glasses` |
| `joint_offsets` | Optional corrections to the base pose, keyed by skin joint name. Translation uses parent-space glTF units. Yaw, pitch and roll use radians. |
| `library` | The project folder whose glTF/GLB files Studio offers for a swap |
| `parts` | Stable part IDs `source#node`, one per filled slot, in rig slot order. The source is a project-relative self-contained glTF or GLB. Each mesh node's `slot` extra names its slot. Morph names come from the mesh's `targetNames`, and rights from the file's `asset.copyright` |
| `weights` | Preset morph values from 0 to 1 |
| `lines` | Dialogue lines: text, an audio reference, the authored frame rate, length, a characters `Script` (speech visemes, expression tracks, blinks, gaze) and body joint tracks |

`character.Assemble` imports each source with `characters.ImportGLTF` against the preset's rig, then calls `characters.Assemble`. Every line must also compile with `Character.Perform`, and its body tracks must name skeleton joints. An edit that fails any of these records nothing. The error is the module's diagnostic, such as `bind pose … is incompatible with rig` or `missing required attachment to joint "head"`.

## In Studio

Run `go run ./cmd/editor -project character/testdata -scene level.scene -character mesh.character`, then press C.

- Tab or Up/Down selects a slot. `[` and `]` try the previous or next library part for it, and clicking a part in the list tries that one. Del empties an optional slot. Each swap is one undo step. A morph weight that only the old part had is dropped in the same step and named in the status line. A refused part leaves the preset unchanged and shows the diagnostic. The next press moves past it.
- M selects a morph and −/+ (or the inspector's buttons) changes its value by 0.05, one undo step each.
- L selects a dialogue line and Play (F5 by default) auditions it. The audition runs like Play: a `project.Preview` steps it once per tick under recover. A failure ends it, and Ctrl commands wait for Stop. It holds its own copy of the preset and the assembled character. Space pauses, Left/Right step one authored frame and Home restarts. The panel shows the audio cursor, frame, active viseme, eye and head angles and the body joints. The [mesh preview](character-preview.md) applies morphs and joint tracks. Unsupported models use a schematic figure.
- Ctrl+S saves the preset and edits in other open views. [Autosave](getting-started.md#settings) includes the preset even after you leave the character view. If the preset changed on disk, Studio stops the save and preserves both versions. Ctrl+Z/Y undo and redo its edits.

## Edit the rig

Press **R** in the character view. Select a slot with **Up/Down** and a joint with **Left/Right**. Click a marker on a skinned model to pick its joint. The orange marker shows the selected joint. Use the skeleton list when markers overlap.

- The **Optional** switch allows an empty slot. A required slot needs a part. **Earlier** and **Later** move the slot and reorder the worn parts together.
- **Use** requires parts to be attached to the selected joint by skinning or by the glTF hierarchy. **Require skin only** clears the joint constraint and requires a skinned part. Studio checks the current source files and rejects incompatible choices.
- **Library slots** lists unused slot names from mesh nodes in the part folder. **Add slot** creates an empty optional slot. For a rigid piece choose its attachment before fitting it. To remove a worn slot, make it optional, press **Esc**, empty it with **Delete**, then reopen **R** and choose **Remove empty slot**.
- Under **Base pose**, change yaw, pitch or roll in 5° steps and parent-space X, Y or Z in 0.01 unit steps. **Reset joint** removes one correction. These changes apply to all lines. The schematic fallback cannot display them.
- **F5** plays a copy. Stop to resume editing. Each accepted change is one undo step. **Ctrl+S** saves the preset and **Esc** closes the rig controls.

Studio leaves the source skeleton, skin weights and inverse bind matrices intact. The original pose still sets the camera framing. Apply offsets before imported motion, body key rotations and gaze. A custom player can call `Audition.JointTransform` with each joint's local bind matrix and compose the resulting transforms along the source hierarchy.

## Import motion

Select a line with **L** and open **Choose clip** with **I**. Use **Up/Down** or click a clip. Press **F5** to preview it on a copy. Pause and step frames as in a normal audition. Press **F5** again to return to the list, then **Enter** to apply or **Esc** to cancel. **Remove** detaches the motion. Applying or removing a clip takes one undo step. Save with **Ctrl+S**.

Studio scans the selected parts and files directly inside the project's `animations/` directory. The sample includes **Look around**, **Little hop** and **Double take**. The source must be a self-contained glTF 2.0 or GLB file up to 64 MiB. If a file changes while the list is open, reopen the list before importing.

- Target uniquely named nodes matching joints on the character. Use translation, rotation or scale with float accessors and LINEAR or STEP interpolation. Bake cubic curves before exporting. Morph weight channels are unsupported.
- The importer stores motion relative to each source node's rest transform. The preview applies it to the corrected base pose, then adds authored body keys and gaze. Use compatible local axes and units.
- Each clip can contain up to 768 channels and 65,536 keys over ten minutes. The line keeps its original length. Playback stops at the end of the line and holds the last pose if the clip ends earlier.
- The preset stores the imported keys. Playback and undo work after the standalone animation file moves. The part files still need to be present.

## Edit body keys

Select a line with **L** and press **K** or choose **Edit body keys**. The left panel lists the skeleton joints. The middle panel shows the line cursor and the selected joint's rotation. The right panel lists its authored keys.

1. Choose a joint with **Up/Down** or click its name. Drag the time bar to preview the pose. Green markers snap to the exact time of a key, including keys between frames. Elsewhere the cursor snaps to the nearest frame.
2. Use **Left/Right** to step by frame, **Home/End** to reach the line boundaries, and **Page Up/Page Down** to visit adjacent keys. The frame number is rounded for display. Clicking a key in the list uses its stored time.
3. Click **Add key** or press **Enter** to keep the interpolated rotation. The yaw, pitch and roll controls change the local rotation by five degrees per click and insert a key if needed. The character preview also shows any imported motion, gaze and expression. These remain separate from the angles you edit.
4. **Move earlier** and **Move later** shift the selected key to the adjacent frame without overwriting a key already there. **Delete** removes the key. Removing the last key clears that joint's track.
5. Press **F5** to play the line from the beginning. Stop with **F5** to return to the edited time. **Esc** or **K** leaves the editor. Edits apply immediately. Use **Ctrl+Z/Y** to undo or redo and **Ctrl+S** to save.

Shortening a line retains its later keys outside the playback interval. Extend the line to edit those keys again. Body rotations are stored in radians with nanosecond timestamps. The editor interpolates each angle linearly and holds the first and last values outside the key range.

For a clip with translation or scale, press **I** in the body timeline to cycle [imported motion tracks](clip-edit.md). Try **Little hop** to edit the hips.

## Edit face keys

Press **L** to select a dialogue line, then **F** or **Face keys**. The timeline shares its navigation and editing controls with [body keys](#edit-body-keys). Select a track with **Up/Down**. Drag the time bar or press **Page Up/Page Down** to visit keys. **Enter** adds a key, **Delete** removes one and **Move earlier/later** retimes the selected key by frame. **F5** plays the performance on a copy. **Esc** closes the timeline. Edits apply immediately and support **Ctrl+Z/Y** and **Ctrl+S**.

| Track | What to edit |
| --- | --- |
| Speech | Select a mouth shape under **Viseme** and adjust **Weight**. A cue holds until the next one. Choose **Rest** to release the mouth. **Blend** changes the crossfade duration for the whole line in 10 ms steps. Adjacent cues must be at least that far apart. |
| Gaze | Aim relative to the head in 0.1-unit steps. Positive X points toward the character's left, Y up and Z forward. The eyes turn first and the head follows. The target must differ from the head pivot. |
| Blinks | Select the eyelid morph and press **Enter** at each blink start. **Close** and **Open** set durations for every blink in this line. Overlapping blinks are rejected. |
| Expressions | Pick a morph such as **Brow up** or **Smile** and adjust its weight in 0.05 steps. The editor starts from the interpolated expression. The final face can look different while speech or blinking controls the same morph. |

Changing a viseme, its weight, a gaze target or an expression inserts a key at the cursor if one is missing. Changing the blink morph, blink durations or speech blend changes a shared setting without adding a key. A new blink track starts with a 60 ms close and a 100 ms open. For a new gaze track without limits the editor uses 0.5 and 0.35 radians for the eyes and 1 and 0.5 radians for the head, in yaw and pitch order.

## Author dialogue

**Enter** edits the selected line. **Ctrl+N** creates one. Set the line ID, caption, optional project-relative Ogg Vorbis path, duration (for example `1.5s`) and frame rate. **Tab** and **Up/Down** change fields. **Ctrl+A** selects a field's contents. **Enter** applies the draft as one undo step. **Esc** discards it. **Ctrl+S** saves the preset after applying. Editing a line preserves its speech, face and joint keys. New lines start with empty tracks.

The bundled greeting is a synthetic reading of the sample text generated with eSpeak NG. Change the audio file when replacing spoken words. Editing the caption does not generate audio or viseme cues.

On native Windows, Linux and macOS builds Studio uses the mixer device for playback. The line clock drives animation, pause, seek and restart. Buffered output may lag the pose. A missing clip, unsupported device or device loss leaves the visual audition running. Stop and restart to retry. A line with no clip plays silently.

Studio decodes the clip on opening an audition, up to the line duration. Limits are 16 MiB of input and 2,880,000 decoded frames, with one or two channels at 8–96 kHz. The audio callback reads prepared stereo samples. Files stay inside the project root.

## Tests

- `character/testdata` holds the glTF fixtures and the preset. `TestFixtures` keeps them equal to their builders (`-update` rewrites them). There are two hair parts, glasses nested under the head, two clothing parts, a hair part on a skeleton whose head is 15 cm higher, and one skinned only to the hips.
- `character/character_test.go` assembles the fixture and swaps hair A for B. That swap is one journal record, and its undo restores the exact snapshot and file bytes. The other two hair parts and a misplaced part are refused with the module's diagnostics, and the preset and its journal stay unchanged. The test saves, then reopens in a fresh app and gets the same digest, part IDs, morph names and weights. It hashes every source file before and after. It plays both lines twice with identical samples per tick, and checks pause, resume and seeks to off-grid times against direct samples at the cursor. Each viseme shows within one authored frame of its cue. The preset, the journal and every file stay byte-identical.
- [`studio/character_test.go`](../studio/character_test.go) does the same through Studio's keys and clicks. It adds glasses, a refused empty head slot, morph buttons, the refusal of Ctrl commands during an audition, frame stepping, a failing copy that ends the audition, and checks the session file. The reopened Studio replays the same per-tick audition.
- `go test ./character ./studio -run TestRig` covers slot constraints, base-pose transforms, save and reopen, undo, source isolation, mesh updates and accessible actions.
- `character/clip_test.go` and `studio/clip_test.go` check glTF and GLB playback, refusal of invalid clips, isolated previews, edits, save and reopen. Run `go test ./character ./studio -run Clip`.
- `character/key_test.go` and `studio/pose_test.go` cover insertion, replacement, moving, undo, save, off-grid times, accessible actions, and matching mesh previews and auditions. Run `go test ./character ./studio -run "Test(JointKeys|Pose)"`.
- `studio/face_test.go` checks speech, gaze, blinks, overlapping cues, independent expression weights and matching playback. Run `go test ./studio -run "Test(Face|LightPanel|MeshLighting)"` to include the lighting checks.

## Preview limitations

- The editor uses CPU shading and a fixed camera. See the [preview limits](character-preview.md#limits).
- The rig editor preserves joint names and parent relationships. Edit the source model to add bones, reparent joints or repaint skin weights.
