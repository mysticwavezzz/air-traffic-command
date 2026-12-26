# Private alpha 3.1

**Simulation only. Not for real-world ATC, flight planning or certification.** For the owner's own trial, not for publication. What was measured, what is missing and what is assumed: [ALPHA3_REPORT.md](ALPHA3_REPORT.md).

## New in alpha 3.1: the instructor really teaches

- **One step at a time.** Every task is cut into small steps, listed next to the position. The clock stands while something is explained, and nothing goes on before you press *Next* (or Enter). *Back* and *Repeat* are always there.
- **Shown first, then your turn.** The first time the instructor does it and says why. The next time you do it, with the same steps, and *Help me* or *Show me* if you get stuck.
- **How to amend a flight plan**, from beginning to end: see what is wrong, check the chart, click on the field, choose, write why, press *Amend*, check that it is in, and then **tell the pilot**: what to say, and how to check the readback.
- **What to say is in a box**, word for word, whenever it is time to talk. The same goes for ground, tower, departure, approach and center.
- **Teach me** in guided practice does this with whatever waits for you at that moment.
- **The instructor speaks more slowly.** *Voice: slow, calm, normal* changes that. *Waits for you* can be changed to *Goes on by itself*.
- **Fixed:** a crew that already had its clearance is told of a changed plan by other controllers too.

## New in alpha 3: the academy

- **Instructors.** *Academy* in the office has a next session, always. An instructor talks with you, opens the real charts of Raleigh-Durham, points at things on the chart, the map, the radar and the flight plan, and asks questions.
- **Hold I to ask them something.** It never goes out on the radio. The radio key, Esc or another question makes them stop.
- **Watch, then do.** In a demonstration the instructor works the position. *Take over* gives it to you at once. Then you practise with help, and then alone.
- **Go back.** A practice session can go back to an earlier moment. The first attempt is kept.
- **A flight plan editor at Delivery.** Correct departure procedures, routes, altitudes and equipment; send clearances by data link; make plans for VFR flights.
- **From observer to center**, in the steps of the virtual network, with written, oral and practical examinations. The examiner is somebody who did not teach you, and gives no help.
- **A debriefing with evidence.** Each remark has its time, aircraft and rule. What went wrong chooses your next session. You can ask about it.
- **Raleigh-Durham (KRDU)** can be worked, for the lessons.
- **The virtual network** has pilots who only write (`/r`), beginners, and once a month an event with more traffic.
- **A language model is optional**: see [docs/LANGUAGE_MODEL.md](docs/LANGUAGE_MODEL.md).
- **Fixed:** in calm wind, arrivals that were on their way when a shift began could land against the departures. A registration with two equal digits in a row, such as N3666, was not understood if the recognizer heard only one of them.

It awards no real rating, and it is not connected with VATSIM, VATUSA or the FAA. Your careers from before are kept; the professional career has not changed.

**Before you upgrade, finish or drop a shift in progress.** See *Upgrade, and going back* below.

## New in alpha 2C: the airport is alive when you arrive

- **You join a working airport.** Aircraft are taxiing, landing and waiting when a shift starts, and not everybody calls at once. With a relief briefing you hear what is going on first. For practice there is *Start with an empty airport*.
- **Crews remember.** "Stand by" or "you're number two" is enough: they wait, and later ask about that. They do not repeat the ATIS letter, do not talk into somebody's readback, and say why they cannot go.
- **Things depend on each other.** Tugs, fuel, catering, cleaners, gates, crews and deicing trucks are shared. A late flight can keep the next one from its gate.
- **Traffic management.** Delay programs and ground stops at other airports hold flights here. Their strips show `EDCT` and a time: from five minutes before to five after.
- **Vehicles.** "Operations 1" and "Snow 1" ask for the runway. For example: *Operations one, proceed on runway two*, or *hold short of runway two*.
- **A light aircraft in the pattern**, by day and in good weather, now and then.
- **The virtual network has people on it**, all invented, who log on and off. You have what nobody below you works.
- **News** is chosen: names instead of codes, no ordinary clouds, one article for one event.
- **Reviews** keep apart what the recognizer got wrong. It costs you nothing.
- **Less memory**, about 1 GB less in ordinary play.
- **Settings, About, Save a diagnostic file** makes a file for a report of a problem. It has no sound and no name in it.
- **Fixed:** approved pushes that ended in "unable", ramps that locked up, two aircraft nose to nose at a runway exit, delay programs that never ended, names of airlines that changed, processor use and memory that grew.

**Before you upgrade, finish or drop a shift in progress.** The career itself opens, after a copy has been made next to it. See *Upgrade, and going back* below.

