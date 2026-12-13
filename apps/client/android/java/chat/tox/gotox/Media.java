package chat.tox.gotox;

import android.Manifest;
import android.content.Context;
import android.content.pm.PackageManager;
import android.graphics.ImageFormat;
import android.hardware.camera2.CameraAccessException;
import android.hardware.camera2.CameraCaptureSession;
import android.hardware.camera2.CameraCharacteristics;
import android.hardware.camera2.CameraDevice;
import android.hardware.camera2.CameraManager;
import android.hardware.camera2.CaptureRequest;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioRecord;
import android.media.AudioTrack;
import android.media.Image;
import android.media.ImageReader;
import android.media.MediaRecorder;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.Log;
import android.view.Surface;
import java.nio.ByteBuffer;
import java.util.Collections;
import java.util.function.BooleanSupplier;

/** Audio and video for calls. */
public final class Media {
	private static final String TAG = "GoTox";
	private static final int RATE = 48000;
	private static final int FRAME = RATE / 50;

	private Media() {}

	/** Send 20 ms of 16-bit audio to Go, in native byte order. */
	static native void recorded(byte[] pcm);

	static native void captured(int width, int height, byte[] y, byte[] u, byte[] v);

	// Sound.

	/** The thread that records audio. */
	private static volatile Thread recorder;
	private static AudioTrack track;
	private static int trackRate, trackChannels;

	/** Start the recorder thread. */
	public static synchronized void startAudio(Context ctx) {
		if (recorder != null) {
			return;
		}
		AudioManager am = ctx.getSystemService(AudioManager.class);
		am.setMode(AudioManager.MODE_IN_COMMUNICATION);
		am.setSpeakerphoneOn(true);
		recorder = new Thread(() -> record(ctx), "Go Tox microphone");
		recorder.start();
	}

