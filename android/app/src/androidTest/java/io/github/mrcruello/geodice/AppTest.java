package io.github.mrcruello.geodice;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotEquals;
import static org.junit.Assert.assertTrue;

import android.Manifest;
import android.app.Instrumentation;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.ActivityInfo;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.location.Location;
import android.location.LocationManager;
import android.location.provider.ProviderProperties;
import android.os.SystemClock;
import android.view.WindowInsets;
import androidx.test.core.app.ActivityScenario;
import androidx.test.ext.junit.runners.AndroidJUnit4;
import androidx.test.platform.app.InstrumentationRegistry;
import androidx.test.uiautomator.By;
import androidx.test.uiautomator.UiDevice;
import androidx.test.uiautomator.UiObject2;
import androidx.test.uiautomator.Until;
import java.util.Arrays;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;
import java.util.regex.Pattern;
import org.json.JSONArray;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;

/** Uses the real app on a device or emulator. */
@RunWith(AndroidJUnit4.class)
public class AppTest {
    private static final String PLAIN = "unrivaled spirits undercoat energetic flaccid playtime";
    private static final String WORDS =
            "[...document.querySelectorAll('#encode-out .words li')].map(e=>e.textContent).join(' ')";

    private final Instrumentation inst = InstrumentationRegistry.getInstrumentation();
    private final UiDevice device = UiDevice.getInstance(inst);
    private ActivityScenario<MainActivity> app;

    @Before
    public void start() throws Exception {
        app = ActivityScenario.launch(MainActivity.class);
        until("document.documentElement.dataset.ready", "true");
        assertEquals("true", js("document.getElementById('fatal').hidden"));
    }

    @After
    public void stop() {
        app.close();
    }

    private String js(String code) throws Exception {
        CountDownLatch done = new CountDownLatch(1);
        AtomicReference<String> out = new AtomicReference<>();
        app.onActivity(a -> a.web.evaluateJavascript(code, v -> {
            out.set(v);
            done.countDown();
        }));
        assertTrue("no answer from the page", done.await(20, TimeUnit.SECONDS));
        Object v = new JSONArray("[" + out.get() + "]").get(0);
        return String.valueOf(v);
    }

    private void until(String code, String want) throws Exception {
        String got = "";
        for (int i = 0; i < 150; i++) {
            got = js(code);
            if (got.equals(want)) {
                return;
            }
            SystemClock.sleep(200);
        }
        assertEquals(code, want, got);
    }

    private void encode(String coordinate) throws Exception {
        js("coord.value='" + coordinate + "';encode.requestSubmit()");
        until("encode.querySelector('.main').disabled", "false");
        until("!!document.querySelector('#encode-out .words')", "true");
    }

    @Test
    public void convertsBothWays() throws Exception {
        encode("48.8583701, 2.2944813");
        assertEquals(PLAIN, js(WORDS));
        js("protect.click();document.getElementById('pass-enc').value='geheim';encode.requestSubmit()");
        until("!!document.querySelector('#encode-out .words')&&!encode.querySelector('.main').disabled", "true");
        String secret = js(WORDS);
        assertNotEquals(PLAIN, secret);
        js("words.value='" + secret + "';decode.requestSubmit()");
        until("document.getElementById('pass-dec-box').hidden||decode.querySelector('.main').disabled", "false");
        js("document.getElementById('pass-dec').value='geheim';decode.requestSubmit()");
        until("document.querySelector('#decode-out .big')?.textContent", "48.8583688, 2.2944812");
    }

