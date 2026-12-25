#!/bin/sh
# Downloads the speech models, once: about 800 MB from the sherpa-onnx
# project's releases on GitHub. Without them the program runs, but you cannot
# talk to the pilots. Run it again if it was interrupted.
cd "$(dirname "$0")" && exec ./atc get-speech "$@"