## New in alpha 2B.2: more voices, and pilots who differ

- **Both sets of voices are used, 72 in all.** New pilots get one of the 19 more natural ones first. When you have heard all of those in the last 30 minutes, the 53 older ones join in. A voice is not given to somebody else for 30 minutes (it was 10) while there are others.
- **Pilots answer after different times.** Some have the button down at once, most take about a second, some two or three. Each crew keeps its habit.
- **They speak at different paces**, up to 13 % quicker or slower, and never twice in exactly the same way.
- Nothing new has to be downloaded after 2B.1. Set `ATC_VOICES=pocket` to have only the 19. With both sets loaded the program needs more memory.

## New in alpha 2B.1: voices that sound like people

- **Pilots and controllers speak with the voices of Kyutai's Pocket TTS.** The owner compared both and chose these. There are 19, each at a normal radio pace. A station keeps its voice, and two that you heard in the last ten minutes do not share one unless there are more than 19.
- **They answer sooner.** The first sound comes about 0.5 s after you let go of the key instead of 0.8 s, on the computer that was used for tests.
- Kokoro is still there. It speaks if the new voices are not installed or fail, and on processors without AVX2 (older than about 2013).
- `atc-voice.exe` beside `atc.exe` is the new voice program. The game starts and ends it. It has no window and uses no network. If a virus scanner stops it, the old voices speak.
- **To get them**, run `get-speech.bat` once more (339 MB more), or press the button in *Settings, Speech*. Without that everything goes on with the old voices.
- To have the old voices only, set the environment variable `ATC_VOICES=kokoro`.
- After a restart of the program a station may get another voice than before.
- **Fixed:** on Windows, speech did not work if the program was in a folder with an accent or another special letter in its name, for example below `C:\Users\José`. This was so in 2B, too.

## New in alpha 2B

- **Flights get ready by themselves.** Cleaning, fuel, bags, boarding and doors take their time; a late inbound, a missing crew or a full gate make a flight late, and it says why. Real out, off, on and in times are in the flight list.
- **The ramp is not yours.** Crews push back on the ramp on their own and call to taxi. They ask you when the pushback ends on a taxiway, under a traffic program, or while you control pushbacks (PUSH CTL). A few come back to the gate.
- **You see what the sensors see.** Transponders can be off, wrong or without altitude; two may have the same code. Tracks coast, are lost and come back. "Squawk 1234", "ident", "squawk altitude" and "reset transponder" work.
- **ATIS** has versions with letters. Crews say which one they have, and may have an old one.
- **Crews** ask, hesitate, miss a call now and then and correct themselves. Computer controllers sometimes miss a wrong readback.
- **53 voices**, each with its own pace and microphone. Radio, telephone and ATIS sound different; loudness and strength of the effect are in Settings.
- **Your words go where the key went down or nowhere.** If a telephone call ends while your words are being recognized, they no longer end up on the radio.
- **Corrections work**: "Delta 12, turn left heading 270, correction, heading 290".
- **Career**: 3 new lessons, 5 new exercises (17 now), messages from colleagues about things that matter to you, longer news articles with follow-ups.
- **Reviews** show what your display showed, what was understood of what you said, who had the aircraft, the telephone calls and the edition of the rule. What you could not see, what was misunderstood and what a computer controller caused is not held against you.

## Upgrade, and going back

1. Close the old version. Unpack this one into a **new folder**. Do not copy it over the old one.
2. The speech models have not changed. Move the folder `resources\models` from the old version to the new one, or run `get-speech.bat` again.
3. Start `atc.exe`. Your careers are found by themselves (they are not in the program's folder). Before the first change a copy is put next to them, named `saves.db.from-....bak`.
4. **Finish or drop a shift in progress before you upgrade.** An unfinished shift of an earlier version cannot go on; the career itself does, and the unfinished shift is just dropped.
5. To go back: close the program, put the new `saves.db` aside, rename the `.bak` copy to `saves.db`, and start the old version. What you did since is then not in it. The files are in `%AppData%\AirTrafficCommand` (Windows) or `~/.config/AirTrafficCommand` (Linux).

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

## Known limits

See [ALPHA2B_REPORT.md](ALPHA2B_REPORT.md), [ALPHA2A_UI_REPORT.md](ALPHA2A_UI_REPORT.md) and section 5 of [ATC_ALPHA_RELEASE_REPORT.md](ATC_ALPHA_RELEASE_REPORT.md). The first: this has never run on a real Windows computer, and nobody has yet spoken to it with a real voice.
