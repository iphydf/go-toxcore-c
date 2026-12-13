package chat.tox.gotox;

import android.Manifest;
import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.view.View;
import org.gioui.GioActivity;

/** Android functions for the Go code. */
public final class Platform {
	static final String CHANNEL_MESSAGES = "messages";
	static final String CHANNEL_SERVICE = "service";

	private Platform() {}

	/** Start or stop the background service. */
	public static void stayConnected(Context ctx, boolean on) {
		prefs(ctx).edit().putBoolean("stay_connected", on).apply();
		Intent service = new Intent(ctx, ToxService.class);
		if (on) {
			ctx.startForegroundService(service);
		} else {
			ctx.stopService(service);
		}
	}

	static boolean staysConnected(Context ctx) {
		return prefs(ctx).getBoolean("stay_connected", false);
	}

	private static SharedPreferences prefs(Context ctx) {
		return ctx.getSharedPreferences("platform", Context.MODE_PRIVATE);
	}

	/** Ask the user for permission to show notifications. */
	public static void askForNotifications(View view) {
		ask(view, 1, Manifest.permission.POST_NOTIFICATIONS);
	}

	/** Ask for permission to use the microphone, and the camera for video calls. */
	public static void askForCall(View view, boolean video) {
		if (video) {
			ask(view, 2, Manifest.permission.RECORD_AUDIO, Manifest.permission.CAMERA);
		} else {
			ask(view, 2, Manifest.permission.RECORD_AUDIO);
		}
	}

	/** Request the missing permissions. */
	private static void ask(View view, int request, String... permissions) {
		Activity a = (Activity) view.getContext();
		for (String p : permissions) {
			if (a.checkSelfPermission(p) != PackageManager.PERMISSION_GRANTED) {
				a.runOnUiThread(() -> a.requestPermissions(permissions, request));
				return;
			}
		}
	}

	/**
	 * Show a message notification. There is one notification per tag. Tapping it
	 * opens the URI in the app.
	 */
	public static void notify(Context ctx, String tag, String title, String text, String uri) {
		createChannels(ctx);
		Notification n = new Notification.Builder(ctx, CHANNEL_MESSAGES)
			.setSmallIcon(R.drawable.ic_notification)
			.setContentTitle(title)
			.setContentText(text)
			.setStyle(new Notification.BigTextStyle().bigText(text))
			.setCategory(Notification.CATEGORY_MESSAGE)
			.setContentIntent(open(ctx, uri))
			.setAutoCancel(true)
			.build();
		ctx.getSystemService(NotificationManager.class).notify(tag, 0, n);
	}

	public static void cancel(Context ctx, String tag) {
		ctx.getSystemService(NotificationManager.class).cancel(tag, 0);
	}

	/** Create the intent for opening the app, at the URI if it isn't null. */
	static PendingIntent open(Context ctx, String uri) {
		Intent intent = new Intent(ctx, GioActivity.class);
		if (uri != null) {
			intent.setAction(Intent.ACTION_VIEW).setData(Uri.parse(uri));
		}
		int code = uri == null ? 0 : uri.hashCode();
		return PendingIntent.getActivity(ctx, code, intent,
			PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
	}

	static void createChannels(Context ctx) {
		NotificationManager m = ctx.getSystemService(NotificationManager.class);
		m.createNotificationChannel(new NotificationChannel(
			CHANNEL_MESSAGES, "Messages", NotificationManager.IMPORTANCE_HIGH));
		NotificationChannel service = new NotificationChannel(
			CHANNEL_SERVICE, "Staying connected", NotificationManager.IMPORTANCE_MIN);
		service.setShowBadge(false);
		m.createNotificationChannel(service);
	}
}
