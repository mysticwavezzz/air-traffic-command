#!/bin/sh
# Downloads the speech models, once: about 1.1 GB from the sherpa-onnx
# project on GitHub and from Kyutai on Hugging Face. Without them the program runs, but you cannot
# talk to the pilots. Run it again if it was interrupted.
cd "$(dirname "$0")" && exec ./atc get-speech "$@"
