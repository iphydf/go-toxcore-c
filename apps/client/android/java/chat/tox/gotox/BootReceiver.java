package chat.tox.gotox;

import android.app.ForegroundServiceStartNotAllowedException;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.util.Log;

/** Receiver that starts the background service after a reboot, if enabled in the settings. */
public final class BootReceiver extends BroadcastReceiver {
	@Override public void onReceive(Context ctx, Intent intent) {
		if (!Intent.ACTION_BOOT_COMPLETED.equals(intent.getAction()) || !Platform.staysConnected(ctx)) {
			return;
		}
		try {
			ctx.startForegroundService(new Intent(ctx, ToxService.class));
		} catch (ForegroundServiceStartNotAllowedException e) {
			// Android may not allow it. Then the app connects when opened.
			Log.w("GoTox", "not connecting after boot", e);
		}
	}
}
