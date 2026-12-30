package io.github.mrcruello.geodice;

import android.annotation.SuppressLint;
import android.content.Context;
import android.location.Location;
import android.location.LocationListener;
import android.location.LocationManager;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;

/**
 * Finds the position with the phone's satellite receiver, without any network
 * service. Readings improve over the first seconds, so the best one counts.
 */
final class LocationFinder implements LocationListener {
    interface Listener {
        void onPosition(double lat, double lon, float accuracy, boolean done);

        void onFailed(String message);
    }

    private static final float GOOD_METRES = 4;
    private static final long IMPROVE_MS = 20_000;
    private static final long GIVE_UP_MS = 90_000;

    private final LocationManager manager;
    private final Listener listener;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private Location best;
    private boolean running;

    LocationFinder(Context context, Listener listener) {
        this.manager = context.getSystemService(LocationManager.class);
        this.listener = listener;
    }

    /** The caller must hold ACCESS_FINE_LOCATION. */
    @SuppressLint("MissingPermission")
    void start() {
        if (running) {
            return;
        }
        if (manager == null || !manager.getAllProviders().contains(LocationManager.GPS_PROVIDER)) {
            listener.onFailed("This device has no satellite positioning.");
            return;
        }
        if (!manager.isProviderEnabled(LocationManager.GPS_PROVIDER)) {
            listener.onFailed("Location is switched off. Switch it on and try again.");
            return;
        }
        best = null;
        running = true;
        manager.requestLocationUpdates(LocationManager.GPS_PROVIDER, 0, 0, this, Looper.getMainLooper());
        handler.postDelayed(this::finish, GIVE_UP_MS);
    }

    /** Stops, for example because the user left the app. */
    void interrupt() {
        if (running) {
            stop();
            listener.onFailed("The search for your position was interrupted. Try again.");
        }
    }

    private void stop() {
        running = false;
        manager.removeUpdates(this);
        handler.removeCallbacksAndMessages(null);
    }

    private void finish() {
        stop();
        if (best == null) {
            listener.onFailed("No position found. Try again outdoors, with a clear view of the sky.");
        } else {
            listener.onPosition(best.getLatitude(), best.getLongitude(), best.getAccuracy(), true);
        }
    }

    @Override
    public void onLocationChanged(Location l) {
        if (!running || !l.hasAccuracy()) {
            return;
        }
        if (best == null) {
            handler.removeCallbacksAndMessages(null);
            handler.postDelayed(this::finish, IMPROVE_MS);
        }
        if (best == null || l.getAccuracy() <= best.getAccuracy()) {
            best = l;
        }
        if (best.getAccuracy() <= GOOD_METRES) {
            finish();
        } else {
            listener.onPosition(best.getLatitude(), best.getLongitude(), best.getAccuracy(), false);
        }
    }

    // Android versions before 11 call these, and fail if they are missing.
    @Override
    public void onStatusChanged(String provider, int status, Bundle extras) {}

    @Override
    public void onProviderEnabled(String provider) {}

    @Override
    public void onProviderDisabled(String provider) {
        if (running) {
            stop();
            listener.onFailed("Location was switched off. Switch it on and try again.");
        }
    }
}
