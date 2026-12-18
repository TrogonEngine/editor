# Preview a skinned character

Run Studio from the editor repository.

```sh
CGO_ENABLED=0 go run ./cmd/editor -project character/testdata -scene level.scene -character mesh.character
```

Press **C** to see Beacon, the sample robot. **M** chooses a morph and **−/+** changes its weight. Try **blink** or **smile**, then undo with **Ctrl+Z**. Press **F5** to audition the greeting, **Space** to pause, **Left/Right** to step one authored frame and **Home** to rewind. The mouth, brows, head and hips follow the same cursor. The bind pose sets the framing once, so the camera stays still as joints move.

Press **R** to [adjust the base pose and rig slots](characters.md#edit-the-rig). Select a joint on the model and adjust its position or rotation across all lines.

Press **I** to [import a motion clip](characters.md#import-motion). Try **Look around** with **F5** to see the head turn while Beacon speaks.

Press **K** to [edit joint rotations](characters.md#edit-body-keys) on the selected line. Use **Page Down** to jump to the next authored key.

Press **F** to [edit speech, gaze, blinks and expression keys](characters.md#edit-face-keys).

## Adjust preview lighting

With a mesh visible, press **H** to switch between morphs and lighting. Try **Side** to see which way the head turns, or **Front** to inspect a mouth shape. **Back** moves the key behind the model. **Default** restores the original upper-left light and 45% ambient fill.

**Yaw** moves the key around the character in 10° steps. **Pitch** moves it up or down in 5° steps. With both angles at zero the key faces the model from the camera. **Ambient** changes the fill by five percentage points per step. A fixed rim light helps show the silhouette.

Lighting works in the clip picker, during playback and while paused. Close the body or face timeline before pressing **H**. The settings last for this session and leave the preset, source assets and scene unchanged. Materials marked `KHR_materials_unlit` keep their base colors under every light.

## What the preview reads

Studio loads only the mesh nodes selected by the [character preset](characters.md). Each source must match the file digest recorded during assembly. A swap or undo replaces the cached assembly. Previewing never writes to the glTF.

- Use a self-contained glTF or GLB with triangle primitives. Supply positions and optional indices. A material can supply a base color factor and texture. Parts without a material use the part color.
- Use `JOINTS_0` and `WEIGHTS_0` for up to four influences per vertex. Studio applies named position morphs before skinning. Each joint uses its posed world transform and inverse bind matrix. A rigid attachment follows the transform chain above its mesh node.
- Body keys rotate named joints after base-pose and clip adjustments. Gaze offsets the `head` joint and the eye joints named `eye.L` and `eye.R` or `leftEye` and `rightEye`.

## Base color textures

Embed a PNG or JPEG as a base64 data URI or a buffer view. Set `pbrMetallicRoughness.baseColorTexture` and supply the matching `TEXCOORD_n` attribute on the primitive. The default set is `TEXCOORD_0`. UVs start at the upper left and can use floats or normalized unsigned bytes or shorts.

Studio multiplies the texture by the base color factor in linear color space. Each sampler axis can repeat, mirror or clamp to the edge. The preview uses nearest or bilinear filtering at the original image resolution, including for mipmap filters.

For cutouts such as eyelashes, use `alphaMode: "MASK"`. Pixels whose combined alpha falls below `alphaCutoff` (default 0.5) leave the geometry behind them visible.

For translucent surfaces such as tinted glasses, use `alphaMode: "BLEND"`. Studio multiplies the base color factor’s alpha by the texture’s alpha. Without a texture, only the factor sets opacity. Opaque surfaces and solid portions of masks block layers behind them. Studio sorts the remaining translucent layers at each pixel and composites them back to front in linear color space. Equal depths follow the original drawing order.

## Limits

The preview shades both sides of each triangle on the CPU with a depth buffer and a fixed front camera. It displays the resulting image in the Studio viewport. Texture transforms, additional material maps, game lighting and shadows are outside this preview.

The schematic view remains available automatically for unsupported or missing geometry, including the unweighted triangles in `guide.character`. Preview limits include 500,000 vertices, 500,000 triangles, 4 million position deltas and a 12 megapixel panel. Heavy overdraw also triggers the schematic fallback. Transparent surfaces can contribute up to 32 layers per pixel and 2,097,152 visible fragments per frame. Each translucent surface covering a pixel counts as one fragment unless opaque depth hides it or its alpha is zero.

Studio decodes each referenced image once per assembly. The maximum image dimensions are 4096 × 4096 and each image can contain up to 16 MiB of compressed data. The combined budget is 128 images, 16,777,216 decoded pixels and 32 MiB of compressed data. External images, malformed textures, missing UV sets and images over budget trigger the schematic fallback.

Run `go test ./studio -run 'Test(Mesh|DigitalHuman)'` to check the character fixtures, embedded glTF and GLB textures, wrapping, alpha masking, intersecting translucent surfaces, depth ordering, lighting controls, skin weights, morph and joint motion, image caching, undo and seeking.
