# Edit a motion clip in Studio

Use [Body keys](characters.md#edit-body-keys) to adjust the translation or scale of a joint in an imported clip. Edits live in the character preset. The source glTF or GLB stays unchanged.

## Adjust the sample hop

From the editor checkout, run Studio with the sample character.

```sh
go run ./cmd/editor -project character/testdata -scene level.scene -character mesh.character
```

1. Press **C** to open Character and **I** to choose a clip. Select **Little hop** on the **greet** line and press **Enter** to apply it.
2. Press **K** for Body keys. Select **Hips · Translation** under **Imported motion**. Inside Body keys, **I** jumps to the next imported track, useful on a long list of joints.
3. Press **Page Down** twice to reach the key at 375 ms. Increase **Y** to lift the hips by 1 cm per click. The mesh updates immediately.
4. Press **I** for **Hips · Scale**. Increase **Y** to stretch the hips along their local Y axis. Each step changes the multiplier by 0.05. A value of 1 uses the original bind scale.
5. Press **F5** to audition the line on a copy. Stop with **F5** to return to the same track and time. Use **Ctrl+Z** or **Ctrl+Y** to undo or redo, **Ctrl+S** to save and **Esc** to leave Body keys.

## Work with keyframes

Click a key or use **Page Up** and **Page Down** to visit the original times, including keys between frames. **Left** and **Right** step by the line's frame rate. **Enter** inserts a key at the sampled value. Changing an axis adds a key when the cursor is between keys.

**Move earlier** and **Move later** shift a key to an adjacent frame. The destination must be empty. **Delete** leaves at least one key per imported channel. A key beyond the line's end is retained. Extend the dialogue to reach it.

Translation is an offset in the parent coordinate system, measured in metres. Scale multiplies the joint's bind scale per axis. **Linear** channels interpolate the values between keys. **Step** channels hold the previous value until the next key. Editing preserves that interpolation mode.

Only translation and scale channels already present in the clip appear in **Imported motion**. To adjust rotation, select the joint above this section. Those rotation keys are applied over the imported motion and leave its quaternion data intact.
