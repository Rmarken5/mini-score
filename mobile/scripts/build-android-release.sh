#!/usr/bin/env bash
# Build a signed Android App Bundle (Google Play upload) and a signed universal
# APK (sideload / QA) for Mini Score from the current mobile/ source.
#
# Required environment variables (never commit these values):
#   MINI_SCORE_KEYSTORE_FILE      absolute (or relative) path to the upload keystore
#   MINI_SCORE_KEYSTORE_PASSWORD  keystore password
#   MINI_SCORE_KEY_ALIAS          key alias (default: upload)
#   MINI_SCORE_KEY_PASSWORD       key password (default: keystore password)
#
# Outputs: mobile/builds/mini-score-<version>.aab and .apk (gitignored).
set -euo pipefail

cd "$(dirname "$0")/.."

: "${MINI_SCORE_KEYSTORE_FILE:?Set MINI_SCORE_KEYSTORE_FILE to the upload keystore (.jks)}"
: "${MINI_SCORE_KEYSTORE_PASSWORD:?Set MINI_SCORE_KEYSTORE_PASSWORD}"
export MINI_SCORE_KEY_ALIAS="${MINI_SCORE_KEY_ALIAS:-upload}"
export MINI_SCORE_KEY_PASSWORD="${MINI_SCORE_KEY_PASSWORD:-$MINI_SCORE_KEYSTORE_PASSWORD}"

[ -f "$MINI_SCORE_KEYSTORE_FILE" ] || { echo "Keystore not found: $MINI_SCORE_KEYSTORE_FILE" >&2; exit 1; }
[ -d node_modules ] || { echo "node_modules missing - run 'npm ci' in mobile/ first." >&2; exit 1; }
export MINI_SCORE_KEYSTORE_FILE="$(cd "$(dirname "$MINI_SCORE_KEYSTORE_FILE")" && pwd)/$(basename "$MINI_SCORE_KEYSTORE_FILE")"

VERSION=$(node -p "require('./app.json').expo.version")
VERSION_CODE=$(node -p "require('./app.json').expo.android.versionCode")
echo "==> Building Mini Score ${VERSION} (versionCode ${VERSION_CODE})"

# `expo prebuild` rewrites the android/ios npm scripts in package.json; keep the
# tracked file untouched. android/ itself is gitignored.
PKG_BACKUP=$(mktemp)
cp package.json "$PKG_BACKUP"
trap 'cp "$PKG_BACKUP" package.json; rm -f "$PKG_BACKUP"' EXIT

echo "==> Generating native Android project"
npx expo prebuild --platform android --no-install --clean

echo "==> Wiring release signing from environment variables"
python3 - <<'PY'
import re
import sys

path = "android/app/build.gradle"
src = open(path).read()

release_signing = '''        release {
            // Values come from the environment at build time; never hard-code them.
            storeFile file(System.getenv("MINI_SCORE_KEYSTORE_FILE"))
            storePassword System.getenv("MINI_SCORE_KEYSTORE_PASSWORD")
            keyAlias System.getenv("MINI_SCORE_KEY_ALIAS")
            keyPassword System.getenv("MINI_SCORE_KEY_PASSWORD")
        }
'''
m = re.search(r"(    signingConfigs \{\n        debug \{\n(?:.*\n)*?        \}\n)(    \}\n)", src)
if not m:
    sys.exit("signingConfigs block not found in android/app/build.gradle")
src = src[: m.end(1)] + release_signing + src[m.end(1):]

rel = re.search(
    r"(buildTypes \{\n(?:.*\n)*?        release \{\n(?:.*\n)*?)            signingConfig signingConfigs\.debug",
    src,
)
if not rel:
    sys.exit("release signingConfig line not found in android/app/build.gradle")
src = src[: rel.start()] + rel.group(1) + "            signingConfig signingConfigs.release" + src[rel.end():]

open(path, "w").write(src)
PY

echo "==> Gradle bundleRelease + assembleRelease"
(
  cd android
  ./gradlew :app:bundleRelease :app:assembleRelease \
    --no-daemon --max-workers=4 \
    -PreactNativeArchitectures=arm64-v8a,armeabi-v7a \
    -Dorg.gradle.jvmargs="-Xmx4096m -XX:MaxMetaspaceSize=1024m"
)

mkdir -p builds
AAB="builds/mini-score-${VERSION}.aab"
APK="builds/mini-score-${VERSION}.apk"
cp android/app/build/outputs/bundle/release/app-release.aab "$AAB"
cp android/app/build/outputs/apk/release/app-release.apk "$APK"

echo "==> Artifacts"
ls -lh "$AAB" "$APK"
sha256sum "$AAB" "$APK"
