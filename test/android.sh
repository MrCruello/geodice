#!/usr/bin/env bash
# Tests the Android app on a running device or emulator.
# Usage: test/android.sh APK_FOLDER API_LEVEL
set -uo pipefail
apk=$1 api=$2 app=io.github.mrcruello.geodice
report=android-test-$api.txt
say() { echo "$*" | tee -a "$report"; }
fail() { say "FAIL  $*"; adb logcat -d > "android-log-$api.txt"; adb exec-out screencap -p > "android-fail-$api.png"; exit 1; }
: > "$report"

# The emulator's own apps sometimes freeze on a slow machine, and the dialog
# about it would cover geodice. A freeze of geodice itself is an error.
adb shell settings put global hide_error_dialogs 1
adb shell am broadcast -a android.intent.action.CLOSE_SYSTEM_DIALOGS > /dev/null
adb logcat -c
frozen() { adb logcat -d | grep -E "ANR in $app"; }

run_test() {
  adb shell am force-stop $app
  out=$(adb shell am instrument -w -e class "$app.AppTest#$1" $app.test/androidx.test.runner.AndroidJUnitRunner)
  grep -q "^OK (" <<< "$out" || { echo "$out"; fail "$1"; }
  say "ok    $1"
}
if [ "$api" -ge 30 ]; then
  adb install -r "$apk/app-debug.apk" && adb install -r "$apk/app-debug-androidTest.apk" || fail install
  adb shell appops set $app android:mock_location allow
  for t in convertsBothWays rotationKeepsTheText predictsWords opensMapsApp cannotUseTheInternet location1Refused location2FillsInThePosition; do run_test $t; done
  frozen && fail "geodice froze"
  adb exec-out run-as $app cat files/predict.png > "android-predict-$api.png"
  adb uninstall $app; adb uninstall $app.test
fi

# The app that will be published, signed with a throwaway key.
tools=$(ls -d "$ANDROID_HOME"/build-tools/* | sort -V | tail -1)
rm -f tmp.keystore
keytool -genkeypair -keystore tmp.keystore -storepass throwaway -alias t -keyalg RSA -dname CN=test 2>/dev/null
"$tools/apksigner" sign --ks tmp.keystore --ks-pass pass:throwaway --out tmp-signed.apk "$apk/geodice-unsigned.apk" || fail signing
adb logcat -c
adb install -r tmp-signed.apk || fail "install release"
adb shell dumpsys package $app | grep -q "android.permission.INTERNET" && fail "the app may use the internet"
say "ok    no internet permission"
adb shell am start -W -n $app/.MainActivity || fail "start release"
sleep 12
adb shell pidof $app > /dev/null || fail "the app stopped"
adb logcat -d | grep -E "FATAL EXCEPTION|JavascriptException" && fail "crash"
adb exec-out screencap -p > "android-screenshot-$api.png"
# The page must be running, or, with a WebView from before 2020, say why not.
# An old WebView gives its text only from the second reading on.
if [ "$api" -ge 30 ]; then want="Use my location"; else want="too old for geodice"; fi
for try in 1 2 3 4 5; do
  adb shell uiautomator dump /sdcard/ui.xml > /dev/null
  adb shell cat /sdcard/ui.xml > "android-ui-$api.xml"
  grep -q "$want" "android-ui-$api.xml" && break
  [ $try = 5 ] && fail "the screen does not show: $want"
  sleep 3
done
frozen && fail "geodice froze"
say "ok    release app shows \"$want\" on Android API $api"
