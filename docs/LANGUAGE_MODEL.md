# Language models for the instructor: what was tried

Tried on 2026-12-26 on a rented Linux computer with 4 processors at 2.3 GHz and 16 GB, **without a graphics card**. Program: llama.cpp, commit `525dba5`, built from source, on
the processor. `TestModel` in `atc/game` asks 14 questions in lessons at delivery, ground and departure. Set `ATC_LLM_URL` to repeat it.

| | Qwen2.5 1.5B Instruct, Q4_K_M | Qwen2.5 7B Instruct, Q4_K_M |
|---|---|---|
| License | Apache 2.0 | Apache 2.0 |
| Memory | about 1.5 GB | about 9.8 GB |
| Answers used | 10, one of them after a repair | 10 |
| Written answer instead | 3, and 1 that never went to the model | 3, and 1 that never went to the model |
| Named a source | 11 | 7 |
| Asked for a tool | – | 1, refused: the word is not on that chart |
| Time for an answer, middle | 6.3 s | 30 s |
| 95th percentile | 10.6 s | 60 s (the limit of the test) |

The last questions to the larger model ran next to other tests, so its times are somewhat too long. Alone it took 20 to 30 s.

**The aims were 2 s in the middle and 5 s at the 95th percentile. Neither was met here. On a graphics card nothing was measured.** The written answers come at once.

**Is it right?** Read by hand:
- The small one gave a wrong frequency for a sector and invented phraseology. It is not good enough.
- The larger one was right in seven of ten. It mixed separation on a runway with radar separation in one answer, named a departure procedure as an example of a hot spot in
  another, and answered "tell me I have passed" with an altitude. It did not say that anybody had passed.

So the checks catch invented sources, numbers that are in no material, and forbidden words. They do **not** catch a sentence that joins two true things wrongly. The rule or chart under
an answer is what counts, and grades never come from here.

Nothing is installed or downloaded for you. If you use a model, check its license.
