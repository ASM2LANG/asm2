# Glowroot

![Glowroot starting meadow](preview.png)

Explore a procedurally generated 160 × 72 tile world. Hang three lanterns
at least 10 tiles below the meadow to awaken the caves. You can keep
digging and building after you reach the goal.

From the asm2 repository root, run `go run . run examples/glowroot`.
On macOS you can also double-click **Play Glowroot.command**. The game
requires Go and raylib's native desktop dependencies. Each launch creates
a new world. Closing the window ends the session without saving.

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
| H | Pause and show help |
| Esc | Quit |

**First expedition.** Chop one tree for three timber. The turquoise stones
under the starting meadow are sparkstone. Dig down to the grotto, craft
your lanterns and place them in empty spaces against the cave wall. A
lantern closer to the surface still gives light. Mine it to pick it up again.
If a wisp knocks you out, you return to the meadow with your inventory.

## Source

The [entry point](main.asm2) runs the game loop. [World generation](world.asm2)
fills a fixed array inside an asm2 construction. [Movement and building](play.asm2)
use closures to share the world and inventory. [Wisps](wisps.asm2) handle
combat. [Scenery](scenery.asm2), [terrain](terrain.asm2), [actors](actors.asm2)
and the [HUD](hud.asm2) use raylib primitives and [pixel macros](palette.asm2).
All art is drawn by the program.

Run `go run . run examples/glowroot/checks/simulation.asm2` to test movement,
collisions, mining, placement, crafting, the objective, combat and recall
without opening a window.
