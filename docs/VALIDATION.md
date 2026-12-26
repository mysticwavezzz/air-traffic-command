# Trying it on your own computer

What follows needs a person, a microphone and the real computer. About two hours in all; each part can be done by itself. Write down **pass**, **fail** or a number, and
send the list back with the output of `atc.exe bench`.

| # | What to do | Good if |
|---|---|---|
| **1. Start (10 min)** | | |
| 1.1 | Unpack into a new folder, not under Program Files. Open a command window there: `atc.exe selftest` | it says that the shift, the save and the replay are the same |
| 1.2 | `atc.exe bench` | write down the table |
| 1.3 | `get-speech.bat` | it ends without an error (about 1.1 GB) |
| 1.4 | `atc.exe` | the browser opens; Windows may warn that the program is not signed |
| **2. Microphone and speech (10 min)** | | |
| 2.1 | `atc.exe speechtest` | you hear a voice, and the text comes back |
| 2.2 | Settings, Radio and sound: choose the microphone and headset | both are in the list |
| 2.3 | Practice, Delivery. Hold Space, read out a clearance from the strip, let go | the caption is what you said; the pilot reads it back |
| 2.4 | Say 20 ordinary calls. Count: right, "say again", **wrong** | wrong must be 0. Write down every wrong one word for word |
| 2.5 | Talk with background noise, quietly, and stop in the middle of a sentence | it asks again; nothing happens by itself |
| 2.6 | Call the tower on the telephone, talk, and hang up at once | your words are not heard on the radio |
| **3. Waiting for an answer (5 min)** | | |
| 3.1 | With a stopwatch, ten times: from letting go of Space to the first sound of the pilot | aim: 1.5 s in the middle, under 2 s nearly always. Crews take a moment of their own on top |
| **4. Voices (10 min)** | | |
| 4.1 | Listen to `voices/` in the report. For each: natural 1 to 5, clear 1 to 5 | |
| 4.2 | Which two sound like the same person? | |
| 4.3 | Which words are said wrongly? | |
| 4.4 | Compare `compare/kokoro-N` with `compare/pocket-N` | which one would you rather listen to for an hour? |
| **5. Ground and Tower Cab (15 min)** | | |
| 5.1 | Practice, Ground, 20 flights an hour, 10 minutes. Somebody pushes back without asking; somebody asks for a push onto Taxiway A | each does what you would expect |
| 5.2 | Tower, press C for the cab. Zoom, turn, drag a data block | smooth; labels do not jump |
| 5.3 | Tower at 2560x1440, eight times the speed | still smooth |
| **6. Approach (10 min)** | | |
| 6.1 | The exercise "The block that went away" | you can find the aircraft and get it back |
| 6.2 | Vector two arrivals to the ILS | both land |
| **7. Center (10 min)** | | |
| 7.1 | The exercise "Crossing streams" | nobody leaves the sector without a handoff, if you follow the advice |
| **8. Career, professional (10 min)** | | |
| 8.1 | New save, professional. First lesson and quiz; a first shift as an observer or trainee | the next step is always clear |
| **9. Career, virtual network (10 min)** | | |
| 9.1 | New save, virtual. The same | the steps are ground, tower, radar |
| **10. Save and return (5 min)** | | |
| 10.1 | Close the window in the middle of a shift and start again | the shift goes on where it was |
| 10.2 | Open a career from alpha 2A or 2B | it opens; there is a `.bak` file next to it |

| **11. New in alpha 2C (30 min)** | | |
| 11.1 | Practice, Ground, normal start. Look at the first two minutes | aircraft are moving already; not everybody calls at once |
| 11.2 | The same with *Quiet start* | nobody calls at first |
| 11.3 | Tell one crew "stand by", another "you're number two" | neither calls again for some minutes, then they ask about that |
| 11.4 | PUSH CTL on. Approve every push | each one moves, or says what is behind it |
| 11.5 | An hour at Ground, 36 flights an hour. Task Manager: write down the memory and processor of `atc.exe`, `atc-voice.exe` and the browser after 5, 30 and 60 minutes | memory does not keep growing; voices do not fall behind |
| 11.6 | Listen for one airline ten times | its name is always said in the same way |
| 11.7 | Tower by day in good weather, 60 minutes | "Operations 1" may ask for the runway; a light aircraft may do touch-and-goes. Say "Operations one, proceed on runway one six, report off" |
| 11.8 | A strip with EDCT | the flight does not leave more than 5 minutes early or late without a note in the review |
| 11.9 | Career, take over a shift | the briefing agrees with what you then see |
| 11.10 | *Settings, About, Save a diagnostic file* | a `.zip`; send it with your notes |

| **12. New in alpha 3: the academy (45 min)** | | |
| 12.1 | *Academy, Begin*. Listen to the first lesson | the instructor is easy to understand, and is not on the radio |
| 12.2 | S1, *Finding the right departure procedure*, Classroom. Zoom and move the chart while they talk | the rings stay on the words; nothing is hidden behind a window |
| 12.3 | Hold **I** and ask: "What is the first altitude for a jet?" Use a stopwatch, ten questions | the answer begins within 1 s; write down every one that is wrong or beside the point |
| 12.4 | Ask something else while they answer | they stop at once and answer the new question |
| 12.4a | *A wrong procedure*, Demonstration, only with *Next* | afterwards you can amend a plan and tell the pilot without help. Write down every step that was too fast or not clear |
| 12.5 | *Demonstration*. After the first change press *Take the controls back* | your buttons work at once |
| 12.6 | Hold **Space** while the instructor talks | they stop, and only the radio hears you |
| 12.7 | *Guided practice*, correct a plan, send it, then *Rewind* | you are back before it; the first attempt is in *Progress* |
| 12.8 | One lesson each at ground, tower, departure, approach and center | what they point at is what they talk about |
| 12.9 | The practical examination of S1 | nobody helps; the debriefing gives times and reasons that you agree with. Write down every one that is unfair |
| 12.10 | Close the program, open it, *Academy* | the next session fits what went wrong; your notes are there |
| 12.11 | With a language model on your graphics card ([LANGUAGE_MODEL.md](LANGUAGE_MODEL.md)): the ten questions again. Task Manager: memory of the graphics card | under 2 s mostly, under 5 s nearly always; a grey "AI-worded" beside each; write down every wrong one |
| 12.12 | Close the language model in the middle of a lesson | the lesson goes on with written answers |

If something breaks, save the diagnostic file first (*Settings, About*), and note the time on the clock in the bar, and send `%AppData%\AirTrafficCommand` along with a description.
