#!/bin/sh
CUR_DIR="$(dirname "$0")"
cd "$CUR_DIR"/retrosend || exit 1

export CFW=SPRUCE
export LD_LIBRARY_PATH=$CUR_DIR/retrosend/lib:$LD_LIBRARY_PATH

./retrosend
