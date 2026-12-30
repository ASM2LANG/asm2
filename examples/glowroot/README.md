# Glowroot

![Glowroot starting meadow](preview.png)

Explore a procedurally generated 160 × 72 tile world. Hang three lanterns
at least 10 tiles below the meadow to awaken the caves. You can keep
digging and building after you reach the goal.

From the asm2 repository root, run `go run . run examples/glowroot`.
On macOS you can also double-click **Play Glowroot.command**. The game
requires Go and raylib's native desktop dependencies. Each launch creates
a fresh world. Press **F9** to resume your last manual save.

| Input | Action |
| --- | --- |
| A / D or arrow keys | Walk left or right |
| Space | Jump |
| Hold left mouse | Mine blocks or chop a tree near its base |
| 1–5 | Select soil, shale, timber, sparkstone or lantern |
| Right mouse | Place the selected item within six tiles |
| C | Craft and select a lantern using one timber and one sparkstone |
| Hold F | Swing the pick to repel and defeat cave wisps |
| R | Recall to the meadow with your supplies |
| F5 | Save the world and inventory |
| F9 | Load the last save and discard unsaved changes |
| H | Pause and show help |
| Esc | Quit |

**First expedition.** Chop one tree for three timber. The turquoise stones
under the starting meadow are sparkstone. Dig down to the grotto, craft
your lanterns and place them in empty spaces against the cave wall. A
lantern closer to the surface still gives light. Mine it to pick it up again.
If a wisp knocks you out, you return to the meadow with your inventory.

## Saving and loading

Press **F5** during play or while paused to replace the single save slot.
Wait for the confirmation before quitting. **Esc** and closing the window
leave the last save untouched. On keyboards with media keys, hold **Fn**
with F5 or F9.

The launcher and `go run . run examples/glowroot` use
`examples/glowroot/glowroot.aon`. A standalone binary uses its working
directory. Copy the file elsewhere to keep a second world. You can check
the file's syntax with `go run . check examples/glowroot/glowroot.aon`.

Loading restores terrain, mined and placed blocks, texture details,
inventory, selected slot, health, position and movement. Lantern progress
is counted from the restored tiles. Awakening the caves stays permanent
even after you remove a lantern. Active wisps, swings and partial mining
reset, and the player gets a short grace period.

The game checks the save version, dimensions, tile values, inventory and
spawn positions before resuming. A missing or invalid save leaves your
current game intact. Saving writes a temporary file beside the old save
and renames it after the write succeeds.

## Source

The [entry point](main.asm2) runs the game loop. [World generation](world.asm2)
fills a fixed array inside an asm2 construction. [Movement and building](play.asm2)
use closures to share the world and inventory. [Wisps](wisps.asm2) handle
combat. [Scenery](scenery.asm2), [terrain](terrain.asm2), [actors](actors.asm2)
and the [HUD](hud.asm2) use raylib primitives and [pixel macros](palette.asm2).
All art is drawn by the program. [Persistence](save.asm2) uses AON and
`defmacro` to generate inventory reads and writes from the same key list.
The game loop uses a countdown macro for effects and status messages.

Run `go run . run examples/glowroot/checks/simulation.asm2` to test movement,
collisions, mining, placement, crafting, the objective, combat and recall
without opening a window. The same check exercises save and load in a
temporary directory, including damaged saves and failed writes.
