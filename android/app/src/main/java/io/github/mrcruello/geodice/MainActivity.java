package io.github.mrcruello.geodice;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.util.Collections;
import java.util.Locale;
import org.json.JSONException;
import org.json.JSONObject;

/** Shows the geodice page, which is part of the app. */
public class MainActivity extends Activity implements LocationFinder.Listener {
    // Never contacted: every request is answered from the app's own files.
    // ".invalid" is reserved, so it cannot belong to anyone.
    private static final String PAGE = "https://geodice.invalid/";
    private static final int ASK_LOCATION = 1;

    WebView web;
    private LocationFinder finder;

    @Override
    @SuppressLint("SetJavaScriptEnabled")
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        finder = new LocationFinder(this, this);
        web = new WebView(this);
        web.setBackgroundColor(getColor(R.color.page));
        // Passwords and places must not end up in an autofill service.
        web.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);

        FrameLayout frame = new FrameLayout(this);
        frame.setBackgroundColor(getColor(R.color.page));
        frame.addView(web);
        frame.setOnApplyWindowInsetsListener((v, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets i = insets.getInsets(WindowInsets.Type.systemBars()
                        | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(i.left, i.top, i.right, i.bottom);
                return WindowInsets.CONSUMED;
            }
            v.setPadding(insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetTop(),
                    insets.getSystemWindowInsetRight(), insets.getSystemWindowInsetBottom());
            return insets.consumeSystemWindowInsets();
        });
        setContentView(frame);

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setBlockNetworkLoads(true);
        s.setCacheMode(WebSettings.LOAD_NO_CACHE);
        web.setWebViewClient(new Client());
        web.addJavascriptInterface(new Bridge(), "geodiceAndroid");
        web.loadUrl(PAGE);
    }

    private class Client extends WebViewClient {
        @Override
        public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) {
            if (r.getUrl().toString().equals(PAGE)) {
                try {
                    return new WebResourceResponse("text/html", "utf-8", getAssets().open("geodice.html"));
                } catch (IOException e) {
                    throw new IllegalStateException("the app was built without its page", e);
                }
            }
            return new WebResourceResponse("text/plain", "utf-8", 404, "Not found",
                    Collections.emptyMap(), new ByteArrayInputStream(new byte[0]));
        }

        @Override
        public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
            return true; // the page has no links to follow
        }

        @Override
        public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
            recreate(); // the system ended the page, usually for lack of memory
            return true;
        }
    }

    /** What the page may ask of the app. Called on a background thread. */
    private class Bridge {
        @JavascriptInterface
        public void locate() {
            runOnUiThread(MainActivity.this::startLocating);
        }

        @JavascriptInterface
        public boolean openMap(double lat, double lon) {
            if (!(Math.abs(lat) <= 90 && Math.abs(lon) <= 180)) {
                return false;
            }
            String p = String.format(Locale.ROOT, "%.7f,%.7f", lat, lon);
            try {
                startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse("geo:" + p + "?q=" + p)));
                return true;
            } catch (ActivityNotFoundException e) {
                return false;
            }
        }
    }

    private boolean allowed(String permission) {
        return checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED;
    }

    private void startLocating() {
        if (allowed(Manifest.permission.ACCESS_FINE_LOCATION)) {
            finder.start();
        } else {
            requestPermissions(new String[] {
                Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION
            }, ASK_LOCATION);
        }
    }

    @Override
    public void onRequestPermissionsResult(int code, String[] permissions, int[] results) {
        if (code != ASK_LOCATION) {
            return;
        }
        if (allowed(Manifest.permission.ACCESS_FINE_LOCATION)) {
            finder.start();
        } else if (allowed(Manifest.permission.ACCESS_COARSE_LOCATION)) {
            onFailed("Only the approximate location was allowed, which can be kilometres off. "
                    + "Allow the precise location to use this button.");
        } else {
            onFailed("Location was not allowed. You can allow it in the system settings for this app.");
        }
    }

    @Override
    public void onPosition(double lat, double lon, float accuracy, boolean done) {
        try {
            tell(new JSONObject().put("lat", lat).put("lon", lon).put("accuracy", accuracy).put("done", done));
        } catch (JSONException e) {
            onFailed("The phone gave a position that is not valid.");
        }
    }

    @Override
    public void onFailed(String message) {
        try {
            tell(new JSONObject().put("error", message));
        } catch (JSONException e) {
            throw new IllegalStateException(e);
        }
    }

    private void tell(JSONObject o) {
        web.evaluateJavascript("geodiceLocation(" + o + ")", null);
    }

    @Override
    protected void onStop() {
        super.onStop();
        finder.interrupt();
    }

    @Override
    protected void onDestroy() {
        finder.interrupt();
        web.destroy();
        super.onDestroy();
    }

    @Override
    @SuppressWarnings("deprecation")
    @SuppressLint("GestureBackNavigation") // newer versions already do this by themselves
    public void onBackPressed() {
        moveTaskToBack(true); // keep what was typed
    }
}
