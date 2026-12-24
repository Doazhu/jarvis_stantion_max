#!/bin/sh
set -eu
umask 077
cd /voice
export PATH=/usr/bin:/bin HOME=/voice/run/home TMPDIR=/voice/run/tmp
export MALLOC_ARENA_MAX=2 MALLOC_TRIM_THRESHOLD_=262144
unset MALLOC_MMAP_THRESHOLD_
export OPENBLAS_NUM_THREADS=1 OMP_NUM_THREADS=1 MKL_NUM_THREADS=1 NUMEXPR_NUM_THREADS=1
export LC_ALL=C.UTF-8
exec /usr/bin/python3 -I -B -u /voice/service.py
