#!/bin/sh
# Builds the signed release APK of the app for the heraut server, which
# embeds it (web/dist/android) and serves it to the app's updater.
#
#   build-release.sh VERSION OUTDIR
#
# VERSION: the server's version (v1.2.3, or a git describe); its numbers
# give the Android versionCode, which must grow with each release.
# Signing: HERAUT_KEYSTORE and HERAUT_KEYSTORE_PASSWORD (or
# HERAUT_KEYSTORE_PASSWORD_FILE). Without a keystore nothing is built: the
# server then offers no app.
set -eu
version=$1 out=$2
mkdir -p "$out"
out=$(cd "$out" && pwd)
if [ -z "${HERAUT_KEYSTORE:-}" ] || [ ! -s "$HERAUT_KEYSTORE" ]; then
	echo "android: no keystore, the app is not built"
	exit 0
fi
if [ -z "${HERAUT_KEYSTORE_PASSWORD:-}" ] && [ -n "${HERAUT_KEYSTORE_PASSWORD_FILE:-}" ]; then
	HERAUT_KEYSTORE_PASSWORD=$(cat "$HERAUT_KEYSTORE_PASSWORD_FILE")
	export HERAUT_KEYSTORE_PASSWORD
fi

# v1.2.3-4-gabc → 1.2.3, code 1*1000000 + 2*1000 + 3 (×100 + commits since
# the tag, so that a dev build between two tags still updates).
name=$(echo "$version" | sed -E 's/^v//')
base=$(echo "$name" | sed -E 's/^([0-9]+)\.([0-9]+)\.([0-9]+).*/\1 \2 \3/')
case $base in
*[!0-9\ ]*) code=1 ;;
*)
	set -- $base
	extra=$(echo "$name" | sed -nE 's/^[0-9]+\.[0-9]+\.[0-9]+-([0-9]+)-g.*/\1/p')
	code=$((($1 * 1000000 + $2 * 1000 + $3) * 100 + ${extra:-0}))
	;;
esac

cd "$(dirname "$0")"
gradle --no-daemon -q assembleRelease -PversionCode="$code" -PversionName="$name"
apk=app/build/outputs/apk/release/app-release.apk
cp "$apk" "$out/heraut.apk"
sha=$(sha256sum "$apk" | cut -d' ' -f1)
size=$(wc -c <"$apk")
printf '{"version_code":%d,"version_name":"%s","sha256":"%s","size":%d}\n' "$code" "$name" "$sha" "$size" >"$out/version.json"
echo "android: heraut.apk $name ($code)"