	private static void record(Context ctx) {
		if (!granted(ctx, Manifest.permission.RECORD_AUDIO, Media::recording)) {
			return;
		}
		int min = AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT);
		AudioRecord rec;
		try {
			rec = new AudioRecord(MediaRecorder.AudioSource.VOICE_COMMUNICATION, RATE,
				AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, Math.max(min, FRAME * 2 * 4));
		} catch (SecurityException e) {
			Log.w(TAG, "no permission to record", e);
			return;
		}
		rec.startRecording();
		byte[] pcm = new byte[FRAME * 2];
		while (recording()) {
			int n = 0;
			while (n < pcm.length && recording()) {
				int got = rec.read(pcm, n, pcm.length - n);
				if (got <= 0) {
					break;
				}
				n += got;
			}
			if (n == pcm.length) {
				recorded(pcm);
			}
		}
		rec.stop();
		rec.release();
	}

	/**
	 * Check if the calling thread is the recorder. An old recorder thread stops
	 * after a restart.
	 */
	private static boolean recording() {
		return recorder == Thread.currentThread();
	}

	/**
	 * Wait for the user to grant the permission. They may still be answering the
	 * question.
	 *
	 * @return false if the permission wasn't granted within a minute.
	 */
	private static boolean granted(Context ctx, String permission, BooleanSupplier wanted) {
		for (int i = 0; i < 120 && wanted.getAsBoolean(); i++) {
			if (ctx.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED) {
				return true;
			}
			try {
				Thread.sleep(500);
			} catch (InterruptedException e) {
				return false;
			}
		}
		if (wanted.getAsBoolean()) {
			Log.w(TAG, "no permission: " + permission);
		}
		return false;
	}

	/** Play a frame of call audio. */
	public static synchronized void play(byte[] pcm, int channels, int rate) {
		if (track == null || trackRate != rate || trackChannels != channels) {
			if (track != null) {
				track.release();
			}
			int mask = channels == 2 ? AudioFormat.CHANNEL_OUT_STEREO : AudioFormat.CHANNEL_OUT_MONO;
			int min = AudioTrack.getMinBufferSize(rate, mask, AudioFormat.ENCODING_PCM_16BIT);
			track = new AudioTrack.Builder()
				.setAudioAttributes(new AudioAttributes.Builder()
					.setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION)
					.setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
					.build())
				.setAudioFormat(new AudioFormat.Builder()
					.setSampleRate(rate)
					.setChannelMask(mask)
					.setEncoding(AudioFormat.ENCODING_PCM_16BIT)
					.build())
				.setBufferSizeInBytes(Math.max(min, rate / 50 * channels * 2 * 4))
				.setTransferMode(AudioTrack.MODE_STREAM)
				.build();
			track.play();
			trackRate = rate;
			trackChannels = channels;
		}
		track.write(pcm, 0, pcm.length, AudioTrack.WRITE_NON_BLOCKING);
	}

	public static synchronized void stopAudio(Context ctx) {
		recorder = null;
		if (track != null) {
			track.release();
			track = null;
		}
		ctx.getSystemService(AudioManager.class).setMode(AudioManager.MODE_NORMAL);
	}

	// The camera.

	private static HandlerThread cameraThread;
	private static CameraDevice camera;
	private static CameraCaptureSession session;
	private static ImageReader reader;
	private static int rotation;

	/**
	 * Start the front camera.
	 *
	 * @return false if there is no camera.
	 */
	public static synchronized boolean startCamera(Context ctx) {
		if (ctx.checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
			return openCamera(ctx);
		}
		cameraWanted = true;
		new Thread(() -> {
			if (granted(ctx, Manifest.permission.CAMERA, () -> cameraWanted)) {
				synchronized (Media.class) {
					if (cameraWanted) {
						openCamera(ctx);
					}
				}
			}
		}, "Go Tox camera permission").start();
		return true;
	}

	private static volatile boolean cameraWanted;

	private static boolean openCamera(Context ctx) {
		cameraWanted = false;
		CameraManager cm = ctx.getSystemService(CameraManager.class);
		try {
			String id = null;
			for (String c : cm.getCameraIdList()) {
				CameraCharacteristics ch = cm.getCameraCharacteristics(c);
				Integer facing = ch.get(CameraCharacteristics.LENS_FACING);
				if (id == null || (facing != null && facing == CameraCharacteristics.LENS_FACING_FRONT)) {
					id = c;
					Integer o = ch.get(CameraCharacteristics.SENSOR_ORIENTATION);
					rotation = o == null ? 0 : o;
				}
			}
			if (id == null) {
				return false;
			}
			cameraThread = new HandlerThread("Go Tox camera");
			cameraThread.start();
			Handler handler = new Handler(cameraThread.getLooper());
			reader = ImageReader.newInstance(640, 480, ImageFormat.YUV_420_888, 2);
			reader.setOnImageAvailableListener(r -> {
				Image img = r.acquireLatestImage();
				if (img != null) {
					send(img);
					img.close();
				}
			}, handler);
			cm.openCamera(id, new CameraDevice.StateCallback() {
				@Override public void onOpened(CameraDevice d) {
					synchronized (Media.class) {
						camera = d;
						capture(handler);
					}
				}

				@Override public void onDisconnected(CameraDevice d) {
					d.close();
				}

				@Override public void onError(CameraDevice d, int error) {
					Log.w(TAG, "camera error " + error);
					d.close();
				}
			}, handler);
			return true;
		} catch (CameraAccessException | SecurityException e) {
			Log.w(TAG, "no camera", e);
			return false;
		}
	}

	private static void capture(Handler handler) {
		try {
			Surface surface = reader.getSurface();
			CaptureRequest.Builder req = camera.createCaptureRequest(CameraDevice.TEMPLATE_RECORD);
			req.addTarget(surface);
			camera.createCaptureSession(Collections.singletonList(surface), new CameraCaptureSession.StateCallback() {
				@Override public void onConfigured(CameraCaptureSession s) {
					synchronized (Media.class) {
						session = s;
						try {
							s.setRepeatingRequest(req.build(), null, handler);
						} catch (CameraAccessException e) {
							Log.w(TAG, "camera", e);
						}
					}
				}

				@Override public void onConfigureFailed(CameraCaptureSession s) {
					Log.w(TAG, "camera session failed");
				}
			}, handler);
		} catch (CameraAccessException e) {
			Log.w(TAG, "camera", e);
		}
	}

	/**
	 * Buffers for the camera thread: three planes, then the same rotated. Go
	 * copies each picture before send returns.
	 */
	private static final byte[][] buffers = new byte[6][];

	private static byte[] buffer(int i, int size) {
		if (buffers[i] == null || buffers[i].length != size) {
			buffers[i] = new byte[size];
		}
		return buffers[i];
	}

	/** Send an upright picture to Go in I420 format. */
	private static void send(Image img) {
		int w = img.getWidth(), h = img.getHeight();
		int cw = (w + 1) / 2, ch = (h + 1) / 2;
		Image.Plane[] p = img.getPlanes();
		byte[] y = plane(p[0], w, h, buffer(0, w * h));
		byte[] u = plane(p[1], cw, ch, buffer(1, cw * ch));
		byte[] v = plane(p[2], cw, ch, buffer(2, cw * ch));
		if (rotation != 90 && rotation != 270) {
			captured(w, h, y, u, v);
			return;
		}
		boolean ccw = rotation == 270;
		captured(h, w, rotate(y, w, h, ccw, buffer(3, w * h)), rotate(u, cw, ch, ccw, buffer(4, cw * ch)),
			rotate(v, cw, ch, ccw, buffer(5, cw * ch)));
	}

	/** Copy a plane into out, skipping the row padding. */
	private static byte[] plane(Image.Plane p, int w, int h, byte[] out) {
		ByteBuffer buf = p.getBuffer();
		int row = p.getRowStride(), pixel = p.getPixelStride();
		if (pixel == 1 && row == w) {
			buf.get(out, 0, Math.min(out.length, buf.remaining()));
			return out;
		}
		for (int j = 0; j < h; j++) {
			for (int i = 0; i < w; i++) {
				int at = j * row + i * pixel;
				out[j * w + i] = at < buf.limit() ? buf.get(at) : 0;
			}
		}
		return out;
	}

	/** Rotate a plane by 90 degrees into out, anticlockwise if ccw is set. */
	private static byte[] rotate(byte[] in, int w, int h, boolean ccw, byte[] out) {
		for (int j = 0; j < h; j++) {
			for (int i = 0; i < w; i++) {
				int x = ccw ? j : h - 1 - j;
				int yy = ccw ? w - 1 - i : i;
				out[yy * h + x] = in[j * w + i];
			}
		}
		return out;
	}

	public static synchronized void stopCamera() {
		cameraWanted = false;
		if (session != null) {
			session.close();
			session = null;
		}
		if (camera != null) {
			camera.close();
			camera = null;
		}
		if (reader != null) {
			reader.close();
			reader = null;
		}
		if (cameraThread != null) {
			cameraThread.quitSafely();
			cameraThread = null;
		}
	}
}
