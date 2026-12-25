# Tower Cab (alpha 2A.1)

**Simulation only. Not for real-world ATC, flight planning or certification.** Not affiliated with the FAA, VATSIM, VATUSA or the makers of CRC.

![Tower Cab at Richmond](docs/pictures/tower-cab.jpg)

A 2D workspace for ground and tower, beside the surface map. Its functions follow the public description of CRC's Tower Cab; code, drawing, symbols and layout are our own. The reference picture is not in the program or this package. Alpha 2B was not begun, nothing is 3D, and the simulation, careers, saves and API verbs were not changed.

## Use

MAP and CAB in the bar, or C. The program comes back to the one used last. **Zoom** wheel or + and −; **turn** Shift and wheel, or Shift and arrows; **move** drag with either button, or arrows; **0** whole field; **D** settings; **S** strips. **View** opens radar, runways, weather, transcript and surface map; those have a button for their own window, and so does the whole cab.

**Data blocks:** drag to move; click an aircraft to select it, again to hide its block; 1 to 9 sets the side as on a numeric keypad, / and 0 to 5 the length of the leader line, for the selected aircraft or for all.

## What was asked for

| Requirement | State |
|---|---|
| Overhead imagery, rights, offline | Done. USDA NAIP photographs from the USGS, public domain. 1,034 tiles at 6 scales inside the program. 0.76 m a pixel around the airports, so painted hold lines can be made out; 1.5 m and coarser beyond. The test fails if the page asks any other address for anything. Aircraft that stood there on the day of the photograph can be seen in it, unless the diagram is on "Full" |
| Accurate layout, optional diagram | **Richmond: done.** Runways from FAA data, pavement and taxiways from the FAA diagram; they lie on the photograph. Full, markings only or off, taxiway names optional. **Norfolk: runway only.** Its taxiways and stands have been made up since alpha 1 and do not match the photograph; the settings window says so |
| Aircraft by type, true heading | Done. Real span and length for 388 types, plus helicopters by hand; wings, engines and tail by kind. True to scale when near, never smaller than can be recognized when far. Outlines are drawn from numbers, so they are likenesses and not portraits |
| Data blocks | Done. Moved by hand, side, leader, size, color, content, on and off singly or all. Parked aircraft have none until they ask for something. Places set for single aircraft last until the page is loaded again |
| Weather | Done. A ring of cloud at the reported visibility, 10 miles on a clear day; aircraft beyond it or above the ceiling are not shown. The status line is green, blue, red or pink by flight category |
| Zoom, pan, turn | Done, with easing, and kept for each position |
| Minimal interface | Done. One bar and one status line; the coordination list appears only when something waits |
| Radar, strips, windows | Done. Closed at first. Notes and order of strips are the same as at the map |
| FAA and VATSIM-inspired | Done. The same test passes in both |
| Surface map kept | Done. Still the first display |

## Tests

Linux, Chromium, **no graphics card**.

| Check | Result |
|---|---|
| New `cab` test in both modes: photograph, camera, outlines, headings, blocks, visibility, ceiling, settings, windows, contrast, nothing cut off | passed |
| Landing clearance spoken from the cab by a synthetic voice, read back and followed | passed |
| Pushback and taxi spoken at the surface map | passed |
| Windows, pages, looks, frames; Go tests of the interface | passed |

120 aircraft on radar and 60 on the ground, p95:

| | 1280 wide | 2560 wide |
|---|---|---|
| Tower Cab, drawing | 0.7 ms | 0.5 ms |
| Tower map, drawing | 1.1 ms | 0.8 ms |
| Ground map, drawing | 1.4 ms | 1.2 ms |
| Approach radar, drawing | 3.9 ms | 2.1 ms |
| All four, frame to frame | 17 ms | 17 ms |

While zooming and turning without pause, with some 25 aircraft: frames p50 / p95 of 17 / 20 ms at 1280, 22 / 27 ms at 1920 and 30 / 45 ms at 2560. The large sizes are **below 60 frames a second** here because the processor does the work of the graphics card. Not measured with one.

**Not run**, at the owner's wish or for lack of the equipment: the 33-minute acceptance matrix, the days-long stress run, the package under Wine or on Windows, a real microphone, a graphics card. Delivery, approach and center were not spoken again; their code was not changed.

## Pictures

`pictures/`, 3200x2000. Traffic is the simulation's own. In 07 and 08 the weather was set by hand to show its effect, so the wind in the status line is still that of the day.

| | |
|---|---|
| 01, 02 | whole field; closer, with terminal |
| 03 | settings |
| 04 | markings only over the photograph, taxiway names |
| 05 | turned, with strips, runways and radar |
| 06 | VATSIM-inspired mode |
| 07, 08 | 3/4 mile and 300 feet; 5 miles |
| 09 | Norfolk, with the mismatch described above |
| 10 | the surface map, for comparison |
| 11 | gates at Richmond and Norfolk, close, markings only |

## Next, if wanted

A true taxiway layout for Norfolk is a task of its own.
