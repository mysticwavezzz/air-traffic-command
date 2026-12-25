# Voices

## Who speaks

The voices are those of Kokoro 82M v1.0 (Apache-2.0), run by sherpa-onnx on the
processor. No voice is a copy of a certain person's, and nothing is sent
anywhere.

There are 53 profiles: 26 English voices of the model and 27 that are mixed
from two of them each. Mixing works on the vectors that describe a voice to
the model, so a mixed voice has its own timbre, melody and pace. It is not the
same voice at another pitch. The table is `atc/callsign/blends.go`; the program
writes the mixed ones to a file (`voices-atc-*.bin`) next to the model once.

Each aircraft and each controller keeps its voice for as long as it exists,
across frequencies, positions, saves and replays. Pace, loudness, microphone and
breath belong to the profile of the station as well. In busy traffic crews talk
a little faster.

`TestProfiles` has every voice say four transmissions and the recognizer write
them down. All 53 are understood. Of 48 words the recognizer writes between 3
and 11 differently for the original voices and between 3 and 9 for the mixed
ones; most of these are ways of writing numbers. The owner has
heard samples: the radio effect is good enough, and the voices sound okay but
rather like a robot.

## Radio and telephone

Transmissions are narrowed to what an aircraft radio passes, compressed a
little, and have edges, a microphone of their own and a little noise. Two at
once are heard as a beat with neither understood. The telephone and the
recorded weather information sound different from the radio. Settings has the
loudness of radio and telephone, and the strength of the effect.

## Pocket TTS compared with Kokoro

Both were run one after the other on the same computer (4 virtual processors,
no graphics card), with the same nine transmissions
(`TestCompare`, in `atc/voice/native/compare_test.go`). Pocket TTS 4.0.1 was
built from its source and used with its English model, 8-bit.

| | Kokoro 82M (in use) | Pocket TTS |
|---|---|---|
| First sound, median | 1.06 s for a whole transmission | 0.11 s |
| First sound, 95 % | 2.75 s | 0.14 s |
| Whole transmission, median | 1.06 s | 1.13 s |
| Work for a second of speech | 0.49 s | 0.28 s |
| Words that the recognizer wrote differently | 16 of 123 | 19 of 123 |
| Model | 82 M parameters, 310 MB | 209 MB |
| Program | in the speech program already | 24 MB more, or PyTorch |
| English voices | 26, and 27 mixed | 22 or so |
| Speed can be set | yes | no |
| Licenses | Apache-2.0 | program MIT, model CC BY 4.0; voices by source: CC0, CC BY 4.0, and **some not for commercial use** (those from Expresso) |

Kokoro makes a chunk of text as a whole, so its first sound comes when the
first chunk is ready. The game cuts transmissions into chunks for that reason
and begins to speak while the rest is made. Pocket TTS makes sound as it goes.

In the game, where text goes in chunks, the wait from letting go of the key to
the first sound of the answer was 1.0 s in the median and 1.2 s at most on the
same computer (`TestLatency`): 0.2 s to understand and 0.8 s to begin to speak.
A crew's own moment before it answers comes on top and is counted separately.

**What follows.** By these numbers Pocket TTS is quicker to begin, needs less
work, and is as clear. It has fewer voices that may be used, no control of
pace, took nearly twice as long for some of the same calls, and needs a Windows
build that has not been made or tested. The owner listened to both and finds
that Pocket TTS sounds more like real people. So it is to become the first
engine, with Kokoro as what it falls back to. That is the next step and not in
this version.
