#!/bin/bash
CUR_DIR="$(dirname "$0")"
cd "$CUR_DIR/RetroSend" || exit 1

export CFW=ROCKNIX
export LD_LIBRARY_PATH="$CUR_DIR/RetroSend/lib:$LD_LIBRARY_PATH"
export FLIP_FACE_BUTTONS=1

./retrosend

exit 0
