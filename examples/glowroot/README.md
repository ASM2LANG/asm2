# Glowroot

![Glowroot starting meadow](preview.png)

Explore a procedurally generated 160 × 72 tile world. Hang three lanterns
at least 10 tiles below the meadow to awaken the caves. You can keep
digging and building after you reach the goal.

From the asm2 repository root, run `go run . run examples/glowroot`.
On macOS you can also double-click **Play Glowroot.command**. The game
requires Go and raylib's native desktop dependencies. Choose one of three worlds
with the mouse or **Up / Down** and **Enter**. Select **Create** for a new
world or **Load** to continue an expedition.

![Glowroot world selection](menu.png)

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
| M | Save and return to world selection |
| Esc | Save the active world and quit |

**First expedition.** Chop one tree for three timber. The turquoise stones
under the starting meadow are sparkstone. Dig down to the grotto, craft
your lanterns and place them in empty spaces against the cave wall. A
lantern closer to the surface still gives light. Mine it to pick it up again.
If a wisp knocks you out, you return to the meadow with your inventory.

## Saving and loading

Each slot has its own AON file. The launcher and `go run . run examples/glowroot`
keep these in `examples/glowroot/`. A standalone binary uses its working
directory. Slot 1 automatically recognizes saves from the single-slot version.

| World | File |
| --- | --- |
| 01 | `glowroot.aon` |
| 02 | `glowroot-2.aon` |
| 03 | `glowroot-3.aon` |

Glowroot saves immediately after creation, every 60 seconds of active play,
when you return to the menu with **M**, and on normal exit. Pausing
suspends the timer. **F5** saves immediately and **F9** reloads the active
slot's latest save, including autosaves. Both work while paused. On media
keyboards, hold **Fn** with F5 or F9.

To start over, select an occupied slot and press **N**. Confirm with **Y**
to permanently replace that world or **N** to cancel. Copy its file
elsewhere first if you want a backup. Unreadable files stay occupied.
If saving fails when you press **M**, the game stays open so you can retry.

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

The [entry point](main.asm2) runs the game loop. The [menu](menu.asm2)
uses [slot management](slots.asm2) for previews, world selection and autosaves. [World generation](world.asm2)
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
temporary directory, including slot isolation, autosave timing, damaged
saves and failed writes.