    @Test
    public void rotationKeepsTheText() throws Exception {
        encode("48.8583701, 2.2944813");
        app.onActivity(a -> a.setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE));
        until("innerWidth>innerHeight", "true");
        assertEquals(PLAIN, js(WORDS));
        app.onActivity(a -> a.setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_PORTRAIT));
        until("innerWidth<innerHeight", "true");
        assertEquals("true", js("document.documentElement.scrollWidth<=innerWidth"));
    }

    private void tap(String element) throws Exception {
        js("(" + element + ").scrollIntoView({block:'center'})");
        SystemClock.sleep(700);
        String[] at = js("(r=>[(r.left+r.width/2)*devicePixelRatio,(r.top+r.height/2)*devicePixelRatio].join())(("
                + element + ").getBoundingClientRect())").split(",");
        int[] origin = new int[2];
        app.onActivity(a -> a.web.getLocationOnScreen(origin));
        device.click(origin[0] + (int) Float.parseFloat(at[0]), origin[1] + (int) Float.parseFloat(at[1]));
    }

    private boolean keyboardShown() {
        AtomicReference<Boolean> shown = new AtomicReference<>();
        app.onActivity(a -> shown.set(a.web.getRootWindowInsets().isVisible(WindowInsets.Type.ime())));
        return shown.get();
    }

    @Test
    public void predictsWords() throws Exception {
        device.executeShellCommand("settings put secure show_ime_with_hard_keyboard 1");
        tap("words");
        for (int i = 0; i < 100 && !keyboardShown(); i++) {
            SystemClock.sleep(100);
        }
        assertTrue("no keyboard", keyboardShown());
        inst.sendStringSync("unriv");
        until("document.querySelector('#matches [role=option]')?.textContent", "unrivaled");
        tap("document.querySelector('#matches [role=option]')");
        until("words.value", "unrivaled ");
        inst.sendStringSync("spirits undercoa");
        until("document.querySelector('#matches [role=option]')?.textContent", "undercoat");
        tap("document.querySelector('#matches [role=option]')");
        until("words.value", "unrivaled spirits undercoat ");
        SystemClock.sleep(500);
        assertTrue("the keyboard closed", keyboardShown());
        assertEquals("words", js("document.activeElement.id"));
        inst.sendStringSync("zo");
        until("document.getElementById('check').textContent", "Word 4 of 6");
        device.takeScreenshot(new java.io.File(inst.getTargetContext().getExternalFilesDir(null), "predict.png"));
    }

    @Test
    public void opensMapsApp() throws Exception {
        encode("48.8583701, 2.2944813");
        IntentFilter f = new IntentFilter(Intent.ACTION_VIEW);
        f.addDataScheme("geo");
        AtomicReference<String> sent = new AtomicReference<>();
        Instrumentation.ActivityMonitor m = new Instrumentation.ActivityMonitor() {
            @Override
            public Instrumentation.ActivityResult onStartActivity(Intent i) {
                if (Intent.ACTION_VIEW.equals(i.getAction())) {
                    sent.set(i.getDataString());
                    return new Instrumentation.ActivityResult(0, null);
                }
                return null;
            }
        };
        inst.addMonitor(m);
        js("[...document.querySelectorAll('#encode-out button')].find(b=>b.textContent.includes('maps app')).click()");
        for (int i = 0; i < 50 && sent.get() == null; i++) {
            SystemClock.sleep(100);
        }
        inst.removeMonitor(m);
        assertEquals("geo:48.8583688,2.2944812?q=48.8583688,2.2944812", sent.get());
    }

    // The test script runs these two one after the other: a refusal is only
    // possible before the permission was given.
    @Test
    public void location1Refused() throws Exception {
        js("locate.click()");
        UiObject2 no = device.wait(Until.findObject(By.res(Pattern.compile(".*:id/permission_deny_button"))), 20_000);
        assertTrue("no permission question", no != null);
        no.click();
        until("document.getElementById('locate-status').textContent.includes('not allowed')", "true");
        assertEquals("false", js("locate.disabled"));
    }

    @Test
    public void location2FillsInThePosition() throws Exception {
        js("locate.click()");
        UiObject2 yes = device.wait(Until.findObject(
                By.res(Pattern.compile(".*:id/permission_allow_foreground_only_button"))), 20_000);
        assertTrue("no permission question", yes != null);
        LocationManager lm = inst.getTargetContext().getSystemService(LocationManager.class);
        lm.addTestProvider(LocationManager.GPS_PROVIDER, false, true, false, false, true, true, true,
                ProviderProperties.POWER_USAGE_LOW, ProviderProperties.ACCURACY_FINE);
        lm.setTestProviderEnabled(LocationManager.GPS_PROVIDER, true);
        try {
            yes.click();
            until("document.getElementById('locate-status').textContent.includes('Looking')", "true");
            SystemClock.sleep(1500);
            Location l = new Location(LocationManager.GPS_PROVIDER);
            l.setLatitude(-33.8567844);
            l.setLongitude(151.2152967);
            l.setAccuracy(25);
            send(lm, l);
            until("document.getElementById('locate-status').textContent.includes('about 25 m, improving')", "true");
            assertEquals("", js("coord.value"));
            l.setAccuracy(3);
            send(lm, l);
            until("coord.value", "-33.8567844, 151.2152967");
            assertTrue(js("document.getElementById('locate-status').textContent").contains("about 3.0 m"));
            js("encode.requestSubmit()");
            until(WORDS, "sandpaper crusher rundown thieving jailer seventeen");
        } finally {
            lm.removeTestProvider(LocationManager.GPS_PROVIDER);
        }
    }

    private void send(LocationManager lm, Location l) {
        l.setTime(System.currentTimeMillis());
        l.setElapsedRealtimeNanos(SystemClock.elapsedRealtimeNanos());
        lm.setTestProviderLocation(LocationManager.GPS_PROVIDER, l);
    }

    @Test
    public void cannotUseTheInternet() throws Exception {
        PackageManager pm = inst.getTargetContext().getPackageManager();
        PackageInfo p = pm.getPackageInfo(inst.getTargetContext().getPackageName(), PackageManager.GET_PERMISSIONS);
        assertFalse(Arrays.asList(p.requestedPermissions).contains(Manifest.permission.INTERNET));
        assertEquals("true", js("document.getElementById('map-section').hidden"));
    }
}
