#!/bin/sh
set -eu
cd "$(dirname "$0")"
sdk=${ANDROID_HOME:?}
jar="$sdk/platforms/android-36/android.jar"
mkdir -p classes testclasses dex
javac --release 8 -g:none -encoding UTF-8 -cp "$jar" -d classes src/*.java
javac --release 8 -g:none -cp classes -d testclasses test/*.java
java -cp classes:testclasses local.jarvis.SelectorTest
"$sdk/build-tools/36.0.0/d8" --min-api 28 --release --lib "$jar" --output dex classes/local/jarvis/*.class
cd dex
python3 -B - <<'PY'
from zipfile import ZipFile, ZipInfo
with ZipFile('../control.jar','w') as z:
    z.writestr(ZipInfo('classes.dex',(2020,1,1,0,0,0)),open('classes.dex','rb').read())
PY
shasum -a 256 ../control.jar
wc -c ../control.jar
