# Private alpha 2A.1

**Simulation only. Not for real-world ATC, flight planning or certification.** For the owner's own trial, not for publication.

## New in alpha 2A.1: the Tower Cab

- **A second display for ground and tower.** MAP and CAB in the bar, or C. The cab shows the airport from above on an aerial photograph, with aircraft in their own shape and size. The surface map is as it was.
- **It shows what can be seen.** A ring of cloud closes in with the reported visibility; aircraft beyond it or above the ceiling are not shown.
- Wheel zooms, Shift and wheel turns, drag moves. Drag a data block to put it elsewhere. D has the settings.
- Strips, radar, runways, weather and the surface map open from View, also on another monitor.
- The photographs are in the program; nothing is fetched. The package is about 65 MB larger.
- **Norfolk is the real one now.** Taxiways A, B, C, C1, C2, E, F, G, H and J, the aprons and the buildings follow the FAA diagram; aircraft park at the two concourses, on the cargo apron and at general aviation. The numbers of the stands are ours. A practice shift at Norfolk left unfinished before this may not go on well; start a new one.

## New in alpha 2A: the whole interface

- **Every position has a workspace of its own.** Delivery: full flight strips in four groups and the clearance to read beside them. Ground: a chart-like surface with a second map of the terminal ramp. Tower: a board of the runways and a radar beside the map. Approach and center: two radars that no longer look alike.
- **One narrow bar, and nothing over the traffic.** Handoffs, calls and alerts are short lines at the edge. The transcript is closed until you press T.
- **Outside of a shift** it looks and works like a desktop program: light, dark or as your system, a list of pages on the left that folds away, back, a week calendar, a tree of qualifications, a reading view for lessons, messages with search, a news page, debriefings with a replay.
- **Settings** has radio and sound, speech, appearance, displays, keyboard. "View, Reset this workspace" at a position puts its windows back.
- Careers of alpha 1 open, but a shift left unfinished in it cannot be resumed. Windows and radar settings start anew once, because the old ones do not fit; notes and the order of strips stay.
- What the simulation does, the careers and the speech are unchanged.

## New in alpha 1.1

- **Parking at Richmond.** Every stand was placed again on the FAA's airport diagram: airliners stand nose-in at the concourse, freighters face their buildings. Gate numbers are still our own, because the FAA publishes none.
- **Taxi lines stay on the pavement.** They follow the middle of the real taxiways, bends included. Before, 57 of 139 ran partly over grass or a building.
- **The airport map** shows the real outline of the pavement and the buildings.
- **Who parks where.** In practice shifts, private aircraft and freighters no longer take airline gates while their own ramps have room.
- **Fixed:** a plane led past another one could leave it waiting for good; Taxiway C's hold line at runway 16/34 was too close to the runway.
- Careers of alpha 1 open.

## New in alpha 1

- **Faster, licensed speech recognition.** NVIDIA's Parakeet TDT 0.6B v2 (CC-BY-4.0), from its publisher's release, in place of a model without a stated license.
- **It asks instead of guessing.** Part of a transmission, a call cut off or a doubtful number leads to "say again", never to an instruction.
- **New screens** for delivery, ground, tower, approach and center, talk only: strips, airport, radar, telephone. The transcript folds away; windows stay where you put them, also on another monitor.
- **An office** for the time between shifts: home, schedule, career, training, messages, news, records, procedures.
- **Center** as sectors with their own boundaries, handoffs and point-outs, which can be split and combined during a shift.
- **Real traffic mix.** Which airlines fly to Richmond, from where and at what hour follows US public records of September 2025 to August 2026. The single flights are still made up.
- **The virtual network's procedures** for Richmond, Potomac and Washington Center and VATSIM's rating policy, read and paraphrased with their dates. In the virtual career a go-around now stops departures until approach releases them again.
- **Aircraft on the ramps keep clear of each other**, crews divert, and they mishear AI controllers too.

## To start

1. Unpack the package anywhere but under `Program Files`. Run `atc.exe selftest`, then `get-speech.bat` once (about 800 MB; run it again if it stops, it goes on where it was).
2. Start `atc.exe`. Windows may warn of an unknown publisher: the program is not signed. Allow the microphone, and hold Space to talk.

Saves of the last build open in this one. Get the speech again: the recognizer is a different one.

## Known limits

See [ALPHA2A_UI_REPORT.md](ALPHA2A_UI_REPORT.md) and section 5 of [ATC_ALPHA_RELEASE_REPORT.md](ATC_ALPHA_RELEASE_REPORT.md). The first: this has never run on a real Windows computer, and nobody has yet spoken to it with a real voice.
