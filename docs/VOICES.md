# Voices

## Who speaks

Two sets of voices are used. Nobody famous and nobody from the real frequencies
is imitated, and nothing is sent anywhere.

**Pocket TTS** (Kyutai, model CC BY 4.0, program MIT) speaks. It is a program of
its own, `atc-voice`, that the game starts and talks to through pipes. It has 19
voices that may be used for any purpose. Kyutai made them from recordings that
people gave for such use; `THIRD_PARTY_NOTICES_VOICES.md` names them. Two more
that are not for commercial use are left out.

- It hands over sound while it is still speaking (`speech/tts/live.go`): pauses
  are cut to a breath, the pace is brought to that of a radio, and the radio is
  laid over it, all as it comes.
- The voices speak at different paces of their own. `PocketVoices` evens that out.
- A station keeps its voice while the program runs. One that is new does not
  get a voice that was heard in the last 30 minutes while another is free. The
  19 of Pocket TTS go first; when they have all been heard lately, the 53 of
  Kokoro join them, so there are 72. 27 of Kokoro's are mixed from two others,
  and resemble these.
- Each station has a pace of its own, 13 % quicker or slower than the usual, a
  pitch, a length of breath, and a loudness; each transmission differs a little
  from the one before.
- Each crew has its habit of answering (`Crew.Reply` in `atc/pilot`): most take
  between half a second and one and a half, slow ones two or three, and now and
  then one is caught with its hands full. The time that recognizing your words
  takes counts towards that.
  After a restart it may get another one.

Measured on 4 virtual processors without a graphics card:

| | Pocket TTS | Kokoro |
|---|---|---|
| From letting go of the key to the first sound, ordinary calls, median / 95 % | 0.51 / 0.67 s | 0.81 / 0.99 s |
| the same, long clearances | 0.80 / 0.96 s | 0.97 / 1.00 s |
| the same, two processors busy with something else | 1.07 / 1.27 s | 1.57 / 2.00 s |

The recognizer understood every voice (`TestPocketVoices`: 161 of 1197 words
written differently, most of them numbers written another way). Of 456 names of
airlines, 24 by 19 voices, it wrote 432 as they are (`TestPocketNames`). For the
four names that failed most a spelling was found with which the voices that had
failed say them well; the others failed with one or two voices each.

A voice is made only for a frequency that you work, for the telephone and for
the ATIS when you listen to them, and only while voices are on. What others say
to each other is text. Kokoro is loaded when somebody first needs one of its
voices, after the 19 of Pocket TTS have been heard within half an hour.

**Kokoro 82M v1.0** speaks alone if Pocket TTS is not installed, does not start
or fails. What follows is about it.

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

| | Kokoro 82M | Pocket TTS |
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

These numbers are of the bare models. The owner listened to both and finds that
Pocket TTS sounds more like real people, so it speaks since alpha 2B.1.
