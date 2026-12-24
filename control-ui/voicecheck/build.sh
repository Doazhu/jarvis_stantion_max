#!/bin/sh
set -eu
umask 077
cd "$(dirname "$0")"
sdk=${ANDROID_HOME:?}
jar="$sdk/platforms/android-36/android.jar"
mkdir -p classes dex
javac --release 8 -g:none -encoding UTF-8 -cp "$jar" -d classes src/*.java
"$sdk/build-tools/36.0.0/d8" --min-api 28 --release --lib "$jar" --output dex classes/local/puriso/*.class
cd dex
python3 -B - <<'PY'
from zipfile import ZipFile, ZipInfo
with ZipFile('../VoiceCheck.jar','w') as z:
    z.writestr(ZipInfo('classes.dex',(2020,1,1,0,0,0)),open('classes.dex','rb').read())
PY
shasum -a 256 ../VoiceCheck.jar
wc -c ../VoiceCheck.jar
